package openai

import (
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListModelsFiltersVisibilityAndContextWindow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"models":[{"slug":"hidden","visibility":"private"},{"slug":"one","visibility":"list","context_window":64000},{"slug":"two","visibility":"list","supported_reasoning_levels":[{"effort":"high"},{"effort":"medium"},{"effort":"xhigh"}]}]}`))
	}))
	defer server.Close()
	client := New(ClientConfig{APIBase: server.URL, HTTP: server.Client(), Token: "token"})
	models, err := client.Models(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0].Slug != "one" || models[0].ContextWindow != 64000 || models[1].ContextWindow != 128000 || strings.Join(models[0].Efforts, ",") != "low,medium,high" || strings.Join(models[1].Efforts, ",") != "medium,high" {
		t.Fatalf("%#v", models)
	}
}

func TestListModelsMapsSubscriptionErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"error":{"code":"subscription_sharing_user_not_eligible"}}`))
	}))
	defer server.Close()
	client := New(ClientConfig{APIBase: server.URL, HTTP: server.Client(), Token: "token"})
	if err := mustModels(client, t); err == nil || !conn.IsCategory(err, conn.NotEligible) {
		t.Fatalf("%v", err)
	}
}
func mustModels(c *Client, t *testing.T) error { _, err := c.Models(t.Context()); return err }
