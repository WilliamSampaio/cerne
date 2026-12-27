package agent

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tools"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

// Limits are a session's delegation limits (FR-012); the model cannot change them.
type Limits struct {
	MaxDepth         int `json:"max_depth"`
	MaxConcurrent    int `json:"max_concurrent"`
	MaxSteps         int `json:"max_steps"`
	SubagentTimeoutS int `json:"subagent_timeout_s"`
}

// DefaultLimits are the limits of spec 036.
var DefaultLimits = Limits{MaxDepth: 2, MaxConcurrent: 4, MaxSteps: 50, SubagentTimeoutS: 15 * 60}

// Agent is one agent of a session: "main" or a subagent a1, a2…
type Agent struct {
	ID, Role string
	Depth    int
	Access   string

	team   *teamRun // the team this agent works for, if any
	leads  bool     // team leader: may delegate, only to the team's roles
	closes bool     // gets deliver and must use it
}

// Approver asks the person about a call the policy refused. The runtime asks one question at a time.
type Approver func(agent Agent, tool string, arguments []byte, cwd string) (decision, source string)

// Runtime is what every agent of one session shares.
type Runtime struct {
	Connection conn.Connection
	Log        *session.Log
	// Root is where tools work; WorkRoot is where .cerne/roles and .agents/skills are looked up.
	Root, WorkRoot, Home string
	Context              wsctx.Result
	// Always are the skills in the instructions of every agent with access write (spec 046).
	Always []skills.Active
	Roles  roles.Set
	Teams  teams.Set
	// Model gives a role's model and effort, or a *rolemodels.NoModelError.
	Model func(role string) (rolemodels.Binding, error)
	// ChooseModels, when set, asks the person for the models of roles that have none, and saves the choice.
	ChooseModels  func(ctx context.Context, roles []string)
	ContextWindow func(model string) int
	Allow         map[string]bool
	Approve       Approver
	Limits        Limits
	Scheduler     *Scheduler
	Warn          func(string)
	// Notice, when set, hears when a subagent starts and ends, so a person sees the work go on.
	Notice func(string)
	// OnUsage, when set, hears the usage of each model response of any agent, with the agent's id.
	OnUsage func(agent string, usage conn.Usage)
	// Extra, when set, gives the main agent tools of its own instead of delegate (the CEO's propose, spec 039).
	Extra *ExtraTools
	// SubagentsBefore is how many subagents a resumed session already created, so new ids do not repeat.
	SubagentsBefore int

	asking    sync.Mutex
	mu        sync.Mutex
	created   int
	webHosts  map[string]bool // hosts approved for web_fetch, for every agent of the session (spec 039)
	subagents struct{ total, failed int }
	usage     conn.Usage
}

// ExtraTools are tools code runs for the main agent; they need no approval, and Done ends its turn.
type ExtraTools struct {
	Tools   []conn.Tool
	Execute func(ctx context.Context, name string, arguments []byte) (string, error)
	Done    func() bool
}

