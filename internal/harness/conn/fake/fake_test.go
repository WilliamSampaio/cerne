package fake

import (
	"context"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"testing"
)

func TestScriptChecksRequestAndStreamsEvents(t *testing.T) {
	model := New([]conn.Model{{Slug: "test", ContextWindow: 128000}}, []Step{{Check: func(r conn.Request) error {
		if r.Model != "test" {
			t.Errorf("model = %s", r.Model)
		}
		return nil
	}, Events: []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}}})
	models, err := model.Models(context.Background())
	if err != nil || len(models) != 1 {
		t.Fatal(models, err)
	}
	var got []conn.Event
	err = model.Stream(context.Background(), conn.Request{Model: "test"}, func(e conn.Event) error { got = append(got, e); return nil })
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if err := model.Stream(context.Background(), conn.Request{}, func(conn.Event) error { return nil }); err == nil {
		t.Fatal("extra request accepted")
	}
}
