package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolvePrecedence(t *testing.T) {
	t.Setenv(envConfigDir, filepath.Join(t.TempDir(), "env"))
	explicit := filepath.Join(t.TempDir(), "explicit")
	paths, err := Resolve(explicit)
	if err != nil {
		t.Fatal(err)
	}
	if paths.ConfigDir != explicit {
		t.Fatalf("ConfigDir = %q, want %q", paths.ConfigDir, explicit)
	}
	paths, err = Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if paths.ConfigDir != os.Getenv(envConfigDir) {
		t.Fatalf("ConfigDir = %q, want env dir", paths.ConfigDir)
	}
}

func TestCookieHeaderForURL(t *testing.T) {
	state := &StorageState{Cookies: []Cookie{
		{Name: "web_session", Value: "s", Domain: ".xiaohongshu.com", Path: "/", Expires: -1},
		{Name: "host_only", Value: "h", Domain: "creator.xiaohongshu.com", Path: "/api", Expires: -1},
		{Name: "other", Value: "o", Domain: "example.com", Path: "/", Expires: -1},
	}}
	header, err := CookieHeaderForURL(state, "https://creator.xiaohongshu.com/api/galaxy/user/info")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(header, "web_session=s") || !strings.Contains(header, "host_only=h") {
		t.Fatalf("missing expected cookies: %q", header)
	}
	if strings.Contains(header, "other=o") {
		t.Fatalf("included wrong-domain cookie: %q", header)
	}
}

func TestLoadStorageState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage-state.json")
	data := `{
		"cookies": [
			{"name":"web_session","value":"s","domain":".xiaohongshu.com","path":"/","expires":-1,"httpOnly":true,"secure":true}
		],
		"origins": [
			{"origin":"https://creator.xiaohongshu.com","localStorage":[{"name":"k","value":"v"}]}
		]
	}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := LoadStorageState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !HasCookie(state, "web_session") {
		t.Fatal("web_session not found")
	}
	if got := LocalStorageValue(state, "https://creator.xiaohongshu.com", "k"); got != "v" {
		t.Fatalf("localStorage value = %q", got)
	}
}
