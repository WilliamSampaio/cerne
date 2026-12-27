package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

var acceptedAfter = 5 * time.Second

// CheckKey tells whether the provider takes the key, for the ones, such as NVIDIA, that list their models to anyone.
// It asks for one token. checked is false when the provider gave no way to tell.
func (c *Client) CheckKey(ctx context.Context, models []conn.Model) (checked bool, err error) {
	bogus := New(c.base, "cerne-key-check", c.http)
	if _, err := bogus.Models(ctx); conn.IsCategory(err, conn.LoginRequired) {
		return true, nil // the listing itself needs a key, and it took this one
	}
	for _, model := range models[:min(len(models), 10)] {
		err := bogus.oneToken(ctx, model.Slug)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if err == nil {
			return false, nil // it answers any key, such as a local server
		}
		if !conn.IsCategory(err, conn.LoginRequired) {
			continue // not a chat model, for example: it says nothing about the key
		}
		// Here a wrong key is refused at once, so any other answer, or a model still thinking, means a good one.
		wait, cancel := context.WithTimeout(ctx, acceptedAfter)
		defer cancel()
		err = c.oneToken(wait, model.Slug)
		switch {
		case ctx.Err() != nil:
			return false, ctx.Err()
		case conn.IsCategory(err, conn.LoginRequired):
			return true, err
		case conn.IsCategory(err, conn.Network) && wait.Err() == nil:
			return false, nil
		}
		return true, nil
	}
	return false, nil
}

func (c *Client) oneToken(ctx context.Context, model string) error {
	body, _ := json.Marshal(map[string]any{"model": model, "max_tokens": 1, "messages": []map[string]string{{"role": "user", "content": "hi"}}})
	res, err := c.do(ctx, http.MethodPost, "/chat/completions", body)
	if err == nil {
		res.Body.Close()
	}
	return err
}
