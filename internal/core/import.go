package core

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	reNpxSkills  = regexp.MustCompile(`(?i)^(?:npx|pnpm\s+dlx|bunx)\s+(?:skills|fast-skills)\s+add\s+([^\s]+)(.*)$`)
	reFlagSkill  = regexp.MustCompile(`(?:--skill|-s)(?:\s+|=)([^\s"']+)`)
	reFlagBranch = regexp.MustCompile(`(?:--branch|-b)(?:\s+|=)([^\s"']+)`)
	reNpmInstall = regexp.MustCompile(`(?i)^(?:npm\s+(?:i|install)(?:\s+(?:-g|--global|-D|--save-dev|-S|--save))*|pnpm\s+(?:add|i)(?:\s+-g)?|yarn\s+add|bun\s+add|npx(?:\s+-y)?)\s+(@?[a-zA-Z0-9._-]+(?:/[a-zA-Z0-9._-]+)?(?:@[^\s]+)?)`)
	reGitHubTree = regexp.MustCompile(`^https?://github\.com/([^/]+/[^/]+)/(?:tree|blob)/([^/]+)/(.+)$`)
	reGitLabTree = regexp.MustCompile(`^(https?://[^/]+)/(.+?)/-/(?:tree|blob)/([^/]+)/(.+)$`)
	reGiteaTree  = regexp.MustCompile(`^(https?://[^/]+/[^/]+/[^/]+)/src/branch/([^/]+)/(.+)$`)
)

