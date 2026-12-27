package session

import (
	"encoding/json"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"testing"
)

func event(seq int, kind string, data string) Event {
	return Event{V: 1, Seq: seq, Type: kind, Data: json.RawMessage(data)}
}

func TestProjectionPairsAndRejectedCalls(t *testing.T) {
	events := []Event{
		event(1, "session_started", `{"instructions":"fixed","tools":[]}`),
		event(2, "user_message", `{"text":"fix it"}`),
		event(3, "model_response", `{"status":"completed","items":[{"type":"message","text":"working"},{"type":"tool_call","call_id":"a","name":"read_file","arguments":{}}]}`),
		event(4, "tool_call_finished", `{"call_id":"a","status":"succeeded","output":"ok"}`),
		event(5, "model_response", `{"status":"completed","items":[{"type":"tool_call","call_id":"b","name":"edit_file","arguments":{}}]}`),
		event(6, "tool_calls_rejected", `{"call_ids":["b"],"reason":"incomplete_response"}`),
	}
	projection := Project(events)
	if projection.Instructions != "fixed" || len(projection.Items) != 6 {
		t.Fatalf("%#v", projection)
	}
	if projection.Items[0].Type != conn.UserText || projection.Items[3].Type != conn.ToolResult || projection.Items[5].Output != "rejected" {
		t.Fatalf("%#v", projection.Items)
	}
}

func TestProjectionOmitsCallsFromIncompleteResponse(t *testing.T) {
	projection := Project([]Event{event(1, "model_response", `{"status":"incomplete","items":[{"type":"message","text":"partial"},{"type":"tool_call","call_id":"x"}]}`)})
	if len(projection.Items) != 1 || projection.Items[0].Type != conn.AssistantText {
		t.Fatal(projection.Items)
	}
}

func TestProjectionCompactionReplacesEvents(t *testing.T) {
	events := []Event{event(1, "user_message", `{"text":"old"}`), event(2, "compaction", `{"phase":"summary","replaced_seq":[1],"summary":"summary"}`)}
	projection := Project(events)
	if len(projection.Items) != 1 || projection.Items[0].Text != "summary" {
		t.Fatal(projection.Items)
	}
}

func TestProjectionPrunesToolOutputAtOriginalPosition(t *testing.T) {
	events := []Event{
		event(1, "session_started", `{"instructions":"fixed"}`),
		event(2, "user_message", `{"text":"first"}`),
		event(3, "model_response", `{"status":"completed","items":[{"type":"tool_call","call_id":"a","name":"read_file","arguments":{}}]}`),
		event(4, "tool_call_finished", `{"call_id":"a","status":"succeeded","output":"long"}`),
		event(5, "compaction", `{"phase":"prune_tool_output","replaced_seq":[4],"markers":{"4":"[omitted]"}}`),
		event(6, "user_message", `{"text":"second"}`),
	}
	projection := Project(events)
	if len(projection.Items) != 4 || projection.Items[2].Output != "[omitted]" || projection.Items[3].Text != "second" || len(projection.ItemSeq) != 4 || projection.ItemSeq[2] != 4 {
		t.Fatalf("projection=%#v", projection)
	}
}

func TestProjectAgentUsesOnlyItsOwnEvents(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	sub := log.As("a1")
	for _, step := range []struct {
		log  *Log
		kind string
		data any
	}{
		{log, "session_started", map[string]any{"instructions": "main rules", "model": "m"}},
		{log, "user_message", map[string]string{"text": "main asks"}},
		{sub, "subagent_started", map[string]any{"parent": "main", "instructions": "explorer rules", "model": "s"}},
		{sub, "user_message", map[string]string{"text": "find it"}},
		{log, "user_message", map[string]string{"text": "main again"}},
	} {
		if err := step.log.Append(step.kind, 1, step.data); err != nil {
			t.Fatal(err)
		}
	}
	events, _, _ := Read(log.Path)
	main, child := Project(events), ProjectAgent(events, "a1")
	if main.Instructions != "main rules" || len(main.Items) != 2 || main.Items[1].Text != "main again" {
		t.Fatalf("main=%+v", main)
	}
	if child.Instructions != "explorer rules" || child.Model != "s" || len(child.Items) != 1 || child.Items[0].Text != "find it" {
		t.Fatalf("child=%+v", child)
	}
}

// TestProjectionPutsTheSkillBeforeTheText (spec 044): without a skill the message is the text alone (SC-002).
func TestProjectionPutsTheSkillBeforeTheText(t *testing.T) {
	items := Project([]Event{
		event(1, "user_message", `{"text":"hi","skill":{"name":"demo","path":"/s","content":"body"}}`),
		event(2, "user_message", `{"text":"plain"}`),
	}).Items
	if len(items) != 2 || items[0].Text != "<skill name=\"demo\">\nbody\n</skill>\n\nhi" || items[1].Text != "plain" {
		t.Fatalf("%+v", items)
	}
}
