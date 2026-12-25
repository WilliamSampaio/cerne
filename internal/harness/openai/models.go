package openai

import (
	"context"
	"encoding/json"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"io"
	"net/http"
	"strings"
)

type ClientConfig struct {
	APIBase string
	HTTP    *http.Client
	Token   string
}
type Client struct {
	apiBase string
	http    *http.Client
	token   string
}

func New(config ClientConfig) *Client {
	client := config.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	return &Client{apiBase: strings.TrimRight(config.APIBase, "/"), http: client, token: config.Token}
}
func (c *Client) Models(ctx context.Context) ([]conn.Model, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		var body []byte
		body, _ = io.ReadAll(res.Body)
		return nil, classify(res.StatusCode, body)
	}
	var data struct {
		Models []struct {
			Slug          string `json:"slug"`
			Visibility    string `json:"visibility"`
			ContextWindow int    `json:"context_window"`
			ContextLength int    `json:"context_length"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		return nil, err
	}
	models := make([]conn.Model, 0, len(data.Models))
	for _, model := range data.Models {
		if model.Visibility != "list" {
			continue
		}
		window := model.ContextWindow
		if window == 0 {
			window = model.ContextLength
		}
		if window == 0 {
			window = 128000
		}
		models = append(models, conn.Model{Slug: model.Slug, ContextWindow: window})
	}
	return models, nil
}
