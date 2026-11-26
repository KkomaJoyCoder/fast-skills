package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$`)

func safeName(value string) error {
	if !validName.MatchString(value) {
		return problem("INVALID_INPUT", "技能名称只能包含字母、数字、点、下划线和短横线，且以字母或数字开头（最多 100 字符）。")
	}
	return nil
}

func expandPath(value, home string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsRune(value, 0) {
		return "", problem("INVALID_INPUT", "请输入有效的目录路径。")
	}
	if value == "~" {
		value = home
	} else if strings.HasPrefix(value, "~/") {
		value = filepath.Join(home, value[2:])
	}
	return filepath.Abs(value)
}

func inside(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func canonicalPath(file string) (string, error) {
	file, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	suffix := []string{}
	for {
		real, err := filepath.EvalSymlinks(file)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				real = filepath.Join(real, suffix[i])
			}
			return real, nil
		}
		if !os.IsNotExist(err) || filepath.Dir(file) == file {
			return "", err
		}
		suffix = append(suffix, filepath.Base(file))
		file = filepath.Dir(file)
	}
}

func lstat(file string) (os.FileInfo, error) {
	info, err := os.Lstat(file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return info, err
}

func linkTarget(file string) (string, error) {
	value, err := os.Readlink(file)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(filepath.Dir(file), value)
	}
	return filepath.Clean(value), nil
}

func atomicJSON(file string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return replaceFile(tmp.Name(), file)
}

func atomicLink(target, destination string) error {
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".link-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Remove(name); err != nil {
		return err
	}
	defer os.Remove(name)
	if err = dirLink(target, name); err != nil {
		return err
	}
	return replaceFile(name, destination)
}

func validateTree(root, boundary string) error {
	seen := map[string]bool{}
	var visit func(string) error
	visit = func(directory string) error {
		real, err := filepath.EvalSymlinks(directory)
		if err != nil {
			return problem("UNSAFE_SKILL", "技能包含失效的软链接："+directory)
		}
		if !inside(boundary, real) {
			return problem("UNSAFE_SKILL", "技能资源指向来源目录之外："+directory)
		}
		if seen[real] {
			return nil
		}
		seen[real] = true
		if len(seen) > 20000 {
			return problem("UNSAFE_SKILL", "技能资源目录过大。")
		}
		entries, err := os.ReadDir(real)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() == ".git" {
				continue
			}
			file := filepath.Join(real, entry.Name())
			if entry.Type()&os.ModeSymlink != 0 {
				resolved, err := filepath.EvalSymlinks(file)
				if err != nil || !inside(boundary, resolved) {
					return problem("UNSAFE_SKILL", "技能中的软链接失效或指向来源目录之外："+file)
				}
				info, err := os.Stat(resolved)
				if err != nil {
					return err
				}
				if info.IsDir() {
					if err = visit(resolved); err != nil {
						return err
					}
				}
			} else if entry.IsDir() {
				if err = visit(file); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(root)
}

// copySkill dereferences validated internal links and publishes SKILL.md last.
func copySkill(ctx context.Context, source, destination string) error {
	active := map[string]bool{}
	var copyDir func(string, string, bool) error
	copyFile := func(from, to string, mode os.FileMode) error {
		in, err := os.Open(from)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		if copyErr == nil {
			copyErr = out.Chmod(mode.Perm())
		}
		closeErr := out.Close()
		return errors.Join(copyErr, closeErr)
	}
	copyDir = func(from, to string, top bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		real, err := filepath.EvalSymlinks(from)
		if err != nil {
			return err
		}
		if active[real] {
			return problem("UNSAFE_SKILL", "技能资源包含循环软链接。")
		}
		active[real] = true
		defer delete(active, real)
		info, err := os.Stat(real)
		if err != nil {
			return err
		}
		if !top {
			if err = os.Mkdir(to, info.Mode().Perm()|0o700); err != nil {
				return err
			}
		}
		entries, err := os.ReadDir(real)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() == ".git" || (top && entry.Name() == "SKILL.md") {
				continue
			}
			file, target := filepath.Join(real, entry.Name()), filepath.Join(to, entry.Name())
			child, err := os.Stat(file)
			if err != nil {
				return err
			}
			if child.IsDir() {
				err = copyDir(file, target, false)
			} else if child.Mode().IsRegular() {
				err = copyFile(file, target, child.Mode())
			} else {
				err = fmt.Errorf("不支持的技能资源类型：%s", file)
			}
			if err != nil {
				return err
			}
		}
		if top {
			marker := filepath.Join(real, "SKILL.md")
			metadata, err := os.Stat(marker)
			if err != nil {
				return err
			}
			if err = copyFile(marker, filepath.Join(to, "SKILL.md"), metadata.Mode()); err != nil {
				return err
			}
		}
		return os.Chmod(to, info.Mode().Perm())
	}
	return copyDir(source, destination, true)
}