// ParseSmartInput inspects a pasted command, URL, repo shorthand, or local path
// and normalizes it into a structured import plan without touching disk or network.
func ParseSmartInput(raw string) (ParsedInput, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, "\r\n\x00") {
		return ParsedInput{}, problem("INVALID_INPUT", "请输入本地目录、Git 地址、GitHub 链接或 npm/npx 命令。")
	}

	// 1. npx skills add <owner/repo> [--skill <name>] [--branch <branch>]
	if m := reNpxSkills.FindStringSubmatch(s); m != nil {
		target := strings.Trim(m[1], `"'`)
		rest := m[2]
		repoURL := target
		if shorthandRemote.MatchString(target) {
			repoURL = "https://github.com/" + target + ".git"
		}
		var skillHint, branch string
		if sm := reFlagSkill.FindStringSubmatch(rest); sm != nil {
			skillHint = strings.Trim(sm[1], `"'`)
		}
		if bm := reFlagBranch.FindStringSubmatch(rest); bm != nil {
			branch = strings.Trim(bm[1], `"'`)
		}
		return ParsedInput{
			Kind:      "npx-skills",
			Label:     "npx skills 命令",
			Raw:       s,
			RepoURL:   repoURL,
			Branch:    branch,
			SkillPath: skillHint,
			Hint:      "自动解析命令参数并从对应 Git 仓库拉取技能",
		}, nil
	}

	// 2. npm install / npx <package>
	if m := reNpmInstall.FindStringSubmatch(s); m != nil {
		pkg := strings.Trim(m[1], `"'`)
		// Avoid misclassifying "npx skills" without add
		if strings.ToLower(pkg) != "skills" && !strings.HasPrefix(pkg, "-") {
			return ParsedInput{
				Kind:        "npm",
				Label:       "npm 技能包",
				Raw:         s,
				PackageName: pkg,
				Hint:        "直接从 npm Registry 下载压缩包并提取 SKILL.md（不依赖本机 Node 环境）",
			}, nil
		}
	}

	// 3. GitHub /tree/<branch>/<subpath> or /blob/<branch>/<subpath>/SKILL.md
	if m := reGitHubTree.FindStringSubmatch(s); m != nil {
		sub := strings.TrimSuffix(strings.TrimSuffix(m[3], "/"), "/SKILL.md")
		if sub == "SKILL.md" {
			sub = "."
		}
		return ParsedInput{
			Kind:      "github-tree",
			Label:     "GitHub 子目录链接",
			Raw:       s,
			RepoURL:   "https://github.com/" + m[1] + ".git",
			Branch:    m[2],
			SkillPath: sub,
			Hint:      fmt.Sprintf("已拆分仓库 %s · 分支 %s · 路径 %s", m[1], m[2], sub),
		}, nil
	}

	// 4. GitLab /-/tree/<branch>/<subpath>
	if m := reGitLabTree.FindStringSubmatch(s); m != nil {
		sub := strings.TrimSuffix(strings.TrimSuffix(m[4], "/"), "/SKILL.md")
		if sub == "SKILL.md" {
			sub = "."
		}
		return ParsedInput{
			Kind:      "github-tree",
			Label:     "GitLab 子目录链接",
			Raw:       s,
			RepoURL:   m[1] + "/" + m[2] + ".git",
			Branch:    m[3],
			SkillPath: sub,
			Hint:      fmt.Sprintf("已拆分 GitLab 仓库 · 分支 %s · 路径 %s", m[3], sub),
		}, nil
	}

	// 5. Gitea / Forgejo /src/branch/<branch>/<subpath>
	if m := reGiteaTree.FindStringSubmatch(s); m != nil {
		sub := strings.TrimSuffix(strings.TrimSuffix(m[3], "/"), "/SKILL.md")
		if sub == "SKILL.md" {
			sub = "."
		}
		return ParsedInput{
			Kind:      "github-tree",
			Label:     "Gitea 子目录链接",
			Raw:       s,
			RepoURL:   m[1] + ".git",
			Branch:    m[2],
			SkillPath: sub,
			Hint:      fmt.Sprintf("已拆分 Gitea 仓库 · 分支 %s · 路径 %s", m[2], sub),
		}, nil
	}

	// 6. Raw SKILL.md URL
	if (strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")) && strings.HasSuffix(strings.ToLower(s), "/skill.md") {
		parsed, err := url.Parse(s)
		if err != nil || parsed.Host == "" {
			return ParsedInput{}, problem("INVALID_INPUT", "URL 格式无效。")
		}
		return ParsedInput{
			Kind:   "raw-url",
			Label:  "SKILL.md 直链",
			Raw:    s,
			RawURL: s,
			Hint:   "下载并校验该 SKILL.md 文件后存入 ~/.fast-skills/skills 托管目录",
		}, nil
	}

	// 7. Generic Git URL / SSH / owner/repo shorthand
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "ssh://") || sshRemote.MatchString(s) || shorthandRemote.MatchString(s) {
		norm, err := NormalizeRemote(s)
		if err != nil {
			return ParsedInput{}, err
		}
		return ParsedInput{
			Kind:    "git",
			Label:   "Git 仓库",
			Raw:     s,
			RepoURL: norm,
			Hint:    "扫描仓库中的 SKILL.md 候选目录",
		}, nil
	}

	// 8. Local path
	return ParsedInput{
		Kind:      "local",
		Label:     "本地目录",
		Raw:       s,
		LocalPath: s,
		Hint:      "扫描本地目录中的技能",
	}, nil
}

