package chat

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

// TestCheckKeyWithAPublicListing: as NVIDIA does, the listing takes any key, embed is not found for anyone, and gated
// is not found for a good key whose account lacks it.
func TestCheckKeyWithAPublicListing(t *testing.T) {
	old := acceptedAfter
	acceptedAfter = 200 * time.Millisecond
	defer func() { acceptedAfter = old }()
	var open, private atomic.Bool // the server reads them on its own goroutines
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		good := open.Load() || r.Header.Get("Authorization") == "Bearer good"
		if strings.HasSuffix(r.URL.Path, "/models") {
			if private.Load() && !good {
				w.WriteHeader(401)
				return
			}
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		var body struct{ Model string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case body.Model == "embed":
			w.WriteHeader(404)
		case !good:
			w.WriteHeader(403)
		case body.Model == "slow":
			time.Sleep(2 * acceptedAfter)
		case body.Model == "gated":
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	check := func(key string, slugs ...string) (bool, error) {
		var models []conn.Model
		for _, slug := range slugs {
			models = append(models, conn.Model{Slug: slug})
		}
		return New(s.URL, key, nil).CheckKey(t.Context(), models)
	}
	for _, slugs := range [][]string{{"embed", "chat"}, {"embed", "gated"}, {"slow"}} {
		if checked, err := check("good", slugs...); !checked || err != nil {
			t.Errorf("good key, %v: %v %v", slugs, checked, err)
		}
		if _, err := check("typo", slugs...); !conn.IsCategory(err, conn.LoginRequired) {
			t.Errorf("wrong key, %v: %v", slugs, err)
		}
	}
	if checked, err := check("typo", "embed"); checked || err != nil {
		t.Errorf("nothing to tell by: %v %v", checked, err)
	}
	open.Store(true)
	if checked, err := check("any", "chat"); checked || err != nil {
		t.Errorf("a server without keys: %v %v", checked, err)
	}
	open.Store(false)
	private.Store(true)
	if checked, err := check("good"); !checked || err != nil {
		t.Errorf("private listing: %v %v", checked, err)
	}
}
