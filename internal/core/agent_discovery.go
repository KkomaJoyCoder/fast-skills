package core

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type knownAgentSpec struct {
	ID                 string
	Name               string
	RelPath            string   // path relative to user home
	AltRelPaths        []string // alternate relative paths if present on disk
	CLIs               []string
	MacApps            []string
	RequireSkillsOrCLI bool // do not infer from parent dir alone (e.g. ~/.gemini shared with Antigravity)
}

func extendedKnownAgentSpecs() []knownAgentSpec {
	return []knownAgentSpec{
		{
			ID:      "kiro",
			Name:    "Kiro",
			RelPath: filepath.Join(".kiro", "skills"),
			CLIs:    []string{"kiro-cli", "kiro"},
			MacApps: []string{"/Applications/Kiro.app"},
		},
		{
			ID:      "cursor",
			Name:    "Cursor",
			RelPath: filepath.Join(".cursor", "skills"),
			CLIs:    []string{"cursor"},
			MacApps: []string{"/Applications/Cursor.app"},
		},
		{
			ID:      "trae",
			Name:    "Trae",
			RelPath: filepath.Join(".trae", "skills"),
			CLIs:    []string{"trae"},
			MacApps: []string{"/Applications/Trae.app"},
		},
		{
			ID:          "windsurf",
			Name:        "Windsurf",
			RelPath:     filepath.Join(".windsurf", "skills"),
			AltRelPaths: []string{filepath.Join(".codeium", "windsurf", "skills")},
			CLIs:        []string{"windsurf"},
			MacApps:     []string{"/Applications/Windsurf.app"},
		},
		{
			ID:      "copilot",
			Name:    "GitHub Copilot",
			RelPath: filepath.Join(".copilot", "skills"),
			CLIs:    []string{"copilot"},
		},
		{
			ID:      "factory",
			Name:    "Factory Droid",
			RelPath: filepath.Join(".factory", "skills"),
			CLIs:    []string{"droid"},
		},
		{
			ID:                 "gemini-cli",
			Name:               "Gemini CLI",
			RelPath:            filepath.Join(".gemini", "skills"),
			CLIs:               []string{"gemini"},
			RequireSkillsOrCLI: true,
		},
		{
			ID:      "opencode",
			Name:    "OpenCode",
			RelPath: filepath.Join(".config", "opencode", "skills"),
			CLIs:    []string{"opencode"},
		},
		{
			ID:      "cline",
			Name:    "Cline",
			RelPath: filepath.Join(".cline", "skills"),
		},
		{
			ID:      "roo",
			Name:    "Roo Code",
			RelPath: filepath.Join(".roo", "skills"),
		},
		{
			ID:      "goose",
			Name:    "Goose",
			RelPath: filepath.Join(".config", "goose", "skills"),
			CLIs:    []string{"goose"},
		},
		{
			ID:                 "amp",
			Name:               "Amp",
			RelPath:            filepath.Join(".config", "agents", "skills"),
			CLIs:               []string{"amp"},
			RequireSkillsOrCLI: true,
		},
		{
			ID:                 "zed",
			Name:               "Zed",
			RelPath:            filepath.Join(".config", "zed", "skills"),
			RequireSkillsOrCLI: true,
		},
	}
}

func isRealUserHome(home string) bool {
	if home == "" {
		return false
	}
	userHome, err := os.UserHomeDir()
	if err != nil || userHome == "" {
		return false
	}
	a, errA := canonicalPath(home)
	b, errB := canonicalPath(userHome)
	if errA == nil && errB == nil {
		return a == b
	}
	return filepath.Clean(home) == filepath.Clean(userHome)
}

func specDetectedOnHost(spec knownAgentSpec, home string, probeGlobal bool) (string, bool) {
	primary := filepath.Join(home, spec.RelPath)
	if info, err := os.Stat(primary); err == nil && info.IsDir() {
		return primary, true
	}
	for _, alt := range spec.AltRelPaths {
		altPath := filepath.Join(home, alt)
		if info, err := os.Stat(altPath); err == nil && info.IsDir() {
			return altPath, true
		}
	}
	if !spec.RequireSkillsOrCLI {
		parent := filepath.Dir(primary)
		homeClean := filepath.Clean(home)
		if parent != "" && parent != homeClean && parent != filepath.Join(homeClean, ".config") {
			if info, err := os.Stat(parent); err == nil && info.IsDir() {
				return primary, true
			}
		}
	}
	if probeGlobal {
		for _, bin := range spec.CLIs {
			if hasCLI(home, bin) {
				return primary, true
			}
		}
		if runtime.GOOS == "darwin" {
			for _, appPath := range spec.MacApps {
				if _, err := os.Stat(appPath); err == nil {
					return primary, true
				}
			}
		}
	}
	return primary, false
}