// InspectSmart parses any supported input and returns candidate skills.
func (m *Manager) InspectSmart(ctx context.Context, raw, branchOverride string) (ParsedInput, ScanResult, error) {
	parsed, err := ParseSmartInput(raw)
	if err != nil {
		return ParsedInput{}, ScanResult{}, err
	}
	if strings.TrimSpace(branchOverride) != "" {
		parsed.Branch = strings.TrimSpace(branchOverride)
	}
	switch parsed.Kind {
	case "local":
		res, err := m.InspectSource(ctx, SourceInput{Type: "local", Path: parsed.LocalPath})
		return parsed, res, err
	case "git", "github-tree", "npx-skills":
		res, err := m.InspectSource(ctx, SourceInput{Type: "git", URL: parsed.RepoURL, Branch: parsed.Branch})
		if err != nil {
			return parsed, res, err
		}
		// Match hinted skillPath if provided
		if parsed.SkillPath != "" {
			matched := matchSkillHint(res.Skills, parsed.SkillPath)
			if matched != "" {
				parsed.SkillPath = matched
			}
		}
		return parsed, res, nil
	case "npm":
		tmp, err := os.MkdirTemp("", "fast-skills-npm-*")
		if err != nil {
			return parsed, ScanResult{}, err
		}
		defer os.RemoveAll(tmp)
		if err := fetchNpmPackage(ctx, parsed.PackageName, tmp); err != nil {
			return parsed, ScanResult{}, err
		}
		res, err := ScanSkills(tmp, false, 12)
		return parsed, res, err
	case "raw-url":
		tmp, err := os.MkdirTemp("", "fast-skills-raw-*")
		if err != nil {
			return parsed, ScanResult{}, err
		}
		defer os.RemoveAll(tmp)
		skillDir, err := fetchRawSkill(ctx, parsed.RawURL, tmp)
		if err != nil {
			return parsed, ScanResult{}, err
		}
		res, err := ScanSkills(skillDir, false, 1)
		return parsed, res, err
	default:
		return parsed, ScanResult{}, problem("INVALID_INPUT", "无法识别输入格式。")
	}
}

// AddSmart imports a skill from any supported format (local, git, GitHub tree,
// npx skills command, npm package, or raw SKILL.md URL).
func (m *Manager) AddSmart(ctx context.Context, raw string, input SourceInput) (Source, error) {
	parsed, err := ParseSmartInput(raw)
	if err != nil {
		return Source{}, err
	}
	if input.Branch != "" {
		parsed.Branch = input.Branch
	}
	switch parsed.Kind {
	case "local":
		input.Type = "local"
		input.Path = parsed.LocalPath
		return m.AddSource(ctx, input)
	case "git", "github-tree", "npx-skills":
		input.Type = "git"
		input.URL = parsed.RepoURL
		input.Branch = parsed.Branch
		if input.SkillPath == nil && parsed.SkillPath != "" {
			p := parsed.SkillPath
			input.SkillPath = &p
		}
		return m.AddSource(ctx, input)
	case "npm":
		tmp, err := os.MkdirTemp("", "fast-skills-npm-add-*")
		if err != nil {
			return Source{}, err
		}
		defer os.RemoveAll(tmp)
		if err := fetchNpmPackage(ctx, parsed.PackageName, tmp); err != nil {
			return Source{}, err
		}
		input.Type = "local"
		input.Path = tmp
		input.InPlace = false // Must copy into ~/.fast-skills/skills because tmp is cleaned up
		if strings.TrimSpace(input.Name) == "" {
			input.Name = parsed.PackageName
		}
		return m.AddSource(ctx, input)
	case "raw-url":
		tmp, err := os.MkdirTemp("", "fast-skills-raw-add-*")
		if err != nil {
			return Source{}, err
		}
		defer os.RemoveAll(tmp)
		skillDir, err := fetchRawSkill(ctx, parsed.RawURL, tmp)
		if err != nil {
			return Source{}, err
		}
		input.Type = "local"
		input.Path = skillDir
		input.InPlace = false
		return m.AddSource(ctx, input)
	default:
		return Source{}, problem("INVALID_INPUT", "无法识别输入格式。")
	}
}

func matchSkillHint(skills []Skill, hint string) string {
	cleanHint := strings.Trim(strings.ToLower(hint), "/")
	for _, sk := range skills {
		if strings.ToLower(sk.RelativePath) == cleanHint || strings.ToLower(sk.Name) == cleanHint {
			return sk.RelativePath
		}
	}
	for _, sk := range skills {
		if strings.HasSuffix(strings.ToLower(sk.RelativePath), "/"+cleanHint) {
			return sk.RelativePath
		}
	}
	return ""
}

func splitNpmSpec(spec string) (name, version string) {
	spec = strings.TrimSpace(spec)
	version = "latest"
	if strings.HasPrefix(spec, "@") {
		if idx := strings.LastIndex(spec, "@"); idx > 0 {
			return spec[:idx], spec[idx+1:]
		}
		return spec, version
	}
	if idx := strings.Index(spec, "@"); idx > 0 {
		return spec[:idx], spec[idx+1:]
	}
	return spec, version
}

