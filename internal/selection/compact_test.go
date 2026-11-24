package selection

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// With CompactCatalog the catalog section is the same JSON document, only
// without indentation; without it the prompt is unchanged.
func TestCompactCatalogIsTheSameDocumentInFewerBytes(t *testing.T) {
	req := railsRequest(t)
	def := promptFor(t, req)
	req.CompactCatalog = true
	compact := promptFor(t, req)

	const marker = "\n## Actions\n\n"
	d := def[strings.Index(def, marker)+len(marker):]
	c := compact[strings.Index(compact, marker)+len(marker):]
	if def[:strings.Index(def, marker)] != compact[:strings.Index(compact, marker)] {
		t.Fatalf("the prompt before the catalog changed")
	}
	if len(c) >= len(d) || strings.Contains(c[:len(c)-1], "\n") {
		t.Fatalf("catalog not compact: %d vs %d bytes", len(c), len(d))
	}
	var a, b bytes.Buffer
	if err := json.Compact(&a, []byte(d)); err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&b, []byte(c)); err != nil {
		t.Fatal(err)
	}
	if a.String() != b.String() {
		t.Fatalf("compact catalog differs in content")
	}
}
