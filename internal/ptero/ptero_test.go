package ptero

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pterocli.local/ptero/internal/httpx"
)

func newTestClient(base string) *Client {
	h := httpx.New(5*time.Second, false, true)
	h.CaptureErrorBody = true
	return New(Options{HTTP: h, BaseURL: base, ClientToken: "ptlc_test", AppToken: "ptla_test"})
}

func TestMissingTokensAreNamed(t *testing.T) {
	c := New(Options{HTTP: httpx.New(time.Second, false, true), BaseURL: "http://example.invalid"})
	if _, err := c.Servers(context.Background()); err != ErrNoClientToken {
		t.Errorf("client call without a key: %v", err)
	}
	if _, err := c.Users(context.Background()); err != ErrNoAppToken {
		t.Errorf("application call without a key: %v", err)
	}
	// The two errors must point at different places in the panel.
	if !strings.Contains(ErrNoAppToken.Error(), "/admin/api") ||
		!strings.Contains(ErrNoClientToken.Error(), "/account/api") {
		t.Error("errors should name where each key is created")
	}
}

// The Client and Application keys must never be interchanged.
func TestEachAPIUsesItsOwnToken(t *testing.T) {
	var seen = map[string]string{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind := "client"
		if strings.Contains(r.URL.Path, "/application/") {
			kind = "application"
		}
		seen[kind] = r.Header.Get("Authorization")
		w.Write([]byte(`{"data":[]}`))
	}))
	defer ts.Close()

	c := newTestClient(ts.URL)
	if _, err := c.Servers(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Users(context.Background()); err != nil {
		t.Fatal(err)
	}
	if seen["client"] != "Bearer ptlc_test" {
		t.Errorf("client API used %q", seen["client"])
	}
	if seen["application"] != "Bearer ptla_test" {
		t.Errorf("application API used %q", seen["application"])
	}
}

func TestPanelErrorsAreExplained(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		w.Write([]byte(`{"errors":[{"code":"ValidationException","status":"422","detail":"The name field is required."}]}`))
	}))
	defer ts.Close()

	err := newTestClient(ts.URL).Rename(context.Background(), "abc", "")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "The name field is required.") {
		t.Errorf("the panel's own explanation should be surfaced: %v", err)
	}
}

func TestStatusHintsAreAdded(t *testing.T) {
	for status, want := range map[int]string{
		401: "account/api",
		403: "allowlist",
		409: "not in a state",
		500: "database host",
	} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		err := newTestClient(ts.URL).Reinstall(context.Background(), "abc")
		ts.Close()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("HTTP %d should hint at %q, got %v", status, want, err)
		}
	}
}

func TestPowerRejectsUnknownSignal(t *testing.T) {
	c := newTestClient("http://example.invalid")
	if err := c.Power(context.Background(), "abc", "destroy"); err == nil {
		t.Fatal("unknown power signals must be rejected before the request")
	}
}

func TestCreateTaskRejectsUnknownAction(t *testing.T) {
	c := newTestClient("http://example.invalid")
	if _, err := c.CreateTask(context.Background(), "abc", 1, "rm-rf", "", 0, false); err == nil {
		t.Fatal("unknown task actions must be rejected before the request")
	}
}

func TestListsDecodeIntoAttributes(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
			{"object": "server", "attributes": map[string]any{"identifier": "abc123", "name": "One"}},
			{"object": "server", "attributes": map[string]any{"identifier": "def456", "name": "Two"}},
		}})
	}))
	defer ts.Close()

	ss, err := newTestClient(ts.URL).Servers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 2 || ss[0].Identifier != "abc123" || ss[1].Name != "Two" {
		t.Errorf("servers = %+v", ss)
	}
}

// UpdateBuild must preserve fields the caller did not ask to change, because
// the panel replaces the whole build object.
func TestUpdateBuildPreservesUntouchedLimits(t *testing.T) {
	var got map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{}`))
	}))
	defer ts.Close()

	cur := Server{}
	cur.Limits.Memory, cur.Limits.Disk, cur.Limits.CPU = 2048, 10240, 200
	cur.FeatureLimits.Backups, cur.FeatureLimits.Databases = 5, 2

	newMem := 4096
	err := newTestClient(ts.URL).UpdateBuild(context.Background(), 7, cur, BuildSpec{Memory: &newMem})
	if err != nil {
		t.Fatal(err)
	}
	if got["memory"].(float64) != 4096 {
		t.Errorf("memory = %v, want the new value", got["memory"])
	}
	if got["disk"].(float64) != 10240 || got["cpu"].(float64) != 200 {
		t.Errorf("untouched limits were lost: %v", got)
	}
	fl := got["feature_limits"].(map[string]any)
	if fl["backups"].(float64) != 5 || fl["databases"].(float64) != 2 {
		t.Errorf("feature limits were lost: %v", fl)
	}
}
