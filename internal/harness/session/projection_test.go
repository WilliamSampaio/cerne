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