var nonAgentDotDirs = map[string]bool{
	".fast-skills":     true,
	".git":             true,
	".cache":           true,
	".local":           true,
	".npm":             true,
	".nvm":             true,
	".cargo":           true,
	".rustup":          true,
	".pyenv":           true,
	".rbenv":           true,
	".Trash":           true,
	".ssh":             true,
	".gnupg":           true,
	".kube":            true,
	".docker":          true,
	".aws":             true,
	".gradle":          true,
	".m2":              true,
	".android":         true,
	".vscode":          true,
	".vscode-insiders": true,
	".config":          true,
}

func formatDiscoveredAgentName(slug string) string {
	slug = strings.TrimPrefix(slug, ".")
	parts := strings.FieldsFunc(slug, func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	})
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	if len(parts) == 0 {
		return slug
	}
	return strings.Join(parts, " ")
}

func sanitizeDiscoveredAgentID(slug string) string {
	slug = strings.ToLower(strings.TrimPrefix(slug, "."))
	var b strings.Builder
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "custom-agent"
	}
	return out
}

// discoverDetectedAgents scans the user's home directory (and global CLI/App locations
// when home is the real OS home) for known Coding Agents and any ~/.<tool>/skills or
// ~/.config/<tool>/skills directories. Newly discovered agents default to AutoMount=false
// so users explicitly opt in before symlinking skills into newly detected tools.
func discoverDetectedAgents(home, storeRoot string) []Agent {
	if home == "" {
		return nil
	}
	probeGlobal := isRealUserHome(home)
	realStore, _ := canonicalPath(storeRoot)
	falseVal := func() *bool { v := false; return &v }

	discovered := []Agent{}
	seenPaths := map[string]bool{}
	seenIDs := map[string]bool{}

	add := func(id, name, path string) {
		canon, err := canonicalPath(path)
		if err != nil {
			canon = filepath.Clean(path)
		}
		if realStore != "" && (inside(canon, realStore) || inside(realStore, canon)) {
			return
		}
		if seenPaths[canon] || seenIDs[id] {
			return
		}
		seenPaths[canon] = true
		seenIDs[id] = true
		discovered = append(discovered, Agent{
			ID:        id,
			Name:      name,
			Path:      path,
			AutoMount: falseVal(),
		})
	}

	// 1. Check extended known Coding Agent registry
	for _, spec := range extendedKnownAgentSpecs() {
		if path, ok := specDetectedOnHost(spec, home, probeGlobal); ok {
			add(spec.ID, spec.Name, path)
		}
	}

	// 2. Generic dynamic scan: ~/.* / skills
	if entries, err := os.ReadDir(home); err == nil {
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			name := e.Name()
			if !strings.HasPrefix(name, ".") || name == "." || name == ".." || nonAgentDotDirs[name] || !e.IsDir() {
				continue
			}
			skillsDir := filepath.Join(home, name, "skills")
			if info, err := os.Stat(skillsDir); err == nil && info.IsDir() {
				add("auto-"+sanitizeDiscoveredAgentID(name), formatDiscoveredAgentName(name), skillsDir)
			}
		}
	}

	// 3. Generic dynamic scan: ~/.config/*/skills
	configDir := filepath.Join(home, ".config")
	if entries, err := os.ReadDir(configDir); err == nil {
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || !e.IsDir() {
				continue
			}
			skillsDir := filepath.Join(configDir, name, "skills")
			if info, err := os.Stat(skillsDir); err == nil && info.IsDir() {
				add("auto-cfg-"+sanitizeDiscoveredAgentID(name), formatDiscoveredAgentName(name), skillsDir)
			}
		}
	}

	return discovered
}

func knownSpecByID(id string) (knownAgentSpec, bool) {
	for _, spec := range extendedKnownAgentSpecs() {
		if spec.ID == id {
			return spec, true
		}
	}
	return knownAgentSpec{}, false
}
