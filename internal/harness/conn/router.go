package conn

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
)

// Router sends a model "PROVIDER:SLUG" to that provider's connection and a bare slug to Default (ChatGPT).
type Router struct {
	Default   Connection // nil when ChatGPT is not connected
	Providers []string   // key providers Models lists
	Open      func(provider string) (Connection, error)
	// Failed holds, after Models, the providers whose listing failed.
	Failed map[string]error

	mu    sync.Mutex
	conns map[string]Connection
}

// Split cuts a model at the first ":"; no ":" means ChatGPT ("").
func Split(model string) (provider, slug string) {
	if provider, slug, ok := strings.Cut(model, ":"); ok {
		return provider, slug
	}
	return "", model
}

func (r *Router) connection(provider string) (Connection, error) {
	if provider == "" {
		if r.Default == nil {
			return nil, &Error{Category: NotConnected, Provider: "chatgpt"}
		}
		return r.Default, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.conns[provider]; ok {
		return c, nil
	}
	if r.Open == nil {
		return nil, &Error{Category: NotConnected, Provider: provider}
	}
	c, err := r.Open(provider)
	if err != nil {
		return nil, withProvider(err, provider)
	}
	if r.conns == nil {
		r.conns = map[string]Connection{}
	}
	r.conns[provider] = c
	return c, nil
}

func (r *Router) Stream(ctx context.Context, request Request, emit func(Event) error) error {
	provider, slug := Split(request.Model)
	c, err := r.connection(provider)
	if err != nil {
		return err
	}
	request.Model = slug
	return withProvider(c.Stream(ctx, request, emit), provider)
}

func (r *Router) Models(ctx context.Context) ([]Model, error) {
	var all []Model
	r.Failed = map[string]error{}
	if r.Default != nil {
		models, err := r.Default.Models(ctx)
		if err != nil {
			r.Failed["chatgpt"] = err
		}
		all = append(all, models...)
	}
	for _, provider := range r.Providers {
		c, err := r.connection(provider)
		if err != nil {
			if !IsCategory(err, NotConnected) {
				r.Failed[provider] = err
			}
			continue
		}
		models, err := c.Models(ctx)
		if err != nil {
			r.Failed[provider] = withProvider(err, provider)
			continue
		}
		for _, model := range models {
			model.Slug = provider + ":" + model.Slug
			all = append(all, model)
		}
	}
	return all, nil
}

// Has tells whether a provider ("" for ChatGPT) is connected.
func (r *Router) Has(provider string) bool {
	if provider == "" {
		return r.Default != nil
	}
	return slices.Contains(r.Providers, provider)
}

// ProviderOf names the provider of a model for the session log; ChatGPT is "openai" as in spec 035.
func ProviderOf(model string) string {
	if provider, _ := Split(model); provider != "" {
		return provider
	}
	return "openai"
}

// withProvider names the provider on a connection error, for the hint "cerne agent connect NAME".
func withProvider(err error, provider string) error {
	var e *Error
	if provider != "" && errors.As(err, &e) && e.Provider == "" {
		e.Provider = provider
	}
	return err
}
