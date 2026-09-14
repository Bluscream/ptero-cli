package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func execute(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	c := New(strings.NewReader(stdin), &out, &errOut)
	c.SetArgs(args)
	err := c.ExecuteContext(context.Background())
	return out.String(), errOut.String(), err
}

// panelEnv points the CLI at a fake panel with credentials in the environment.
func panelEnv(t *testing.T, url string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("PTERO_SERVER", url)
	t.Setenv("PTERO_TOKEN", "ptlc_test")
	t.Setenv("PTERO_API_KEY", "ptla_test")
	t.Setenv("PTERO_DEFAULT_SERVER", "abc123")
}

func fakePanel(t *testing.T, routes map[string]string) (*httptest.Server, *[]string) {
	t.Helper()
	var hits []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.Method+" "+r.URL.Path)
		for path, body := range routes {
			if r.URL.Path == path {
				w.Write([]byte(body))
				return
			}
		}
		w.Write([]byte(`{"data":[]}`))
	}))
	return s, &hits
}

func TestStartupRedactsSecretsByDefault(t *testing.T) {
	body := `{"object":"list","data":[
	  {"attributes":{"name":"Admin","env_variable":"ADMIN_PASSWORD","server_value":"hunter2000","is_editable":true}},
	  {"attributes":{"name":"Players","env_variable":"MAX_PLAYERS","server_value":"64","is_editable":true}}
	],"meta":{"startup_command":"./server --pass hunter2000 --max 64"}}`
	s, _ := fakePanel(t, map[string]string{"/api/client/servers/abc123/startup": body})
	defer s.Close()
	panelEnv(t, s.URL)

	out, _, err := execute(t, "", "--allow-http", "startup", "list")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "hunter2000") {
		t.Errorf("the secret leaked:\n%s", out)
	}
	if !strings.Contains(out, "<redacted") {
		t.Errorf("expected a redaction marker:\n%s", out)
	}
	// The startup command interpolates the same value and must be filtered too.
	if !strings.Contains(out, "--pass <redacted>") {
		t.Errorf("startup command still carries the secret:\n%s", out)
	}
	if !strings.Contains(out, "64") {
		t.Errorf("non-secret values should still be shown:\n%s", out)
	}

	out, _, err = execute(t, "", "--allow-http", "startup", "list", "--show-secrets")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "hunter2000") {
		t.Errorf("--show-secrets should reveal the value:\n%s", out)
	}
}

func TestDestructiveCommandsRequireConfirmation(t *testing.T) {
	s, hits := fakePanel(t, nil)
	defer s.Close()
	panelEnv(t, s.URL)

	for _, args := range [][]string{
		{"--allow-http", "kill"},
		{"--allow-http", "reinstall"},
		{"--allow-http", "backup", "delete", "uuid-1"},
		{"--allow-http", "db", "delete", "1"},
		{"--allow-http", "files", "rm", "/world"},
	} {
		before := len(*hits)
		if _, _, err := execute(t, "no\n", args...); err == nil {
			t.Errorf("%v should abort without confirmation", args)
		}
		for _, h := range (*hits)[before:] {
			if strings.HasPrefix(h, "POST") || strings.HasPrefix(h, "DELETE") {
				t.Errorf("%v performed %s despite being declined", args, h)
			}
		}
	}
}

