// Package ptero talks to a Pterodactyl panel.
//
// The panel exposes two separate APIs with separate credentials. The Client
// API (ptlc_ keys) acts as the user who created the key and covers the servers
// that user can see. The Application API (ptla_ keys) is administrator-scoped
// and reaches every server, user and node on the panel. They are deliberately
// modelled as one client with an explicit API selector, so no call can
// silently escalate from one to the other.
package ptero

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"pterocli.local/ptero/internal/httpx"
)

// API selects which of the panel's two APIs a call targets.
type API string

const (
	ClientAPI API = "client"
	AppAPI    API = "application"
)

type Options struct {
	HTTP        *httpx.Client
	BaseURL     string
	ClientToken string
	AppToken    string
}

type Client struct{ Options }

func New(o Options) *Client { return &Client{o} }

// ErrNoClientToken and ErrNoAppToken name the credential that is missing and
// where it comes from, since the two are issued in different places.
var (
	ErrNoClientToken = errors.New(
		"no Client API key configured. Create one at <panel>/account/api and set PTERO_TOKEN")
	ErrNoAppToken = errors.New(
		"no Application API key configured. This is an administrator key, created at " +
			"<panel>/admin/api, and is separate from the Client key. Set PTERO_API_KEY")
)

func (c *Client) token(api API) (string, error) {
	if api == AppAPI {
		if c.AppToken == "" {
			return "", ErrNoAppToken
		}
		return c.AppToken, nil
	}
	if c.ClientToken == "" {
		return "", ErrNoClientToken
	}
	return c.ClientToken, nil
}

