package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/ceo"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

// researchTeam runs the researcher alone, built in code: Research is the CEO's, never a catalog team (spec 039).
var researchTeam = teams.Team{Name: "research", Description: "Research for the CEO.", Capabilities: []string{"research"}, Coordination: "single", Roles: []string{"researcher"}}

// askResearch runs Research on one question and records its dossier.
func (s *ceoState) askResearch(ctx context.Context, arguments []byte) (string, error) {
	request, err := ceo.ParseResearch(arguments)
	if err != nil {
		return "", err
	}
	events, _, err := session.Read(s.log().Path)
	if err != nil {
		return "", err
	}
	if researchSinceDecision(events) >= ceo.MaxResearchRounds {
		return "", fmt.Errorf("research-rounds-exceeded: %d rounds since the last decision; decide with what you have, or ask the person", ceo.MaxResearchRounds)
	}
	id := fmt.Sprintf("dos-%d", countEvents(events, "research_started")+1)
	if err := s.log().Append("research_started", 0, map[string]any{"dossier_id": id, "question": request.Question}); err != nil {
		return "", err
	}
	task := teams.Task{Goal: request.Question, AcceptanceCriteria: []string{}, Inputs: []string{}, Kind: "dossier"}
	if request.Hypothesis != "" {
		task.Inputs = []string{"Hypothesis to confirm or refute: " + request.Hypothesis}
	}
	_, _, before := s.runtime.Subagents()
	result, err := s.runtime.RunTeamAs(ctx, researchTeam, task, id)
	if err != nil {
		return "", err
	}
	_, _, after := s.runtime.Subagents()
	delivery := result.Delivery
	if err := s.log().Append("research_finished", 0, map[string]any{"dossier_id": id, "status": delivery.Status, "dossier": delivery.Dossier, "tokens": after.InputTokens + after.OutputTokens - before.InputTokens - before.OutputTokens}); err != nil {
		return "", err
	}
	return toolJSON(map[string]any{"dossier_id": id, "status": delivery.Status, "summary": delivery.Summary, "dossier": delivery.Dossier})
}

// askCouncil runs the council panel on a question and records each member's opinion.
func (s *ceoState) askCouncil(ctx context.Context, arguments []byte) (string, error) {
	events, _, err := session.Read(s.log().Path)
	if err != nil {
		return "", err
	}
	request, err := ceo.ParseCouncil(arguments, func(id string) bool { return hasID(events, "research_finished", "dossier_id", id) })
	if err != nil {
		return "", err
	}
	team, ok := s.runtime.Teams.Find("council")
	if !ok {
		return "", fmt.Errorf("council-unavailable: no team named council")
	}
	number := countEvents(events, "council_started") + 1
	id := fmt.Sprintf("council-%d", number)
	if err := s.log().Append("council_started", 0, map[string]any{"council_id": id, "question": request.Question, "dossier_id": request.Dossier}); err != nil {
		return "", err
	}
	task := teams.Task{Goal: request.Question, AcceptanceCriteria: []string{}, Inputs: []string{}, Kind: "opinion"}
	if request.Dossier != "" {
		task.Inputs = append(task.Inputs, "Dossier "+request.Dossier+": "+dossierText(events, request.Dossier))
	}
	if len(request.Options) > 0 {
		task.Inputs = append(task.Inputs, "Options: "+strings.Join(request.Options, " | "))
	}
	_, _, before := s.runtime.Subagents()
	result, err := s.runtime.RunTeamAs(ctx, team, task, id)
	if err != nil {
		return "", err
	}
	_, _, after := s.runtime.Subagents()
	opinions := []map[string]any{}
	for _, member := range result.Members {
		opinion := map[string]any{"opinion_id": fmt.Sprintf("op-%d-%s", number, member.Role), "role": member.Role, "status": member.Delivery.Status}
		if member.Delivery.Opinion != nil {
			opinion["opinion"] = member.Delivery.Opinion
		} else {
			opinion["summary"] = member.Delivery.Summary
		}
		opinions = append(opinions, opinion)
	}
	if err := s.log().Append("council_finished", 0, map[string]any{"council_id": id, "opinions": opinions, "tokens": after.InputTokens + after.OutputTokens - before.InputTokens - before.OutputTokens}); err != nil {
		return "", err
	}
	return toolJSON(map[string]any{"council_id": id, "opinions": opinions})
}

