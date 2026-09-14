// Package config holds non-secret settings. Secrets are resolved only at use time.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Profile describes one panel. Credentials are referenced by the name of an
// environment variable or a file path; their values are never stored here.
type Profile struct {
	URL string `json:"url,omitempty"`

	// ClientTokenEnv names the variable holding a Client API key (ptlc_...),
	// which acts as the user who created it.
	ClientTokenEnv  string `json:"client_token_env,omitempty"`
	ClientTokenFile string `json:"client_token_file,omitempty"`

	// AppTokenEnv names the variable holding an Application API key (ptla_...),
	// which is panel-administrator scoped and can affect every server.
	AppTokenEnv  string `json:"app_token_env,omitempty"`
	AppTokenFile string `json:"app_token_file,omitempty"`

	// DefaultServer is the short identifier used when a command takes no server.
	DefaultServer string `json:"default_server,omitempty"`

	// AllowHTTP permits plaintext outside loopback for this profile's host.
	AllowHTTP bool `json:"allow_http,omitempty"`
}

type File struct {
	DefaultProfile string             `json:"default_profile"`
	Profiles       map[string]Profile `json:"profiles"`
}

type Settings struct {
	Profile
	ConfigPath, CacheDir, ProfileName string
}

func Paths() (config, cache string, err error) {
	c, e := os.UserConfigDir()
	if e != nil {
		return "", "", e
	}
	k, e := os.UserCacheDir()
	if e != nil {
		return "", "", e
	}
	return filepath.Join(c, "ptero-cli", "config.json"), filepath.Join(k, "ptero-cli"), nil
}

// legacyPath is the configuration written by the earlier Python tool. It is
// read when no ptero-cli configuration exists, so an existing setup keeps
// working without being migrated by hand.
func legacyPath() string {
	c, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(c, "ptero", "config.json")
}

type legacyConfig struct {
	URL           string `json:"url"`
	Token         string `json:"token"`
	AdminToken    string `json:"admin_token"`
	DefaultServer string `json:"default_server"`
}

// Legacy reports the previous tool's settings, if present. Token values are
// returned so they can be used directly; they are never rewritten to disk.
func Legacy() (url, token, adminToken, defaultServer string, found bool) {
	p := legacyPath()
	if p == "" {
		return "", "", "", "", false
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return "", "", "", "", false
	}
	var l legacyConfig
	if json.Unmarshal(b, &l) != nil {
		return "", "", "", "", false
	}
	return l.URL, l.Token, l.AdminToken, l.DefaultServer, l.Token != "" || l.AdminToken != ""
}

func Load(path, name string) (Settings, error) {
	cp, k, e := Paths()
	if e != nil {
		return Settings{}, e
	}
	explicit := path != ""
	if path == "" {
		path = cp
	}

	f := File{DefaultProfile: "default", Profiles: map[string]Profile{"default": {}}}
	b, e := os.ReadFile(path)
	if e == nil {
		if e = json.Unmarshal(b, &f); e != nil {
			return Settings{}, errors.New("invalid configuration JSON")
		}
	} else if !errors.Is(e, os.ErrNotExist) || explicit {
		return Settings{}, fmt.Errorf("read configuration: %w", e)
	}

	if name == "" {
		name = f.DefaultProfile
	}
	if name == "" {
		name = "default"
	}
	p, ok := f.Profiles[name]
	if !ok {
		return Settings{}, fmt.Errorf("profile %q does not exist", name)
	}

	if p.ClientTokenEnv == "" {
		p.ClientTokenEnv = "PTERO_TOKEN"
	}
	if p.AppTokenEnv == "" {
		p.AppTokenEnv = "PTERO_API_KEY"
	}

	// Fall back to the previous tool's configuration for anything unset.
	if lu, _, _, ls, found := Legacy(); found {
		if p.URL == "" {
			p.URL = lu
		}
		if p.DefaultServer == "" {
			p.DefaultServer = ls
		}
	}

	for _, v := range []struct {
		env string
		dst *string
	}{
		{"PTERO_SERVER", &p.URL},
		{"PTERO_DEFAULT_SERVER", &p.DefaultServer},
		{"PTERO_CLI_CACHE_DIR", &k},
	} {
		if s := os.Getenv(v.env); s != "" {
			*v.dst = s
		}
	}

	if p.URL == "" {
		return Settings{}, errors.New("no panel URL configured; set PTERO_SERVER or url in your profile")
	}
	u, e := url.Parse(p.URL)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return Settings{}, errors.New("panel URL must be an HTTP(S) URL without credentials, query, or fragment")
	}

	k, e = filepath.Abs(k)
	if e != nil {
		return Settings{}, e
	}
	return Settings{p, path, k, name}, nil
}

func Secret(env, file string) (string, error) {
	if env != "" {
		if v, ok := os.LookupEnv(env); ok {
			return v, nil
		}
	}
	if file == "" {
		return "", nil
	}
	f, e := os.Open(file)
	if e != nil {
		return "", fmt.Errorf("read secret file: %w", e)
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil {
		return "", fmt.Errorf("read secret file: %w", e)
	}
	if len(b) > 65536 {
		return "", errors.New("secret file exceeds 64 KiB")
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}

// ClientToken resolves the Client API key, falling back to the previous tool's
// configuration so an existing setup keeps working.
func (s Settings) ClientToken() (string, error) {
	v, e := Secret(s.ClientTokenEnv, s.ClientTokenFile)
	if e != nil || v != "" {
		return v, e
	}
	if _, t, _, _, found := Legacy(); found {
		return t, nil
	}
	return "", nil
}

// AppToken resolves the Application (administrator) API key.
func (s Settings) AppToken() (string, error) {
	v, e := Secret(s.AppTokenEnv, s.AppTokenFile)
	if e != nil || v != "" {
		return v, e
	}
	if _, _, a, _, found := Legacy(); found {
		return a, nil
	}
	return "", nil
}

func Init(path string) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(File{
		DefaultProfile: "default",
		Profiles: map[string]Profile{"default": {
			URL:            "https://panel.example.com",
			ClientTokenEnv: "PTERO_TOKEN",
			AppTokenEnv:    "PTERO_API_KEY",
		}},
	})
}
