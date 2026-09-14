package config

import (
	"os"
	"path/filepath"
	"testing"
)

func isolate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, v := range []string{"PTERO_SERVER", "PTERO_TOKEN", "PTERO_API_KEY", "PTERO_DEFAULT_SERVER"} {
		t.Setenv(v, "")
	}
	return dir
}

func TestEnvironmentOverridesProfile(t *testing.T) {
	dir := isolate(t)
	p := filepath.Join(dir, "cfg.json")
	os.WriteFile(p, []byte(`{"default_profile":"d","profiles":{"d":{"url":"https://from-file.example"}}}`), 0o600)

	s, err := Load(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "https://from-file.example" {
		t.Errorf("URL = %q", s.URL)
	}

	t.Setenv("PTERO_SERVER", "https://from-env.example")
	s, err = Load(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "https://from-env.example" {
		t.Errorf("environment should win: %q", s.URL)
	}
}

func TestSecretsAreNeverStoredInTheProfile(t *testing.T) {
	dir := isolate(t)
	p := filepath.Join(dir, "cfg.json")
	if err := Init(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, s := range []string{"ptlc_", "ptla_", "password", "secret"} {
		if containsFold(string(b), s) {
			t.Errorf("a fresh config mentions %q; it should only name variables", s)
		}
	}
	info, _ := os.Stat(p)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %v, want 0600", info.Mode().Perm())
	}
	if err := Init(p); err == nil {
		t.Error("init must refuse to overwrite an existing file")
	}
}

func TestURLValidation(t *testing.T) {
	dir := isolate(t)
	p := filepath.Join(dir, "cfg.json")
	for _, bad := range []string{
		"ftp://panel.example.com",
		"https://user:pass@panel.example.com",
		"https://panel.example.com?token=x",
		"not-a-url",
	} {
		os.WriteFile(p, []byte(`{"default_profile":"d","profiles":{"d":{"url":"`+bad+`"}}}`), 0o600)
		if _, err := Load(p, ""); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestMissingURLIsReported(t *testing.T) {
	dir := isolate(t)
	p := filepath.Join(dir, "cfg.json")
	os.WriteFile(p, []byte(`{"default_profile":"d","profiles":{"d":{}}}`), 0o600)
	if _, err := Load(p, ""); err == nil {
		t.Fatal("a profile with no panel URL should be rejected")
	}
}

func TestLegacyFallback(t *testing.T) {
	dir := isolate(t)
	legacy := filepath.Join(dir, "ptero")
	os.MkdirAll(legacy, 0o700)
	os.WriteFile(filepath.Join(legacy, "config.json"),
		[]byte(`{"url":"https://legacy.example","token":"ptlc_x","admin_token":"ptla_y","default_server":"srv1"}`), 0o600)

	s, err := Load("", "")
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "https://legacy.example" || s.DefaultServer != "srv1" {
		t.Errorf("legacy settings not applied: %+v", s.Profile)
	}
	ct, _ := s.ClientToken()
	at, _ := s.AppToken()
	if ct != "ptlc_x" || at != "ptla_y" {
		t.Errorf("legacy tokens not resolved: %q %q", ct, at)
	}
}

func TestUnknownProfile(t *testing.T) {
	dir := isolate(t)
	p := filepath.Join(dir, "cfg.json")
	os.WriteFile(p, []byte(`{"default_profile":"d","profiles":{"d":{"url":"https://x.example"}}}`), 0o600)
	if _, err := Load(p, "nope"); err == nil {
		t.Fatal("an unknown profile should be an error")
	}
}

func containsFold(h, n string) bool {
	hl, nl := []rune(h), []rune(n)
	lower := func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return r
	}
	for i := 0; i+len(nl) <= len(hl); i++ {
		ok := true
		for j := range nl {
			if lower(hl[i+j]) != lower(nl[j]) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