func (e *ExtraTools) has(name string) bool {
	for _, tool := range e.Tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

// Subagents reports how many subagents ran, how many did not complete, and the tokens they used.
func (r *Runtime) Subagents() (total, failed int, usage conn.Usage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.subagents.total, r.subagents.failed, r.usage
}

// RequireModels checks that every role has a model before any work starts, and asks the person for the missing ones
// when it can. Agents in parallel ask one at a time, and the next one finds the choice already made.
func (r *Runtime) RequireModels(ctx context.Context, names ...string) error {
	missing, err := r.withoutModel(names)
	if len(missing) == 0 || r.ChooseModels == nil {
		return err
	}
	r.asking.Lock()
	defer r.asking.Unlock()
	if missing, err = r.withoutModel(names); len(missing) == 0 {
		return err
	}
	r.ChooseModels(ctx, missing)
	_, err = r.withoutModel(names)
	return err
}

func (r *Runtime) withoutModel(names []string) (missing []string, err error) {
	var errs []error
	for _, name := range union(nil, names) {
		_, err := r.Model(name)
		var none *rolemodels.NoModelError
		if errors.As(err, &none) {
			missing = append(missing, name)
		} else if err != nil {
			return nil, err
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return missing, errors.Join(errs...)
}

// Prepare builds one agent's loop: its skills, instructions, tools filtered by access, approval and delegation.
func (r *Runtime) Prepare(agent Agent, role roles.Role, model rolemodels.Binding) Loop {
	return r.PrepareWith(agent, role, model, r.Extra)
}

// PrepareWith is Prepare with the main agent's own tools given here, for a CEO turn beside a running flow, so the
// shared Runtime is never changed while other agents prepare.
func (r *Runtime) PrepareWith(agent Agent, role roles.Role, model rolemodels.Binding, extra *ExtraTools) Loop {
	dirs := skills.Dirs(r.WorkRoot, r.Home)
	var found []skills.Skill
	var names []string
	for _, name := range role.Skills {
		skill, err := skills.Find(name, dirs)
		if err != nil {
			r.warn("skill unavailable for role " + role.Name + ": " + err.Error())
			continue
		}
		found, names = append(found, skill), append(names, name)
	}
	registry := &tools.Registry{Root: r.Root, ReadRoot: r.WorkRoot, Policy: tools.Policy{Allow: r.Allow}, Access: agent.Access, Skills: names, SkillDirs: dirs}
	if role.Web && agent.Access == "read" {
		registry.Web = &tools.Fetcher{Approve: r.approveHost(agent)}
	}
	offered := registry.Definitions()
	// Team members never delegate; a leader delegates only to its team's roles (spec 037, FR-015a).
	if agent.Depth > 0 || agent.team != nil { // the main agent, or the CEO consulted on a flow pause
		extra = nil
	}
	if extra != nil {
		offered = append(offered, extra.Tools...)
	} else if agent.Depth < r.Limits.MaxDepth && (agent.team == nil || agent.leads) {
		offered = append(offered, delegateDefinition)
	}
	if agent.closes {
		offered = append(offered, deliverDefinition)
	}
	var always []skills.Active
	if agent.Access == "write" {
		always = r.Always
	}
	window := 0
	if r.ContextWindow != nil {
		window = r.ContextWindow(model.Model)
	}
	loop := Loop{Connection: r.Connection, Model: model.Model, Role: role.Name, Effort: model.Effort, Instructions: Instructions(r.Root, role, always, found, r.Context), Tools: offered, MaxSteps: r.Limits.MaxSteps, ContextWindow: window, Scheduler: r.Scheduler}
	if r.Log != nil {
		loop.Log = r.Log.As(agent.ID)
	}
	allowedForSession := map[string]bool{} // "allow for this session" covers only this agent (FR-010)
	loop.Authorize = func(name string, arguments []byte) (string, string) {
		if extra != nil && extra.has(name) {
			return "approved", "policy" // code checks these; what they propose waits for the person
		}
		decision := registry.Policy.Decision(name, false)
		if decision.Decision != "refused" || r.Approve == nil {
			return decision.Decision, decision.Source
		}
		r.asking.Lock() // parallel agents queue for the person's attention
		defer r.asking.Unlock()
		if allowedForSession[name] {
			return "approved_for_session", "user"
		}
		answer, source := r.Approve(agent, name, arguments, r.Root)
		if answer == "approved_for_session" {
			allowedForSession[name] = true
		}
		return answer, source
	}
	loop.ExecuteContext = func(ctx context.Context, name string, arguments []byte) (string, error) {
		if extra != nil && extra.has(name) {
			return extra.Execute(ctx, name, arguments)
		}
		switch name {
		case DelegateTool:
			return r.delegate(ctx, agent, arguments)
		case DeliverTool:
			return agent.team.deliver(loop.Log, arguments)
		}
		return registry.ExecuteApproved(ctx, name, arguments)
	}
	loop.Warn = r.warn
	if r.OnUsage != nil {
		loop.OnUsage = func(usage conn.Usage) { r.OnUsage(agent.ID, usage) }
	}
	if agent.closes {
		loop.Finished = agent.team.done
		loop.Reminder = deliverReminder
	}
	if extra != nil && extra.Done != nil {
		loop.Finished = extra.Done
	}
	return loop
}

// approveHost decides whether web_fetch may read a host: --allow-web, --allow-host, an earlier yes in this session
// or the person's answer. Each first decision on a host is logged as an approval event.
func (r *Runtime) approveHost(agent Agent) func(ctx context.Context, host string) error {
	return func(ctx context.Context, host string) error {
		r.asking.Lock()
		defer r.asking.Unlock()
		if r.webHosts[host] {
			return nil
		}
		decision, source := "refused", "policy"
		if r.Allow["web_fetch:*"] || r.Allow["web_fetch:"+host] {
			decision, source = "approved_for_session", "flag"
		} else if r.Approve != nil {
			arguments, _ := json.Marshal(map[string]string{"host": host})
			decision, source = r.Approve(agent, tools.WebFetchTool, arguments, r.Root)
		}
		if r.Log != nil {
			if err := r.Log.As(agent.ID).Append("approval", 0, map[string]any{"call_id": callID(ctx), "tool": tools.WebFetchTool, "host": host, "decision": decision, "source": source}); err != nil {
				return err
			}
		}
		if decision == "refused" && source == "policy" {
			r.warn("web_fetch: reading " + host + " needs approval; with --prompt, run with --allow-host " + host)
		}
		if decision == "refused" {
			return &tools.WebError{Code: "web-host-not-approved", Detail: "reading " + host + " was not approved; run with --allow-host " + host}
		}
		if r.webHosts == nil {
			r.webHosts = map[string]bool{}
		}
		r.webHosts[host] = true
		return nil
	}
}

func (r *Runtime) warn(message string) {
	if r.Warn != nil {
		r.Warn(message)
	}
}
