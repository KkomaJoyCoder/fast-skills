package core

import (
	"crypto/rand"
	"os"
	"slices"
	"strings"
)

func (m *Manager) SaveAgent(input Agent) (Agent, error) {
	input = Agent{ID: input.ID, Name: strings.TrimSpace(input.Name), Path: input.Path}
	if len([]rune(input.Name)) == 0 || len([]rune(input.Name)) > 100 {
		return Agent{}, problem("INVALID_INPUT", "请输入 Agent 名称（最多 100 字符）。")
	}
	path, err := expandPath(input.Path, m.store.Home)
	if err != nil {
		return Agent{}, err
	}
	input.Path, err = canonicalPath(path)
	if err != nil {
		return Agent{}, err
	}
	realStore, err := canonicalPath(m.store.Root)
	if err != nil {
		return Agent{}, err
	}
	if inside(input.Path, realStore) || inside(realStore, input.Path) {
		return Agent{}, problem("PATH_OVERLAP", "Agent 目录不能与 Fast Skills 数据目录重叠。")
	}
	err = m.store.update(func(config *Config, _ *transaction) error {
		for _, agent := range config.Agents {
			other, err := canonicalPath(agent.Path)
			if err != nil {
				return err
			}
			if agent.ID != input.ID && other == input.Path {
				return problem("AGENT_EXISTS", "该安装目录已用于另一个 Agent。")
			}
		}
		if input.ID != "" {
			existing, err := findByID(config.Agents, input.ID, func(a Agent) string { return a.ID }, "Agent")
			if err != nil {
				return err
			}
			if existing.Path != input.Path && slices.ContainsFunc(config.Installs, func(i Install) bool { return i.AgentID == input.ID }) {
				return problem("AGENT_IN_USE", "修改安装路径前，请先卸载此 Agent 的受管技能。")
			}
		} else {
			input.ID = rand.Text()
		}
		config.Agents = slices.DeleteFunc(config.Agents, func(a Agent) bool { return a.ID == input.ID })
		config.Agents = append(config.Agents, input)
		record(config, "agent.save", "保存 Agent「"+input.Name+"」的安装目录。", map[string]any{"agentId": input.ID})
		return nil
	})
	return input, err
}

func (m *Manager) RemoveAgent(id string) error {
	return m.store.update(func(config *Config, _ *transaction) error {
		agent, err := findByID(config.Agents, id, func(a Agent) string { return a.ID }, "Agent")
		if err != nil {
			return err
		}
		if slices.ContainsFunc(config.Installs, func(i Install) bool { return i.AgentID == id }) {
			return problem("AGENT_IN_USE", "请先卸载此 Agent 的受管技能。")
		}
		config.Agents = slices.DeleteFunc(config.Agents, func(a Agent) bool { return a.ID == id })
		if !slices.Contains(config.DismissedAgents, id) {
			for _, b := range builtInAddedAgents(m.store.Home) {
				if b.ID == id {
					config.DismissedAgents = append(config.DismissedAgents, id)
					break
				}
			}
		}
		record(config, "agent.remove", "移除 Agent「"+agent.Name+"」的配置，保留文件。", nil)
		return nil
	})
}

func (m *Manager) Discover() ([]Discovery, error) {
	config, err := m.store.Read()
	if err != nil {
		return nil, err
	}
	results := []Discovery{}
	for _, agent := range config.Agents {
		catalog, err := ScanSkills(agent.Path, true, 12)
		result := Discovery{AgentID: agent.ID, AgentName: agent.Name, Path: agent.Path, Skills: []Skill{}, Warnings: []string{}, Exists: err == nil}
		if err == nil {
			result.Skills, result.Warnings, result.Count = catalog.Skills, catalog.Warnings, len(catalog.Skills)
		} else if !os.IsNotExist(err) {
			result.Warnings = append(result.Warnings, err.Error())
		}
		results = append(results, result)
	}
	return results, nil
}

func (m *Manager) SetSettings(settings Settings) (Settings, error) {
	if settings.IntervalMinutes < 1 || settings.IntervalMinutes > 10080 {
		return Settings{}, problem("INVALID_INPUT", "检查间隔必须为 1 至 10080 分钟的整数。")
	}
	err := m.store.update(func(config *Config, _ *transaction) error {
		config.Settings = settings
		record(config, "settings.save", "已保存后台运行和自动检查设置。", map[string]any{"intervalMinutes": settings.IntervalMinutes, "keepRunning": settings.KeepRunning})
		return nil
	})
	return settings, err
}
