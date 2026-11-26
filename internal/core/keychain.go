package core

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const keychainService = "dev.fastskills.vault"

func (m *Manager) useMacKeychain() bool {
	return runtime.GOOS == "darwin" && os.Getenv("FAST_SKILLS_HOME") == ""
}

func (m *Manager) tokenFilePath(host string) string {
	safe := strings.NewReplacer("/", "_", ":", "_", "\\", "_", " ", "_").Replace(strings.ToLower(strings.TrimSpace(host)))
	if safe == "" {
		safe = "default"
	}
	return filepath.Join(m.store.Root, "credentials", safe+".tok")
}

// SaveVaultToken stores the platform API/Git access token in macOS Keychain
// (or a 0600 file inside the private state directory on other platforms/tests).
// Tokens are never persisted in config.json.
func (m *Manager) SaveVaultToken(host, token string) error {
	host = cleanHost(host)
	token = strings.TrimSpace(token)
	if host == "" || token == "" {
		return problem("INVALID_INPUT", "主机地址和凭据 Token 不能为空。")
	}
	if m.useMacKeychain() {
		cmd := exec.Command("security", "add-generic-password", "-U", "-s", keychainService, "-a", host, "-w", token)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	path := m.tokenFilePath(host)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(token), 0o600)
}

// LoadVaultToken retrieves the saved token for host, returning "" if absent.
func (m *Manager) LoadVaultToken(host string) string {
	host = cleanHost(host)
	if host == "" {
		return ""
	}
	if m.useMacKeychain() {
		var out bytes.Buffer
		cmd := exec.Command("security", "find-generic-password", "-s", keychainService, "-a", host, "-w")
		cmd.Stdout = &out
		if err := cmd.Run(); err == nil {
			return strings.TrimSpace(out.String())
		}
	}
	data, err := os.ReadFile(m.tokenFilePath(host))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func cleanHost(raw string) string {
	h := strings.TrimSpace(raw)
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimPrefix(h, "http://")
	h = strings.TrimPrefix(h, "ssh://")
	if idx := strings.IndexByte(h, '/'); idx >= 0 {
		h = h[:idx]
	}
	return strings.TrimSpace(h)
}
