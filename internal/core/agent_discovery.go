package core

import (
	"os"
	"path/filepath"
	"runtime"
)

type knownAgentSpec struct {
	ID          string
	Name        string
	RelPath     string   // default skills path relative to user home
	AltRelPaths []string // alternate skills paths if already present on disk
	CLIs        []string
	MacApps     []string
}

func extendedKnownAgentSpecs() []knownAgentSpec {
	return []knownAgentSpec{
		{
			ID:      "kiro",
			Name:    "Kiro",
			RelPath: filepath.Join(".kiro", "skills"),
			CLIs:    []string{"kiro-cli", "kiro"},
			MacApps: []string{"Kiro.app"},
		},
		{
			ID:      "cursor",
			Name:    "Cursor",
			RelPath: filepath.Join(".cursor", "skills"),
			CLIs:    []string{"cursor"},
			MacApps: []string{"Cursor.app"},
		},
		{
			ID:      "trae",
			Name:    "Trae",
			RelPath: filepath.Join(".trae", "skills"),
			CLIs:    []string{"trae"},
			MacApps: []string{"Trae.app"},
		},
		{
			ID:          "windsurf",
			Name:        "Windsurf",
			RelPath:     filepath.Join(".windsurf", "skills"),
			AltRelPaths: []string{filepath.Join(".codeium", "windsurf", "skills")},
			CLIs:        []string{"windsurf"},
			MacApps:     []string{"Windsurf.app"},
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
			ID:      "gemini-cli",
			Name:    "Gemini CLI",
			RelPath: filepath.Join(".gemini", "skills"),
			CLIs:    []string{"gemini"},
		},
		{
			ID:      "opencode",
			Name:    "OpenCode",
			RelPath: filepath.Join(".config", "opencode", "skills"),
			CLIs:    []string{"opencode"},
		},
		{
			ID:      "goose",
			Name:    "Goose",
			RelPath: filepath.Join(".config", "goose", "skills"),
			CLIs:    []string{"goose"},
			MacApps: []string{"Goose.app"},
		},
		{
			ID:      "amp",
			Name:    "Amp",
			RelPath: filepath.Join(".config", "agents", "skills"),
			CLIs:    []string{"amp"},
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

func hasMacApp(home, appName string, probeGlobal bool) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	if _, err := os.Stat(filepath.Join(home, "Applications", appName)); err == nil {
		return true
	}
	if probeGlobal {
		if _, err := os.Stat(filepath.Join("/Applications", appName)); err == nil {
			return true
		}
	}
	return false
}

// specDetectedOnHost strictly verifies that an Agent's real CLI executable or desktop
// application bundle is installed. Leftover ~/.cursor/skills or ~/.trae directories
// without the actual program installed will NOT trigger false positives.
func specDetectedOnHost(spec knownAgentSpec, home string, probeGlobal bool) (string, bool) {
	installed := false
	for _, bin := range spec.CLIs {
		if hasCLIInHome(home, bin, probeGlobal) {
			installed = true
			break
		}
	}
	if !installed {
		for _, appName := range spec.MacApps {
			if hasMacApp(home, appName, probeGlobal) {
				installed = true
				break
			}
		}
	}
	if !installed {
		return filepath.Join(home, spec.RelPath), false
	}

	// Pick an existing alternate skills dir if present, otherwise default RelPath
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
	return primary, true
}

// discoverDetectedAgents probes known Coding Agents for real installed binaries or desktop
// apps. Newly discovered agents default to AutoMount=false so users opt in explicitly.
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

	for _, spec := range extendedKnownAgentSpecs() {
		path, ok := specDetectedOnHost(spec, home, probeGlobal)
		if !ok {
			continue
		}
		canon, err := canonicalPath(path)
		if err != nil {
			canon = filepath.Clean(path)
		}
		if realStore != "" && (inside(canon, realStore) || inside(realStore, canon)) {
			continue
		}
		if seenPaths[canon] || seenIDs[spec.ID] {
			continue
		}
		seenPaths[canon] = true
		seenIDs[spec.ID] = true
		discovered = append(discovered, Agent{
			ID:        spec.ID,
			Name:      spec.Name,
			Path:      path,
			AutoMount: falseVal(),
		})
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
