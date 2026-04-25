package output

import (
	"bytes"
	"strings"
	"testing"
)

func TestJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := JSON(&buf, map[string]any{"name": "xhs", "ok": true}); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, `"name": "xhs"`) || !strings.Contains(text, `"ok": true`) {
		t.Fatalf("unexpected JSON: %s", text)
	}
}

func TestTable(t *testing.T) {
	var buf bytes.Buffer
	if err := Table(&buf, []string{"ID", "NAME"}, [][]string{{"1", "AI工具"}}); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, "ID") || !strings.Contains(text, "AI工具") {
		t.Fatalf("unexpected table output: %q", text)
	}
}
