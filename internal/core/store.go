package core

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Store struct{ Root, Home, File string }

// DefaultAgents returns the built-in Code Agent directories.
func DefaultAgents(home string) []Agent {
	return []Agent{
		{ID: "claude", Name: "Claude Code", Path: filepath.Join(home, ".claude/skills")},
		{ID: "codex", Name: "Codex (.agents)", Path: filepath.Join(home, ".agents/skills")},
		{ID: "antigravity", Name: "Antigravity 客户端", Path: filepath.Join(home, ".gemini/config/skills")},
		{ID: "antigravity-cli", Name: "Antigravity CLI (agy)", Path: filepath.Join(home, ".gemini/antigravity-cli/skills")},
		{ID: "qoder", Name: "Qoder", Path: filepath.Join(home, ".qoder/skills")},
		{ID: "codex-legacy", Name: "Codex 旧目录", Path: filepath.Join(home, ".codex/skills")},
		{ID: "codex-plus", Name: "Codex Plus", Path: filepath.Join(home, ".codex-plus/skills")},
	}
}

// builtInAddedAgents lists newly introduced built-in agents that should appear for
// existing installations unless the user explicitly removed them or already configured the path.
func builtInAddedAgents(home string) []Agent {
	return []Agent{
		{ID: "antigravity", Name: "Antigravity 客户端", Path: filepath.Join(home, ".gemini/config/skills")},
		{ID: "antigravity-cli", Name: "Antigravity CLI (agy)", Path: filepath.Join(home, ".gemini/antigravity-cli/skills")},
	}
}

func DefaultConfig(home string) Config {
	return Config{
		Version:  1,
		Agents:   DefaultAgents(home),
		Sources:  []Source{},
		Installs: []Install{},
		Backups:  []Backup{},
		Events:   []Event{},
		Settings: Settings{IntervalMinutes: 60, KeepRunning: true},
	}
}

func (s *Store) Read() (Config, error) {
	data, err := os.ReadFile(s.File)
	if os.IsNotExist(err) {
		cfg := DefaultConfig(s.Home)
		mergeBuiltInAgents(&cfg, s.Home, s.Root)
		return cfg, nil
	}
	config := Config{Settings: Settings{KeepRunning: true}}
	if err == nil {
		err = json.Unmarshal(data, &config)
	}
	if err != nil || config.Version != 1 || config.Agents == nil || config.Sources == nil || config.Installs == nil || config.Backups == nil || config.Events == nil || config.Settings.IntervalMinutes < 1 || config.Settings.IntervalMinutes > 10080 {
		return Config{}, problem("INVALID_CONFIG", "无法读取配置，原文件已保留。请检查："+s.File)
	}
	mergeBuiltInAgents(&config, s.Home, s.Root)
	return config, nil
}

func mergeBuiltInAgents(config *Config, home, storeRoot string) int {
	if home == "" {
		return 0
	}
	dismissed := map[string]bool{}
	for _, id := range config.DismissedAgents {
		dismissed[id] = true
	}
	existingID := map[string]bool{}
	existingPath := map[string]bool{}
	for _, ag := range config.Agents {
		existingID[ag.ID] = true
		if canon, err := canonicalPath(ag.Path); err == nil {
			existingPath[canon] = true
		} else {
			existingPath[filepath.Clean(ag.Path)] = true
		}
	}
	added := 0
	addCandidate := func(candidate Agent) {
		canon, err := canonicalPath(candidate.Path)
		if err != nil {
			canon = filepath.Clean(candidate.Path)
		}
		if dismissed[candidate.ID] || dismissed[canon] || existingID[candidate.ID] || existingPath[canon] {
			return
		}
		config.Agents = append(config.Agents, candidate)
		existingID[candidate.ID] = true
		existingPath[canon] = true
		added++
	}
	for _, candidate := range builtInAddedAgents(home) {
		addCandidate(candidate)
	}
	for _, candidate := range discoverDetectedAgents(home, storeRoot) {
		addCandidate(candidate)
	}
	return added
}

func (s *Store) lock() (func() error, error) {
	if err := os.MkdirAll(s.Root, 0o700); err != nil {
		return nil, err
	}
	file, release, err := openLock(filepath.Join(s.Root, ".lock"))
	if err != nil {
		return nil, err
	}
	fail := func(err error) (func() error, error) { return nil, errors.Join(err, release()) }
	// Refuse a live legacy Node writer. New processes use the OS lock;
	// its inode stays in place and the kernel releases it after a crash.
	data, err := io.ReadAll(io.LimitReader(file, 4096))
	if err != nil {
		return fail(err)
	}
	var owner struct {
		PID int `json:"pid"`
	}
	if json.Unmarshal(data, &owner) == nil && owner.PID > 0 && processAlive(owner.PID) {
		return fail(problem("BUSY", "旧版 Fast Skills 正在写入，请先停止旧版进程。"))
	}
	if err = file.Truncate(0); err != nil {
		return fail(err)
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	if _, err = file.WriteString("{\"protocol\":\"os-lock\"}\n"); err != nil {
		return fail(err)
	}
	return release, nil
}

type transaction struct{ undos []func() error }

func (t *transaction) undo(fn func() error) { t.undos = append(t.undos, fn) }

func (s *Store) update(operation func(*Config, *transaction) error) (err error) {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			err = errors.Join(err, unlockErr)
		}
	}()
	tx := &transaction{}
	config, err := s.Read()
	if err == nil {
		err = operation(&config, tx)
	}
	if err == nil {
		err = atomicJSON(s.File, config)
	}
	if err != nil {
		for i := len(tx.undos) - 1; i >= 0; i-- {
			if rollback := tx.undos[i](); rollback != nil {
				err = &Error{Code: "ROLLBACK_FAILED", Message: fmt.Sprintf("%v；部分回退未完成：%v", err, rollback)}
			}
		}
	}
	return err
}

func timestamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func record(config *Config, action, message string, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	event := Event{ID: rand.Text(), Action: action, Message: message, Details: details, Time: timestamp()}
	config.Events = append([]Event{event}, config.Events...)
	if len(config.Events) > 200 {
		config.Events = config.Events[:200]
	}
}
