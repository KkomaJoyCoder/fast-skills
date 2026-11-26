package core

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

var scanSkip = map[string]bool{
	".git": true, ".svn": true, "node_modules": true, "dist": true, "build": true,
	".venv": true, "venv": true, ".system": true, ".cache": true, ".fast-skills-backups": true,
}

func metadata(markdown, fallback string) (string, string, error) {
	name, description := fallback, ""
	text := strings.ReplaceAll(strings.TrimPrefix(markdown, "\ufeff"), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return name, description, safeName(name)
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return "", "", problem("INVALID_SKILL", "SKILL.md 的 YAML 元数据缺少结束标记。")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &doc); err != nil {
		return "", "", problem("INVALID_SKILL", "SKILL.md 的 YAML 元数据格式无效。")
	}
	var hasAlias func(*yaml.Node) bool
	hasAlias = func(n *yaml.Node) bool {
		if n.Kind == yaml.AliasNode {
			return true
		}
		for _, child := range n.Content {
			if hasAlias(child) {
				return true
			}
		}
		return false
	}
	if hasAlias(&doc) {
		return "", "", problem("INVALID_SKILL", "技能元数据不支持 YAML 别名。")
	}
	var fields map[string]any
	if err := doc.Decode(&fields); err != nil {
		return "", "", problem("INVALID_SKILL", "SKILL.md 的 YAML 元数据格式无效或含重复字段。")
	}
	if value, ok := fields["name"]; ok && value != nil {
		var valid bool
		name, valid = value.(string)
		if !valid {
			return "", "", problem("INVALID_SKILL", "技能名称必须为字符串。")
		}
	}
	if value, ok := fields["description"].(string); ok {
		description = strings.TrimSpace(value)
	}
	return name, description, safeName(name)
}

func ScanSkills(root string, followLinks bool, maxDepth int) (ScanResult, error) {
	result := ScanResult{Skills: []Skill{}, Warnings: []string{}}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return result, err
	}
	seen := map[string]bool{}
	count := 0
	var visit func(string, int) error
	visit = func(directory string, depth int) error {
		count++
		if count > 20000 {
			return problem("INVALID_INPUT", "来源目录过大，请选择更具体的 skills 目录。")
		}
		real, err := filepath.EvalSymlinks(directory)
		if err != nil {
			return err
		}
		if seen[real] {
			return nil
		}
		seen[real] = true
		marker := filepath.Join(directory, "SKILL.md")
		info, err := lstat(marker)
		if err != nil {
			return err
		}
		if info != nil && (info.Mode().IsRegular() || (followLinks && info.Mode()&os.ModeSymlink != 0)) {
			info, err = os.Stat(marker)
			if err != nil {
				return err
			}
			if info.Size() > 1<<20 {
				result.Warnings = append(result.Warnings, marker+" 超过 1 MB，已跳过。")
				return nil
			}
			file, err := os.Open(marker)
			if err != nil {
				return err
			}
			data, readErr := io.ReadAll(io.LimitReader(file, (1<<20)+1))
			closeErr := file.Close()
			if readErr != nil {
				return readErr
			}
			if closeErr != nil {
				return closeErr
			}
			if len(data) > 1<<20 {
				result.Warnings = append(result.Warnings, marker+" 超过 1 MB，已跳过。")
				return nil
			}
			name, description, err := metadata(string(data), filepath.Base(directory))
			if err != nil {
				result.Warnings = append(result.Warnings, marker+"："+err.Error())
				return nil
			}
			relative, err := filepath.Rel(root, directory)
			if err != nil {
				return err
			}
			if followLinks && inside(realRoot, real) {
				relative, err = filepath.Rel(realRoot, real)
				if err != nil {
					return err
				}
			}
			result.Skills = append(result.Skills, Skill{Name: name, Description: description, RelativePath: filepath.ToSlash(relative), Path: filepath.Join(root, relative)})
			return nil
		}
		if depth >= maxDepth {
			result.Warnings = append(result.Warnings, directory+" 超过扫描深度，已跳过。")
			return nil
		}
		entries, err := os.ReadDir(directory)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if scanSkip[entry.Name()] {
				continue
			}
			file := filepath.Join(directory, entry.Name())
			if entry.IsDir() {
				if err = visit(file, depth+1); err != nil {
					return err
				}
			} else if entry.Type()&os.ModeSymlink != 0 {
				if followLinks {
					info, statErr := os.Stat(file)
					if statErr != nil {
						result.Warnings = append(result.Warnings, "无法读取软链接："+file)
						continue
					}
					if info.IsDir() {
						if err = visit(file, depth+1); err != nil {
							return err
						}
					}
				} else if target, err := linkTarget(file); err != nil || !inside(realRoot, target) {
					result.Warnings = append(result.Warnings, "已跳过外部软链接："+file)
				}
			}
		}
		return nil
	}
	err = visit(root, 0)
	return result, err
}

func selectSkill(skills []Skill, requested *string) (Skill, error) {
	if len(skills) == 0 {
		return Skill{}, problem("NO_SKILLS", "目录中没有可用的 SKILL.md。")
	}
	if requested != nil {
		value := *requested
		if value == "" || strings.Contains(value, "\\") || filepath.IsAbs(value) || !inside(filepath.FromSlash("/skill-source"), filepath.Join(filepath.FromSlash("/skill-source"), filepath.FromSlash(value))) {
			return Skill{}, problem("UNSAFE_SKILL", "技能路径不能越出来源目录。")
		}
		normalized := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
		for _, skill := range skills {
			if skill.RelativePath == normalized {
				return skill, nil
			}
		}
		matches := []Skill{}
		for _, skill := range skills {
			if skill.Name == value {
				matches = append(matches, skill)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		return Skill{}, problem("SKILL_NOT_FOUND", "未找到指定技能，请使用查找结果中的相对路径。")
	}
	if len(skills) == 1 {
		return skills[0], nil
	}
	return Skill{}, &Error{Code: "SKILL_SELECTION_REQUIRED", Message: fmt.Sprintf("此来源包含 %d 个技能，请选择其中一个（CLI 使用 --skill 相对路径）。", len(skills)), Details: skills}
}
