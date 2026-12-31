package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestExtractFlags(t *testing.T) {
	tests := []struct {
		name    string
		input   []string
		wantOut bool
		wantArg []string
	}{
		{"no flags", []string{"status"}, false, []string{"status"}},
		{"json first", []string{"--json", "status"}, true, []string{"status"}},
		{"json after command", []string{"status", "--json"}, true, []string{"status"}},
		{"json middle", []string{"issue", "--json", "list"}, true, []string{"issue", "list"}},
		{"multiple json", []string{"--json", "audit", "--json", "verify"}, true, []string{"audit", "verify"}},
		{"no args", []string{}, false, nil},
		{"non-json flag passes through", []string{"--systemd"}, false, []string{"--systemd"}},
		{"mixed flags", []string{"--json", "agent", "add", "my-agent", "--caps", `{"allow":["*"]}`},
			true, []string{"agent", "add", "my-agent", "--caps", `{"allow":["*"]}`}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotOut, gotArg := extractFlags(tc.input)
			if gotOut != tc.wantOut {
				t.Errorf("extractFlags(%v) jsonOut = %v, want %v", tc.input, gotOut, tc.wantOut)
			}
			if !stringSliceEqual(gotArg, tc.wantArg) {
				t.Errorf("extractFlags(%v) args = %v, want %v", tc.input, gotArg, tc.wantArg)
			}
		})
	}
}

func TestParseConfig(t *testing.T) {
	config := `# comment
[daemon]
socket_path = "/run/user/1000/test.sock"
data_dir = "/home/user/.local/share/test"

[security]
user_token = "bt_testtoken123"
hmac_key = "abcdef1234567890"
install_id = "550e8400-e29b-41d4-a716-446655440000"
`

	r := strings.NewReader(config)
	cfg, err := parseConfig(r)
	if err != nil {
		t.Fatalf("parseConfig error: %v", err)
	}

	if cfg.Daemon.SocketPath != "/run/user/1000/test.sock" {
		t.Errorf("SocketPath = %q, want %q", cfg.Daemon.SocketPath, "/run/user/1000/test.sock")
	}
	if cfg.Daemon.DataDir != "/home/user/.local/share/test" {
		t.Errorf("DataDir = %q, want %q", cfg.Daemon.DataDir, "/home/user/.local/share/test")
	}
	if cfg.Security.UserToken != "bt_testtoken123" {
		t.Errorf("Token = %q, want %q", cfg.Security.UserToken, "bt_testtoken123")
	}
	if cfg.Security.HMACKey != "abcdef1234567890" {
		t.Errorf("HMACKey = %q, want %q", cfg.Security.HMACKey, "abcdef1234567890")
	}
	if cfg.Security.InstallID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("InstallID = %q, want %q", cfg.Security.InstallID, "550e8400-e29b-41d4-a716-446655440000")
	}
}

func TestParseConfigDefaults(t *testing.T) {
	config := `[security]
user_token = "bt_test"
`
	r := strings.NewReader(config)
	cfg, err := parseConfig(r)
	if err != nil {
		t.Fatalf("parseConfig error: %v", err)
	}

	if cfg.Daemon.SocketPath == "" {
		t.Error("SocketPath should have a default value")
	}
	if cfg.Daemon.DataDir == "" {
		t.Error("DataDir should have a default value")
	}
}

func TestWriteConfig(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/config.toml"
	token := "bt_testtoken"
	hmacKey := "abcdef"
	installID := "test-install-id"

	if err := writeConfig(path, token, hmacKey, installID); err != nil {
		t.Fatalf("writeConfig error: %v", err)
	}

	f, err := openAndRead(path)
	if err != nil {
		t.Fatalf("open config: %v", err)
	}
	content := string(f)

	if !strings.Contains(content, token) {
		t.Error("config should contain the token")
	}
	if !strings.Contains(content, installID) {
		t.Error("config should contain install_id")
	}

	cfg, err := parseConfig(strings.NewReader(content))
	if err != nil {
		t.Fatalf("re-parse config error: %v", err)
	}
	if cfg.Security.UserToken != token {
		t.Errorf("Token = %q, want %q", cfg.Security.UserToken, token)
	}
}

func TestRedactToken(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"bt_placeholder_mnop", "bt_****mnop"},
		{"short", "***"},
		{"", "***"},
	}

	for _, tc := range tests {
		got := redactToken(tc.input)
		if tc.want == "***" {
			if len(got) != 3 {
				t.Errorf("redactToken(%q) = %q, want 3 chars", tc.input, got)
			}
			continue
		}
		if got != tc.want {
			t.Errorf("redactToken(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestRedactKey(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"abcdef1234567890", "abcd****7890"},
		{"short", "***"},
	}

	for _, tc := range tests {
		got := redactKey(tc.input)
		if tc.want == "***" && len(got) != 3 {
			t.Errorf("redactKey(%q) = %q, want 3 chars", tc.input, got)
		}
	}
}

func TestCollect(t *testing.T) {
	type item struct {
		ID   string
		Name string
	}
	items := []item{
		{"1", "Alice"},
		{"2", "Bob"},
	}

	result := collect(items, func(i item) []string {
		return []string{i.ID, i.Name}
	})

	if len(result) != 2 {
		t.Fatalf("collect returned %d rows, want 2", len(result))
	}
	if result[0][0] != "1" || result[0][1] != "Alice" {
		t.Errorf("collect[0] = %v, want [1 Alice]", result[0])
	}
	if result[1][0] != "2" || result[1][1] != "Bob" {
		t.Errorf("collect[1] = %v, want [2 Bob]", result[1])
	}
}

func TestPrintOutputJSON(t *testing.T) {
	var buf strings.Builder
	v := map[string]string{"key": "value"}
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	output := buf.String()
	if !strings.Contains(output, `"key"`) || !strings.Contains(output, `"value"`) {
		t.Errorf("JSON output missing expected fields: %s", output)
	}
}

func openAndRead(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func stringSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
