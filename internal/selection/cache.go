package selection

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
)

// cacheControlTransport adds {"cache_control": {"type": "ephemeral"}} to the
// first content part of every message sent as a content-part array. go-openai
// has no field for it, and wire only ever builds such an array for a message
// with a CacheBreak. Everything else in the body passes through untouched.
type cacheControlTransport struct{ base http.RoundTripper }

func (t cacheControlTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		body, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		if marked, ok := markCacheBreaks(body); ok {
			body = marked
		}
		r = r.Clone(r.Context())
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
	}
	return t.base.RoundTrip(r)
}

func markCacheBreaks(body []byte) ([]byte, bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(body, &top) != nil {
		return nil, false
	}
	var msgs []map[string]json.RawMessage
	if json.Unmarshal(top["messages"], &msgs) != nil {
		return nil, false
	}
	changed := false
	for _, m := range msgs {
		var parts []map[string]json.RawMessage
		if json.Unmarshal(m["content"], &parts) != nil || len(parts) < 2 {
			continue
		}
		parts[0]["cache_control"] = json.RawMessage(`{"type":"ephemeral"}`)
		m["content"], _ = json.Marshal(parts)
		changed = true
	}
	if !changed {
		return nil, false
	}
	top["messages"], _ = json.Marshal(msgs)
	out, err := marshalNoEscape(top)
	return out, err == nil
}

func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
