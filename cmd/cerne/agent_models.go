package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
)

// agentAsk asks the person and waits; false: input ended or ctx was cancelled.
type agentAsk = func(ctx context.Context, question string, choice tui.Choice) (string, bool)

// recommendedEffort is what Cerne recommends by the role's access, never saved without a choice (spec 045, FR-018).
// It comes from one large task and one model, measured in knowledge/specs/046-harness-default-skills/spec.md; other
// accesses get none until they are measured.
var recommendedEffort = map[string]string{"write": "high"}

const recommendedReason = "3 of 3 runs of a large task right, against 1 of 3 with medium"

// modelCatalog is what the connected providers offer and which model each role uses.
type modelCatalog struct {
	path    string // the bindings file
	client  *conn.Router
	session rolemodels.Binding // --model and --effort: for roles without a binding

	mu     sync.Mutex
	models []conn.Model
	failed map[string]error // providers whose listing failed
}

func newModelCatalog(home string, client *conn.Router, session rolemodels.Binding) *modelCatalog {
	c := &modelCatalog{path: rolemodels.Path(home), client: client, session: session}
	c.refresh()
	return c
}

// use points the catalog at a new set of connections, after /connect.
func (c *modelCatalog) use(client *conn.Router) {
	c.mu.Lock()
	c.client = client
	c.mu.Unlock()
	c.refresh()
}

func (c *modelCatalog) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.models, _ = c.client.Models(ctx)
	c.failed = c.client.Failed
}

func (c *modelCatalog) find(slug string) (conn.Model, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := slices.IndexFunc(c.models, func(m conn.Model) bool { return m.Slug == slug })
	if i < 0 {
		return conn.Model{}, false
	}
	return c.models[i], true
}

