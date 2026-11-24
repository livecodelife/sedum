package selection

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/livecodelife/sedum/internal/catalog"
	"github.com/livecodelife/sedum/internal/expand"
)

func TestPromptCacheLeadsWithCatalogAndKeepsContentWhole(t *testing.T) {
	req := railsRequest(t)
	set := func(on bool) Message {
		req.PromptCache = on
		cat := catalog.Build(expand.Packages(req.Files), catalog.Options{})
		m, err := Prompt(req, cat)
		if err != nil {
			t.Fatal(err)
		}
		return m[1]
	}
	off, on := set(false), set(true)
	if off.CacheBreak != 0 {
		t.Fatalf("default prompt carries a cache break")
	}
	if on.CacheBreak <= 0 || !strings.HasPrefix(on.Content, "## Actions\n\n") ||
		!strings.HasSuffix(on.Content[:on.CacheBreak], "\n") || !strings.Contains(on.Content[on.CacheBreak:], "## The change") {
		t.Fatalf("cache prompt malformed (break %d)", on.CacheBreak)
	}
	if strings.Contains(on.Content[on.CacheBreak:], "## Actions") {
		t.Errorf("catalog appears after the break")
	}
}

func TestPromptCacheSendsCacheControlOnlyWhenAsked(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		w.Header().Set("content-type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"{}"}}]}`)
	}))
	defer srv.Close()
	t.Setenv(EnvBaseURL, srv.URL)
	t.Setenv(EnvAPIKey, "k")
	msgs := []Message{{Role: RoleSystem, Content: "sys"}, {Role: RoleUser, Content: "CATALOG\nrest", CacheBreak: 8}}

	plain, _ := NewOpenAI("m")
	cached, _ := NewOpenAI("m")
	cached.WithPromptCache()
	for _, c := range []*OpenAI{plain, cached} {
		if _, err := c.Complete(context.Background(), msgs); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(bodies[0], "cache_control") || !strings.Contains(bodies[0], `"content":"CATALOG\nrest"`) {
		t.Errorf("default request changed: %s", bodies[0])
	}
	if strings.Count(bodies[1], "cache_control") != 1 ||
		!strings.Contains(bodies[1], `{"cache_control":{"type":"ephemeral"},"text":"CATALOG\n","type":"text"}`) ||
		!strings.Contains(bodies[1], `"text":"rest"`) || !strings.Contains(bodies[1], `"content":"sys"`) {
		t.Errorf("cached request wrong: %s", bodies[1])
	}
}
