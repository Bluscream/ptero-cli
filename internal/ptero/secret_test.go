package ptero

import "testing"

func TestIsSecret(t *testing.T) {
	secret := []string{
		"ADMIN_PASSWORD", "SERVER_PASSWORD", "RCON_PASSWORD", "API_TOKEN",
		"STEAM_AUTH", "CLIENT_SECRET", "LICENSE_KEY", "DB_PASSWD", "APIKEY",
	}
	for _, n := range secret {
		if !IsSecret(n) {
			t.Errorf("%s should be treated as a secret", n)
		}
	}
	// Names that merely mention a credential without holding one.
	notSecret := []string{
		"RCON_PORT", "AUTH_HOST", "PASSWORD_REQUIRED", "TOKEN_FILE",
		"SECRET_PATH", "RCON_USER", "MAX_PLAYERS", "MODIFICATIONS", "SERVER_NAME",
	}
	for _, n := range notSecret {
		if IsSecret(n) {
			t.Errorf("%s should not be redacted", n)
		}
	}
}

func TestRedactHidesValueButKeepsLength(t *testing.T) {
	got := Redact("hunter2000")
	if got == "hunter2000" {
		t.Fatal("value was not redacted")
	}
	if got != "<redacted, 10 chars>" {
		t.Errorf("Redact = %q", got)
	}
	if Redact("") != "" {
		t.Error("an empty value needs no placeholder")
	}
}

func TestPathEscapesSegments(t *testing.T) {
	// A crafted identifier must not climb out of its position in the path.
	got := Path(ClientAPI, "/servers/%s/files/list", "../../application/users")
	if got != "api/client/servers/....applicationusers/files/list" {
		t.Errorf("Path = %q; traversal was not neutralised", got)
	}
	if p := Path(ClientAPI, "/servers/%s", "abc123"); p != "api/client/servers/abc123" {
		t.Errorf("Path = %q", p)
	}
}