// unavailable says why a model cannot be used, or "". A provider that listed nothing proves nothing: the call itself
// then shows the real error.
func (c *modelCatalog) unavailable(slug string) string {
	provider, _ := conn.Split(slug)
	if !c.client.Has(provider) {
		if provider == "" {
			provider = "chatgpt"
		}
		return slug + " needs " + provider + ", which is not connected"
	}
	if _, ok := c.find(slug); ok {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.ContainsFunc(c.models, func(m conn.Model) bool { other, _ := conn.Split(m.Slug); return other == provider }) {
		return slug + " is no longer offered by your account"
	}
	return ""
}

// refusesEffort tells whether the model is known not to offer the effort.
func (c *modelCatalog) refusesEffort(slug, effort string) bool {
	model, listed := c.find(slug)
	return listed && effort != rolemodels.DefaultEffort && !slices.Contains(model.Efforts, effort)
}

// binding is the model a role runs with: the one the person chose, else the session's --model, else an error.
func (c *modelCatalog) binding(role string) (rolemodels.Binding, error) {
	saved, err := rolemodels.Load(c.path)
	if err != nil {
		return rolemodels.Binding{}, err
	}
	reason := ""
	if binding, ok := saved[role]; ok {
		if reason = c.unavailable(binding.Model); reason == "" {
			return binding, nil
		}
	}
	if c.session.Model != "" {
		return c.session, nil
	}
	return rolemodels.Binding{}, &rolemodels.NoModelError{Role: role, Reason: reason}
}

// chooseMissing asks for the models of roles that have none, until none is left or the person cancels.
func (c *modelCatalog) chooseMissing(ctx context.Context, ask agentAsk, out io.Writer, set roles.Set, names []string) {
	for len(names) > 0 {
		var missing []string
		for _, name := range names {
			var none *rolemodels.NoModelError
			if _, err := c.binding(name); errors.As(err, &none) {
				missing = append(missing, name)
				fmt.Fprintln(out, none.Error()+".")
			}
		}
		names = missing
		if len(names) == 0 {
			return
		}
		if c.choose(ctx, ask, out, set, names, false) == nil {
			return
		}
	}
}

// choose asks which of the roles in names, which model and which effort, and saves the binding. With suggest it also
// offers to ask a model for a recommendation, and to take the model away. It returns the bindings it saved, empty for
// a role left without a model: nil when the person cancels.
func (c *modelCatalog) choose(ctx context.Context, ask agentAsk, out io.Writer, set roles.Set, names []string, suggest bool) map[string]rolemodels.Binding {
	saved, err := rolemodels.Load(c.path)
	if err != nil {
		fmt.Fprintln(out, "error:", err)
		return nil
	}
	if len(names) > 1 {
		options := make([]tui.Option, len(names))
		for i, name := range names {
			text := "no model"
			if binding, ok := saved[name]; ok {
				text = binding.String()
				if reason := c.unavailable(binding.Model); reason != "" {
					text += " (unavailable)"
				}
			}
			options[i] = tui.Option{Label: fmt.Sprintf("%-14s %s", name, text)}
		}
		if suggest {
			options = append(options, tui.Option{Label: "Ask a model to recommend for every role (uses tokens)"})
		}
		picked := pickOptions(ctx, ask, "Which roles get the same model?", options, true)
		if picked == nil {
			return nil
		}
		if slices.Contains(picked, len(names)) {
			return c.recommendModels(ctx, ask, out, set, names)
		}
		var chosen []string
		for _, i := range picked {
			chosen = append(chosen, names[i])
		}
		names = chosen
	}
	who := strings.Join(names, ", ")
	bound := suggest && slices.ContainsFunc(names, func(name string) bool { return saved[name].Model != "" })
	slug := c.pickModel(ctx, ask, out, "Model for "+who, bound)
	if slug == "" {
		return nil
	}
	changed := map[string]rolemodels.Binding{}
	if slug == noModelOption {
		if err := rolemodels.Unset(c.path, names); err != nil {
			fmt.Fprintln(out, "error:", err)
			return nil
		}
		fmt.Fprintf(out, "%s: no model\n", who)
		for _, name := range names {
			changed[name] = rolemodels.Binding{}
		}
		return changed
	}
	binding := rolemodels.Binding{Model: slug, Effort: rolemodels.DefaultEffort}
	if model, _ := c.find(binding.Model); len(model.Efforts) > 0 {
		recommended, _ := recommendation(set, names, model)
		efforts := append([]string{rolemodels.DefaultEffort}, model.Efforts...)
		var options []tui.Option
		for _, effort := range efforts {
			label := effort
			if effort == rolemodels.DefaultEffort {
				label += " (the provider's own)"
			}
			if effort == recommended {
				label += " (recommended for roles that write files: " + recommendedReason + ")"
			}
			options = append(options, tui.Option{Label: label})
		}
		picked := pickOptions(ctx, ask, "Effort of "+binding.Model+" for "+who, options, false)
		if picked == nil {
			return nil
		}
		binding.Effort = efforts[picked[0]]
	}
	if err := rolemodels.Set(c.path, names, binding); err != nil {
		fmt.Fprintln(out, "error:", err)
		return nil
	}
	fmt.Fprintf(out, "%s: %s\n", who, binding)
	c.recommend(out, set, names, binding)
	for _, name := range names {
		changed[name] = binding
	}
	return changed
}

const noModelOption = "No model: Cerne asks for one when the role is needed"

// pickModel asks for one of the listed models; "" when the person cancels or there is none. With none it also offers
// noModelOption, last, so that Enter alone never picks it.
func (c *modelCatalog) pickModel(ctx context.Context, ask agentAsk, out io.Writer, title string, none bool) string {
	c.mu.Lock()
	models, failed := c.models, c.failed
	c.mu.Unlock()
	for _, provider := range slices.Sorted(maps.Keys(failed)) {
		fmt.Fprintf(out, "warning: provider %s did not list its models: %s\n", provider, safeAgentError(failed[provider]))
	}
	if len(models) == 0 {
		fmt.Fprintln(out, "error: no connected provider lists models")
		return ""
	}
	var options []tui.Option
	order, groups := modelsByProvider(models)
	for _, provider := range order {
		options = append(options, tui.Option{Label: provider, Header: true})
		for _, model := range groups[provider] {
			options = append(options, tui.Option{Label: model.Slug})
		}
	}
	if none {
		options = append(options, tui.Option{Label: noModelOption})
	}
	picked := pickOptions(ctx, ask, title, options, false)
	if picked == nil {
		return ""
	}
	return options[picked[0]].Label
}

// recommendation is the effort Cerne recommends to the roles in names that have one, when the model offers it.
func recommendation(set roles.Set, names []string, model conn.Model) (effort string, who []string) {
	for _, name := range names {
		role, _ := set.Find(name)
		if level := recommendedEffort[role.Access]; level != "" && slices.Contains(model.Efforts, level) {
			effort, who = level, append(who, name)
		}
	}
	return effort, who
}

// recommend tells, in one line, that the saved effort is not the recommended one.
func (c *modelCatalog) recommend(out io.Writer, set roles.Set, names []string, binding rolemodels.Binding) {
	model, _ := c.find(binding.Model)
	if effort, who := recommendation(set, names, model); effort != "" && effort != binding.Effort {
		fmt.Fprintf(out, "Recommended effort for %s, which can write files: %s (%s).\n", strings.Join(who, ", "), effort, recommendedReason)
	}
}

// pickOptions asks for one option, or several, and returns their indexes; nil when the person cancels. The same
// question works on the screen, which answers with keys, and on a line of text, where the person types numbers.
func pickOptions(ctx context.Context, ask agentAsk, title string, options []tui.Option, many bool) []int {
	question := "\n" + title + "\n"
	options = slices.Clone(options)
	var index []int // by number, from 1
	for i := range options {
		if options[i].Header {
			question += options[i].Label + "\n"
			continue
		}
		index = append(index, i)
		options[i].Key = strconv.Itoa(len(index))
		question += fmt.Sprintf("  %d) %s\n", len(index), options[i].Label)
	}
	again := fmt.Sprintf("Number from 1 to %d (Enter cancels): ", len(index))
	if many {
		again = fmt.Sprintf("Numbers from 1 to %d, separated by commas (Enter cancels): ", len(index))
	}
	for question += again; ; question = again {
		answer, ok := ask(ctx, question, tui.Choice{Title: title, Options: options, Multi: many, Cancel: true})
		answer = strings.TrimSpace(answer)
		if !ok || answer == "" || strings.HasPrefix(answer, "/") {
			return nil
		}
		var picked []int
		valid := true
		for _, part := range strings.Split(answer, ",") {
			part = strings.TrimSpace(part)
			n, err := strconv.Atoi(part)
			if err != nil { // the name itself, such as a model slug
				n = slices.IndexFunc(index, func(i int) bool { return options[i].Label == part }) + 1
			}
			if n < 1 || n > len(index) {
				valid = false
				break
			}
			if !slices.Contains(picked, index[n-1]) {
				picked = append(picked, index[n-1])
			}
		}
		if valid && (many || len(picked) == 1) {
			return picked
		}
	}
}

// modelsByProvider groups the models in the order the connections list them.
func modelsByProvider(models []conn.Model) (order []string, groups map[string][]conn.Model) {
	groups = map[string][]conn.Model{}
	for _, model := range models {
		provider := conn.ProviderOf(model.Slug)
		if provider == "openai" {
			provider = "chatgpt"
		}
		if _, seen := groups[provider]; !seen {
			order = append(order, provider)
		}
		groups[provider] = append(groups[provider], model)
	}
	return order, groups
}

// runAgentModels lists the models, or gives one to a role with --set SLUG --role NAME [--effort LEVEL].
func runAgentModels(args []string, stdout, stderr io.Writer, home string) int {
	jsonOutput := false
	values := map[string]string{"--set": "", "--role": "", "--effort": ""}
	for i := 0; i < len(args); i++ {
		if args[i] == "--json" {
			jsonOutput = true
			continue
		}
		if _, known := values[args[i]]; !known {
			fmt.Fprintln(stderr, "error: unknown agent models option", args[i])
			return 2
		}
		if i+1 >= len(args) || args[i+1] == "" {
			fmt.Fprintln(stderr, "error:", args[i], "needs a value")
			return 2
		}
		values[args[i]] = args[i+1]
		i++
	}
	slug, name, effort := values["--set"], values["--role"], values["--effort"]
	if (slug == "") != (name == "") || effort != "" && slug == "" {
		fmt.Fprintln(stderr, "error: use --set SLUG --role NAME together, with --effort if you want one")
		return 2
	}
	if effort != "" && !slices.Contains(rolemodels.Efforts, effort) {
		fmt.Fprintln(stderr, "error: --effort must be low, medium, high or default")
		return 2
	}
	client, chatgptErr, err := agentRouter(context.Background(), home)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	if client.Default == nil && len(client.Providers) == 0 {
		fmt.Fprintln(stderr, agentNotConnected("", chatgptErr))
		return 4
	}
	catalog := newModelCatalog(home, client, rolemodels.Binding{})
	var warnings []string
	for _, provider := range slices.Sorted(maps.Keys(catalog.failed)) {
		warnings = append(warnings, "provider "+provider+": "+harnessagent.ErrorCode(catalog.failed[provider])+": "+safeAgentError(catalog.failed[provider]))
	}
	if len(catalog.models) == 0 && len(warnings) > 0 {
		fmt.Fprintln(stderr, "error:", strings.Join(warnings, "; "))
		return 4
	}
	if !jsonOutput {
		for _, warning := range warnings {
			fmt.Fprintln(stderr, "warning:", warning)
		}
	}
	if slug != "" {
		set := agentRoleSet(home)
		if _, ok := set.Find(name); !ok {
			fmt.Fprintln(stderr, "error: agent-role-not-found: no role named "+name+"; run cerne agent roles")
			return 3
		}
		if _, ok := catalog.find(slug); !ok {
			fmt.Fprintln(stderr, "error: model unavailable")
			return 3
		}
		binding := rolemodels.Binding{Model: slug, Effort: effort}
		if effort == "" {
			binding.Effort = rolemodels.DefaultEffort
		}
		if catalog.refusesEffort(slug, binding.Effort) {
			fmt.Fprintf(stderr, "error: %s is not known to take effort %s; leave --effort out\n", slug, effort)
			return 2
		}
		if err := rolemodels.Set(catalog.path, []string{name}, binding); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if effort == "" {
			catalog.recommend(stderr, set, []string{name}, binding)
		}
	}
	saved, err := rolemodels.Load(catalog.path)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	if jsonOutput {
		_ = json.NewEncoder(stdout).Encode(map[string]any{"schema_version": 1, "roles": saved, "models": catalog.models, "warnings": nonNilStrings(warnings)})
		return 0
	}
	if slug != "" {
		fmt.Fprintf(stdout, "%s: %s\n", name, saved[name])
		return 0
	}
	printModels(stdout, catalog.models, saved, modelColor(stdout))
	return 0
}

// modelColor colors the list on the screen, which fits colors to the terminal itself, and on a terminal that allows them.
func modelColor(w io.Writer) bool {
	if _, ok := w.(*tui.Screen); ok {
		return true
	}
	return outputColorEnabled(outputOptions{Color: true}, w)
}

// printModels lists the models grouped by provider, each with the roles that use it.
func printModels(w io.Writer, models []conn.Model, saved map[string]rolemodels.Binding, color bool) {
	paint := func(code, text string) string {
		if !color {
			return text
		}
		return "\x1b[" + code + "m" + text + "\x1b[0m"
	}
	order, groups := modelsByProvider(models)
	for _, provider := range order {
		fmt.Fprintf(w, "%s %s\n", paint("1;36", provider), paint("2", fmt.Sprintf("· %d models", len(groups[provider]))))
		for _, model := range groups[provider] {
			var users []string
			for _, role := range slices.Sorted(maps.Keys(saved)) {
				if saved[role].Model == model.Slug {
					users = append(users, role)
				}
			}
			if len(users) > 0 {
				fmt.Fprintf(w, "  %s  %s\n", model.Slug, paint("32", strings.Join(users, ", ")))
			} else {
				fmt.Fprintf(w, "  %s\n", model.Slug)
			}
		}
	}
}

// chatAgents is /agents: the roles with their models, and a choice for one or several of them.
func chatAgents(ctx context.Context, home string, run *agentRun, options *agentOptions, ask agentAsk, out io.Writer) {
	var catalog *modelCatalog
	set := agentRoleSet(home)
	if run != nil {
		catalog, set = run.models, run.runtime.Roles
		catalog.refresh()
	} else {
		client, chatgptErr, err := agentRouter(ctx, home)
		if err != nil {
			fmt.Fprintln(out, "error:", err)
			return
		}
		if client.Default == nil && len(client.Providers) == 0 {
			if chatgptErr != nil {
				fmt.Fprintln(out, "error:", safeAgentError(chatgptErr))
			}
			fmt.Fprintln(out, "No provider is connected; use /connect.")
			return
		}
		catalog = newModelCatalog(home, client, rolemodels.Binding{})
	}
	for _, invalid := range set.Invalid {
		fmt.Fprintf(out, "invalid role %s: %s: %s\n", invalid.Path, invalid.Code, invalid.Message)
	}
	names := make([]string, len(set.Roles))
	for i, role := range set.Roles {
		names[i] = role.Name
	}
	chosen := catalog.choose(ctx, ask, out, set, names, true)
	if chosen == nil {
		fmt.Fprintln(out, "Nothing changed.")
		return
	}
	if run == nil {
		if _, changed := chosen[options.role]; changed {
			options.main = rolemodels.Binding{} // the newest choice wins over an earlier /model
		}
		return
	}
	if binding, changed := chosen[run.role]; changed && binding.Model == "" {
		fmt.Fprintf(out, "This conversation goes on with %s; the next one asks for a model.\n", run.session.Loop.Model)
	} else if changed && options.model == "" {
		changeMainModel(run, binding, out)
	} else if changed {
		fmt.Fprintf(out, "This conversation keeps the model of --model: %s.\n", run.session.Loop.Model)
	}
}

// changeMainModel gives the open conversation another model from the next message on, and logs it for --resume.
func changeMainModel(run *agentRun, binding rolemodels.Binding, out io.Writer) {
	if err := run.session.Log.Append("model_changed", 0, map[string]any{"model": binding.Model, "effort": binding.Effort, "provider": conn.ProviderOf(binding.Model)}); err != nil {
		fmt.Fprintln(out, "error: agent-session-write-failed")
		return
	}
	run.session.Loop.Model, run.session.Loop.Effort = binding.Model, binding.Effort
	if run.runtime.ContextWindow != nil {
		run.session.Loop.ContextWindow = run.runtime.ContextWindow(binding.Model)
	}
	fmt.Fprintf(out, "Model: %s, from your next message.\n", binding.Model)
}

// noModelHint is the command that gives a model to the first role an error names.
func noModelHint(err error) string {
	var none *rolemodels.NoModelError
	if !errors.As(err, &none) {
		return ""
	}
	return "Choose one with cerne agent models --set SLUG --role " + none.Role + ", or run with --model SLUG"
}