func TestYesSkipsConfirmation(t *testing.T) {
	s, hits := fakePanel(t, nil)
	defer s.Close()
	panelEnv(t, s.URL)

	if _, _, err := execute(t, "", "--allow-http", "--yes", "kill"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range *hits {
		if h == "POST /api/client/servers/abc123/power" {
			found = true
		}
	}
	if !found {
		t.Errorf("--yes should have sent the power signal, saw %v", *hits)
	}
}

func TestAdminCommandsUseTheApplicationAPI(t *testing.T) {
	s, hits := fakePanel(t, nil)
	defer s.Close()
	panelEnv(t, s.URL)

	if _, _, err := execute(t, "", "--allow-http", "admin", "nodes"); err != nil {
		t.Fatal(err)
	}
	if len(*hits) == 0 || !strings.Contains((*hits)[0], "/api/application/nodes") {
		t.Errorf("admin nodes hit %v", *hits)
	}
}

func TestMissingAppKeyIsExplained(t *testing.T) {
	s, _ := fakePanel(t, nil)
	defer s.Close()
	panelEnv(t, s.URL)
	t.Setenv("PTERO_API_KEY", "")

	_, _, err := execute(t, "", "--allow-http", "admin", "users")
	if err == nil || !strings.Contains(err.Error(), "admin/api") {
		t.Fatalf("expected guidance about the Application key, got %v", err)
	}
}

func TestServerResolutionPrefersExplicitFlag(t *testing.T) {
	s, hits := fakePanel(t, nil)
	defer s.Close()
	panelEnv(t, s.URL)

	if _, _, err := execute(t, "", "--allow-http", "--server", "zzz999", "status"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains((*hits)[0], "zzz999") {
		t.Errorf("--server was ignored: %v", *hits)
	}
}

func TestAmbiguousServerIsReported(t *testing.T) {
	body := `{"data":[{"attributes":{"identifier":"aaa","name":"One"}},{"attributes":{"identifier":"bbb","name":"Two"}}]}`
	s, _ := fakePanel(t, map[string]string{"/api/client": body})
	defer s.Close()
	panelEnv(t, s.URL)
	t.Setenv("PTERO_DEFAULT_SERVER", "")

	_, _, err := execute(t, "", "--allow-http", "status")
	if err == nil || !strings.Contains(err.Error(), "several servers") {
		t.Fatalf("expected an ambiguity error listing the options, got %v", err)
	}
	if !strings.Contains(err.Error(), "aaa") || !strings.Contains(err.Error(), "bbb") {
		t.Errorf("the error should list the candidates: %v", err)
	}
}

func TestOutputFormats(t *testing.T) {
	body := `{"data":[{"attributes":{"identifier":"abc123","name":"Test","node":"n1"}}]}`
	s, _ := fakePanel(t, map[string]string{"/api/client": body})
	defer s.Close()
	panelEnv(t, s.URL)

	table, _, err := execute(t, "", "--allow-http", "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(table, "IDENTIFIER") && !strings.Contains(table, "ID") {
		t.Errorf("table output missing a header:\n%s", table)
	}

	js, _, err := execute(t, "", "--allow-http", "-o", "json", "list")
	if err != nil {
		t.Fatal(err)
	}
	var parsed []map[string]any
	if e := json.Unmarshal([]byte(js), &parsed); e != nil {
		t.Fatalf("json output is not valid JSON: %v\n%s", e, js)
	}

	if _, _, err := execute(t, "", "--allow-http", "-o", "nonsense", "list"); err == nil {
		t.Error("an invalid --output should be rejected")
	}
}

func TestLegacyConfigIsRead(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, v := range []string{"PTERO_SERVER", "PTERO_TOKEN", "PTERO_API_KEY", "PTERO_DEFAULT_SERVER"} {
		t.Setenv(v, "")
	}
	legacy := filepath.Join(dir, "ptero")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"url":"https://panel.example.com","token":"ptlc_legacy","admin_token":"ptla_legacy","default_server":"leg123"}`
	if err := os.WriteFile(filepath.Join(legacy, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	out, _, err := execute(t, "", "-o", "json", "config", "show")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "panel.example.com") || !strings.Contains(out, "leg123") {
		t.Errorf("the previous tool's settings should be picked up:\n%s", out)
	}
	// Token values must not appear in config output.
	if strings.Contains(out, "ptlc_legacy") || strings.Contains(out, "ptla_legacy") {
		t.Errorf("config show leaked a credential:\n%s", out)
	}
}