// decide records the CEO's decision with what supports it.
func (s *ceoState) decide(arguments []byte) (string, error) {
	events, _, err := session.Read(s.log().Path)
	if err != nil {
		return "", err
	}
	decision, err := ceo.ParseDecision(arguments, func(id string) bool {
		return hasID(events, "research_finished", "dossier_id", id) || opinionKnown(events, id)
	})
	if err != nil {
		return "", err
	}
	if decision.TaskID != nil {
		return "", fmt.Errorf("input-invalid: task_id is only for a paused flow task, and none is waiting")
	}
	id := fmt.Sprintf("dec-%d", countEvents(events, "decision_recorded")+1)
	if err := s.log().Append("decision_recorded", 0, map[string]any{"decision_id": id, "question": decision.Question, "dossier_id": decision.Dossier, "opinion_ids": nonEmpty(decision.Opinions), "divergences": nonEmpty(decision.Divergences), "choice": decision.Choice, "reason": decision.Reason, "decided_by": "ceo"}); err != nil {
		return "", err
	}
	return "Decision " + id + " recorded. Cite it in propose's decisions.", nil
}

func toolJSON(value any) (string, error) {
	data, err := json.Marshal(value)
	return string(data), err
}

func countEvents(events []session.Event, kind string) int {
	n := 0
	for _, event := range events {
		if event.Type == kind {
			n++
		}
	}
	return n
}

// researchSinceDecision counts Research rounds after the last recorded decision.
func researchSinceDecision(events []session.Event) int {
	n := 0
	for _, event := range events {
		switch event.Type {
		case "decision_recorded":
			n = 0
		case "research_started":
			n++
		}
	}
	return n
}

// hasID tells whether an event of kind carries id in field.
func hasID(events []session.Event, kind, field, id string) bool {
	for _, event := range events {
		var data map[string]any
		if event.Type == kind && json.Unmarshal(event.Data, &data) == nil && data[field] == id {
			return true
		}
	}
	return false
}

func opinionKnown(events []session.Event, id string) bool {
	for _, event := range events {
		var data struct {
			Opinions []struct {
				ID string `json:"opinion_id"`
			} `json:"opinions"`
		}
		if event.Type != "council_finished" || json.Unmarshal(event.Data, &data) != nil {
			continue
		}
		for _, opinion := range data.Opinions {
			if opinion.ID == id {
				return true
			}
		}
	}
	return false
}

// dossierText is a recorded dossier as JSON, for the Council's inputs.
func dossierText(events []session.Event, id string) string {
	for _, event := range events {
		var data struct {
			ID      string          `json:"dossier_id"`
			Dossier json.RawMessage `json:"dossier"`
		}
		if event.Type == "research_finished" && json.Unmarshal(event.Data, &data) == nil && data.ID == id {
			return string(data.Dossier)
		}
	}
	return ""
}

// decisionInputs gives the decisions a proposal cites as text, so the team sees them and not only their ids.
func decisionInputs(path string, ids []string) []string {
	inputs := []string{}
	if len(ids) == 0 {
		return inputs
	}
	events, _, _ := session.Read(path)
	for _, event := range events {
		var data struct {
			ID       string `json:"decision_id"`
			Question string `json:"question"`
			Choice   string `json:"choice"`
			Reason   string `json:"reason"`
		}
		if event.Type == "decision_recorded" && json.Unmarshal(event.Data, &data) == nil && slices.Contains(ids, data.ID) {
			inputs = append(inputs, "Decision "+data.ID+" on \""+data.Question+"\": "+data.Choice+". Reason: "+data.Reason)
		}
	}
	return inputs
}
