package conn_test

import (
	"context"
	"errors"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
)

func TestRouterPicksConnectionByPrefix(t *testing.T) {
	var seen string
	nvidia := fake.New([]conn.Model{{Slug: "nvidia/nemo", ContextWindow: 128}}, []fake.Step{{Check: func(r conn.Request) error { seen = r.Model; return nil }, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}}})
	chatgpt := fake.New([]conn.Model{{Slug: "gpt"}}, []fake.Step{{Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}}})
	failing := errors.New("down")
	router := &conn.Router{Default: chatgpt, Providers: []string{"nvidia", "groq", "anthropic"}, Open: func(name string) (conn.Connection, error) {
		switch name {
		case "nvidia":
			return nvidia, nil
		case "groq":
			return errorConnection{failing}, nil
		}
		return nil, &conn.Error{Category: conn.NotConnected}
	}}
	if err := router.Stream(t.Context(), conn.Request{Model: "nvidia:nvidia/nemo"}, func(conn.Event) error { return nil }); err != nil || seen != "nvidia/nemo" {
		t.Fatal(seen, err)
	}
	if err := router.Stream(t.Context(), conn.Request{Model: "gpt"}, func(conn.Event) error { return nil }); err != nil || len(chatgpt.Requests()) != 1 {
		t.Fatal(err)
	}
	err := router.Stream(t.Context(), conn.Request{Model: "anthropic:claude"}, func(conn.Event) error { return nil })
	var connErr *conn.Error
	if !errors.As(err, &connErr) || connErr.Category != conn.NotConnected || connErr.Provider != "anthropic" {
		t.Fatalf("%#v", err)
	}
	models, err := router.Models(t.Context())
	if err != nil || len(models) != 2 || models[0].Slug != "gpt" || models[1].Slug != "nvidia:nvidia/nemo" || models[1].ContextWindow != 128 {
		t.Fatalf("%#v %v", models, err)
	}
	if len(router.Failed) != 1 || !errors.Is(router.Failed["groq"], failing) {
		t.Fatalf("%#v", router.Failed)
	}
}

func TestRouterWithoutChatGPT(t *testing.T) {
	router := &conn.Router{}
	if err := router.Stream(t.Context(), conn.Request{Model: "gpt"}, nil); !conn.IsCategory(err, conn.NotConnected) {
		t.Fatal(err)
	}
	if provider, slug := conn.Split("meu:llama3:8b"); provider != "meu" || slug != "llama3:8b" {
		t.Fatal(provider, slug)
	}
}

type errorConnection struct{ err error }

func (e errorConnection) Models(context.Context) ([]conn.Model, error) { return nil, e.err }
func (e errorConnection) Stream(context.Context, conn.Request, func(conn.Event) error) error {
	return e.err
}