// APIError carries a panel error response, which is far more useful than the
// bare status code: Pterodactyl explains refusals in a structured errors array.
type APIError struct {
	Status int
	Errors []struct {
		Code   string `json:"code"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	}
	Raw string
}

func (e *APIError) Error() string {
	if len(e.Errors) > 0 {
		parts := make([]string, 0, len(e.Errors))
		for _, x := range e.Errors {
			d := x.Detail
			if d == "" {
				d = x.Code
			}
			parts = append(parts, d)
		}
		return fmt.Sprintf("panel refused the request (HTTP %d): %s", e.Status, strings.Join(parts, "; "))
	}
	if e.Raw != "" {
		return fmt.Sprintf("panel returned HTTP %d: %s", e.Status, e.Raw)
	}
	return fmt.Sprintf("panel returned HTTP %d", e.Status)
}

var safeSegment = strings.NewReplacer("/", "", "\\", "", "?", "", "#", "")

// Path builds an API path from a fixed template and caller-supplied segments.
// Segments are escaped rather than interpolated, so an identifier cannot climb
// out of its position in the path.
func Path(api API, format string, segments ...string) string {
	escaped := make([]any, len(segments))
	for i, s := range segments {
		escaped[i] = url.PathEscape(safeSegment.Replace(s))
	}
	return "api/" + string(api) + fmt.Sprintf(format, escaped...)
}

// Do performs a request against one of the panel APIs.
func (c *Client) Do(ctx context.Context, api API, method, path string, query url.Values, body any) ([]byte, error) {
	tok, err := c.token(api)
	if err != nil {
		return nil, err
	}
	endpoint, err := httpx.Endpoint(c.BaseURL, path, c.HTTP.AllowHTTP)
	if err != nil {
		return nil, err
	}

	var payload []byte
	h := make(http.Header)
	h.Set("Authorization", "Bearer "+tok)
	h.Set("Accept", "application/json")
	if body != nil {
		switch v := body.(type) {
		case []byte:
			payload = v
		case string:
			payload = []byte(v)
		default:
			payload, err = json.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("encode request body: %w", err)
			}
		}
		h.Set("Content-Type", "application/json")
	}

	r, err := c.HTTP.DoFull(ctx, strings.ToUpper(method), endpoint, query, payload, h)
	if err != nil {
		var se *httpx.StatusError
		if errors.As(err, &se) {
			return nil, c.describe(se.Code, se.Body)
		}
		return nil, err
	}
	return r.Body, nil
}

// DoDetail is Do, but surfaces the panel's own error body. httpx deliberately
// discards response bodies on failure to avoid echoing credentials, so error
// detail is fetched only for the status codes where the panel explains itself.
func (c *Client) describe(status int, body []byte) error {
	e := &APIError{Status: status}
	if len(body) > 0 {
		var parsed struct {
			Errors []struct {
				Code   string `json:"code"`
				Status string `json:"status"`
				Detail string `json:"detail"`
			} `json:"errors"`
		}
		if json.Unmarshal(body, &parsed) == nil {
			e.Errors = parsed.Errors
		}
	}
	switch status {
	case http.StatusUnauthorized:
		e.Raw = "the API key was rejected. Client keys come from <panel>/account/api and Application keys from <panel>/admin/api"
	case http.StatusForbidden:
		e.Raw = "the key lacks permission for this operation, or your IP is not on the key's allowlist"
	case http.StatusNotFound:
		e.Raw = "no such resource, or the key cannot see it"
	case http.StatusConflict:
		e.Raw = "the server is not in a state that allows this (for example still installing, or already running)"
	case http.StatusTooManyRequests:
		e.Raw = "rate limited by the panel"
	case http.StatusInternalServerError:
		e.Raw = "the panel itself errored. For databases this usually means no database host " +
			"is configured under <panel>/admin/databases, or the server has no database allowance"
	}
	return e
}

// JSON performs a request and decodes the response into v.
func (c *Client) JSON(ctx context.Context, api API, method, path string, query url.Values, body, v any) error {
	b, err := c.Do(ctx, api, method, path, query, body)
	if err != nil {
		return err
	}
	if v == nil || len(strings.TrimSpace(string(b))) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("decode panel response: %w", err)
	}
	return nil
}

// --- shared response shapes -------------------------------------------------

type item[T any] struct {
	Object     string `json:"object"`
	Attributes T      `json:"attributes"`
}

type list[T any] struct {
	Data []item[T] `json:"data"`
	Meta struct {
		Pagination struct {
			Total       int `json:"total"`
			Count       int `json:"count"`
			PerPage     int `json:"per_page"`
			CurrentPage int `json:"current_page"`
			TotalPages  int `json:"total_pages"`
		} `json:"pagination"`
	} `json:"meta"`
}

func collect[T any](l list[T]) []T {
	out := make([]T, 0, len(l.Data))
	for _, d := range l.Data {
		out = append(out, d.Attributes)
	}
	return out
}

// --- servers ----------------------------------------------------------------

type Server struct {
	Identifier  string `json:"identifier"`
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Node        string `json:"node"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Suspended   bool   `json:"is_suspended"`
	Installing  bool   `json:"is_installing"`
	Limits      struct {
		Memory  int `json:"memory"`
		Swap    int `json:"swap"`
		Disk    int `json:"disk"`
		IO      int `json:"io"`
		CPU     int `json:"cpu"`
		Threads any `json:"threads"`
	} `json:"limits"`
	FeatureLimits struct {
		Databases   int `json:"databases"`
		Allocations int `json:"allocations"`
		Backups     int `json:"backups"`
	} `json:"feature_limits"`
	SFTPDetails struct {
		IP   string `json:"ip"`
		Port int    `json:"port"`
	} `json:"sftp_details"`
	// Application API only.
	ID         int    `json:"id"`
	User       int    `json:"user"`
	Egg        int    `json:"egg"`
	Nest       int    `json:"nest"`
	ExternalID string `json:"external_id"`
}

func (c *Client) Servers(ctx context.Context) ([]Server, error) {
	var l list[Server]
	err := c.JSON(ctx, ClientAPI, "GET", "api/client", nil, nil, &l)
	return collect(l), err
}

func (c *Client) Server(ctx context.Context, id string) (Server, error) {
	var i item[Server]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s", id), nil, nil, &i)
	return i.Attributes, err
}

type Resources struct {
	State     string `json:"current_state"`
	Suspended bool   `json:"is_suspended"`
	Usage     struct {
		Memory int64   `json:"memory_bytes"`
		Disk   int64   `json:"disk_bytes"`
		CPU    float64 `json:"cpu_absolute"`
		Uptime int64   `json:"uptime"`
		NetRx  int64   `json:"network_rx_bytes"`
		NetTx  int64   `json:"network_tx_bytes"`
	} `json:"resources"`
}

func (c *Client) Resources(ctx context.Context, id string) (Resources, error) {
	var i item[Resources]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/resources", id), nil, nil, &i)
	return i.Attributes, err
}

// Power sends a signal: start, stop, restart or kill.
func (c *Client) Power(ctx context.Context, id, signal string) error {
	switch signal {
	case "start", "stop", "restart", "kill":
	default:
		return fmt.Errorf("unsupported power signal %q", signal)
	}
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/power", id), nil,
		map[string]string{"signal": signal})
	return err
}

func (c *Client) Command(ctx context.Context, id, command string) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/command", id), nil,
		map[string]string{"command": command})
	return err
}

func (c *Client) Rename(ctx context.Context, id, name string) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/settings/rename", id), nil,
		map[string]string{"name": name})
	return err
}

func (c *Client) Reinstall(ctx context.Context, id string) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/settings/reinstall", id), nil, nil)
	return err
}
