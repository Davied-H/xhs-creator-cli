package xhs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadManifestAndPreviewValidation(t *testing.T) {
	image := writeTinyPNG(t)
	path := filepath.Join(t.TempDir(), "manifest.json")
	data := `{"title":"标题","content":"正文","images":[` + strconvQuote(image) + `],"topics":["AI Agent"],"copyable":true}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest, err := LoadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := manifest.Preview()
	if err != nil {
		t.Fatal(err)
	}
	if preview.Title != "标题" || len(preview.Images) != 1 || preview.Visibility != "public" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
}

func TestBuildPublishPayloadShape(t *testing.T) {
	manifest := Manifest{Title: "标题", Content: "正文", Images: []string{"/tmp/a.png"}}
	images := []ImageUploadResult{{
		FileID:    "spectrum/file",
		Width:     900,
		Height:    1200,
		MIMEType:  "image/png",
		SizeBytes: 2048,
	}}
	topics := []Topic{{ID: "topic-id", Name: "AI Agent", Type: "topic"}}
	payload, err := BuildPublishPayload(manifest, images, topics)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{`"common"`, `"image_info"`, `"video_info"`, `"business_binds"`, `"file_id":"spectrum/file"`, `#AI Agent[话题]#`} {
		if !strings.Contains(text, want) {
			t.Fatalf("payload missing %s: %s", want, text)
		}
	}
	for _, secret := range []string{"token", "authorization", "X-s", "X-t"} {
		if strings.Contains(text, secret) {
			t.Fatalf("payload contains sensitive word %q: %s", secret, text)
		}
	}
}

func TestRedactSensitive(t *testing.T) {
	text := RedactSensitive(`{"token":"abc","authorization":"secret","xsec_token":"x"}`)
	for _, secret := range []string{"abc", "secret", `"x"`} {
		if strings.Contains(text, secret) {
			t.Fatalf("redaction failed: %s", text)
		}
	}
}

func writeTinyPNG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tiny.png")
	if err := os.WriteFile(path, []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41,
		0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x03, 0x01, 0x01, 0x00, 0xc9, 0xfe, 0x92,
		0xef, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
		0x44, 0xae, 0x42, 0x60, 0x82,
	}, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func strconvQuote(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}