func fetchNpmPackage(ctx context.Context, spec, destDir string) error {
	pkgName, ver := splitNpmSpec(spec)
	if pkgName == "" || strings.ContainsAny(pkgName, " \t\r\n?#") {
		return problem("INVALID_INPUT", "无效的 npm 包名："+spec)
	}
	metaURL := fmt.Sprintf("https://registry.npmjs.org/%s/%s", url.PathEscape(pkgName), url.PathEscape(ver))
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return problem("NETWORK_ERROR", "无法连接 npm Registry："+err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return problem("NOT_FOUND", fmt.Sprintf("npm Registry 未找到包 %s@%s（HTTP %d）", pkgName, ver, resp.StatusCode))
	}
	var meta struct {
		Dist struct {
			Tarball string `json:"tarball"`
		} `json:"dist"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&meta); err != nil {
		return problem("NETWORK_ERROR", "解析 npm 包元数据失败："+err.Error())
	}
	if meta.Dist.Tarball == "" || (!strings.HasPrefix(meta.Dist.Tarball, "https://") && !strings.HasPrefix(meta.Dist.Tarball, "http://")) {
		return problem("NOT_FOUND", "npm 包未提供有效的 tarball 地址。")
	}

	tReq, err := http.NewRequestWithContext(ctx, http.MethodGet, meta.Dist.Tarball, nil)
	if err != nil {
		return err
	}
	tResp, err := client.Do(tReq)
	if err != nil {
		return problem("NETWORK_ERROR", "下载 npm 压缩包失败："+err.Error())
	}
	defer tResp.Body.Close()
	if tResp.StatusCode != http.StatusOK {
		return problem("NETWORK_ERROR", fmt.Sprintf("下载 npm 压缩包失败（HTTP %d）", tResp.StatusCode))
	}
	return extractTarGzSafe(io.LimitReader(tResp.Body, 32<<20), destDir)
}

func extractTarGzSafe(r io.Reader, destDir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return problem("INVALID_SKILL", "解压 npm 压缩包失败："+err.Error())
	}
	defer gz.Close()
	return extractTarStream(gz, destDir)
}

func extractTarStream(r io.Reader, destDir string) error {
	tr := tar.NewReader(r)
	var totalBytes int64
	for files := 0; files < 2000; files++ {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		clean := filepath.Clean(hdr.Name)
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			continue
		}
		// Strip standard npm "package/" prefix
		clean = strings.TrimPrefix(clean, "package"+string(filepath.Separator))
		if clean == "." || clean == "package" {
			continue
		}
		target := filepath.Join(destDir, clean)
		if !inside(destDir, target) {
			return problem("UNSAFE_SKILL", "压缩包包含越界路径："+hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			n, copyErr := io.Copy(f, io.LimitReader(tr, 4<<20))
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			totalBytes += n
			if totalBytes > 32<<20 {
				return problem("INVALID_SKILL", "技能包体积超过 32 MB 限制。")
			}
		}
	}
	return problem("INVALID_SKILL", "技能包文件数量超过限制。")
}

func fetchRawSkill(ctx context.Context, rawURL, destDir string) (string, error) {
	client := &http.Client{Timeout: 25 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", problem("NETWORK_ERROR", "下载 SKILL.md 失败："+err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", problem("NOT_FOUND", fmt.Sprintf("无法下载 SKILL.md（HTTP %d）", resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		return "", err
	}
	if len(data) > 1<<20 {
		return "", problem("INVALID_SKILL", "SKILL.md 超过 1 MB。")
	}
	// Derive folder name from URL parent directory
	u, _ := url.Parse(rawURL)
	folderName := "imported-skill"
	if u != nil {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && validName.MatchString(parts[len(parts)-2]) {
			folderName = parts[len(parts)-2]
		}
	}
	skillDir := filepath.Join(destDir, folderName)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), data, 0o644); err != nil {
		return "", err
	}
	return skillDir, nil
}
