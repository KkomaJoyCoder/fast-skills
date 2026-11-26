package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const maxLogFileSize = 5 * 1024 * 1024 // 5 MB before rotating to app.log.1

var (
	logWriteMu       sync.Mutex
	reAuthHeader     = regexp.MustCompile(`(?i)(Authorization:\s*(?:Basic|Bearer|token)\s+)[^\s"']+`)
	rePrivateToken   = regexp.MustCompile(`(?i)(PRIVATE-TOKEN:\s*)[^\s"']+`)
	reURLCredentials = regexp.MustCompile(`(https?://)[^/\s:@]+:[^/\s@]+@`)
)

// LogPath returns the absolute path of the persistent runtime & operation log file.
func (m *Manager) LogPath() string {
	return filepath.Join(m.store.Root, "logs", "app.log")
}

func redactLogText(s string) string {
	s = reAuthHeader.ReplaceAllString(s, "${1}[REDACTED]")
	s = rePrivateToken.ReplaceAllString(s, "${1}[REDACTED]")
	s = reURLCredentials.ReplaceAllString(s, "${1}[REDACTED]@")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", " | ")
	return strings.TrimSpace(s)
}

func (m *Manager) writeLog(level, module, msg string) {
	if m == nil || m.store.Root == "" {
		return
	}
	path := m.LogPath()
	line := fmt.Sprintf("%s [%-5s] [%s] %s\n",
		time.Now().Local().Format("2006-01-02 15:04:05.000"),
		level,
		module,
		redactLogText(msg),
	)

	logWriteMu.Lock()
	defer logWriteMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	if info, err := os.Stat(path); err == nil && info.Size() >= maxLogFileSize {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

func (m *Manager) LogInfo(module, msg string)  { m.writeLog("INFO", module, msg) }
func (m *Manager) LogWarn(module, msg string)  { m.writeLog("WARN", module, msg) }
func (m *Manager) LogError(module, msg string) { m.writeLog("ERROR", module, msg) }

// ReadLogs returns up to maxLines most recent lines from ~/.fast-skills/logs/app.log
// along with the log file path.
func (m *Manager) ReadLogs(maxLines int) (string, string, error) {
	path := m.LogPath()
	if maxLines <= 0 {
		maxLines = 300
	}
	logWriteMu.Lock()
	data, err := os.ReadFile(path)
	logWriteMu.Unlock()
	if os.IsNotExist(err) {
		return "", path, nil
	}
	if err != nil {
		return "", path, err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n"), path, nil
}

// ClearLogs truncates the runtime log file cleanly.
func (m *Manager) ClearLogs() error {
	path := m.LogPath()
	logWriteMu.Lock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		logWriteMu.Unlock()
		return err
	}
	err := os.WriteFile(path, nil, 0o600)
	logWriteMu.Unlock()
	if err != nil {
		return err
	}
	m.LogInfo("logger", "运行与操作日志已清空")
	return nil
}
