package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	reSSHAccountGH = regexp.MustCompile(`Hi\s+([a-zA-Z0-9_.-]+)!`)
	reSSHAccountGL = regexp.MustCompile(`Welcome to GitLab,\s*@?([a-zA-Z0-9_.-]+)!`)
)

// TestSSH keeps backward compatibility by probing SSH and local HTTPS git credentials.
func (m *Manager) TestSSH(ctx context.Context, host string) SSHStatus {
	return m.TestHostConnection(ctx, "github", host, "", "")
}

// TestHostConnection probes local SSH (respecting ~/.ssh/config, custom port,
// optional explicit key file), local Git HTTP(S) credentials (e.g. macOS osxkeychain),
// saved Access Tokens, and platform reachability (GitHub / GitLab / Gitea).
func (m *Manager) TestHostConnection(ctx context.Context, provider, host, sshPort, keyPath string) SSHStatus {
	scheme, h, _ := parseHostURL(host, provider)
	port := strings.TrimSpace(sshPort)
	sshHost := h
	if strings.Contains(h, ":") {
		sshHost = strings.SplitN(h, ":", 2)[0]
	}
	res := SSHStatus{Host: h, SSHPort: port}

	// 1. Discover all ~/.ssh/*.pub keys
	sshDir := filepath.Join(m.store.Home, ".ssh")
	if entries, err := os.ReadDir(sshDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".pub") {
				priv := filepath.Join(sshDir, strings.TrimSuffix(e.Name(), ".pub"))
				res.AvailableKeys = append(res.AvailableKeys, priv)
			}
		}
	}

	selectedKey := strings.TrimSpace(keyPath)
	if selectedKey != "" {
		pubPath := selectedKey + ".pub"
		if data, err := os.ReadFile(pubPath); err == nil {
			res.KeyPath = selectedKey
			res.PublicKey = strings.TrimSpace(string(data))
			if fpOut, err := exec.CommandContext(ctx, "ssh-keygen", "-lf", pubPath).Output(); err == nil {
				if fields := strings.Fields(string(fpOut)); len(fields) >= 2 {
					res.Fingerprint = fields[1]
				}
			}
		}
	} else {
		for _, candidate := range []string{"id_ed25519_fastskills.pub", "id_ed25519.pub", "id_ecdsa.pub", "id_rsa.pub"} {
			pubPath := filepath.Join(sshDir, candidate)
			if data, err := os.ReadFile(pubPath); err == nil {
				res.KeyPath = strings.TrimSuffix(pubPath, ".pub")
				res.PublicKey = strings.TrimSpace(string(data))
				if fpOut, err := exec.CommandContext(ctx, "ssh-keygen", "-lf", pubPath).Output(); err == nil {
					if fields := strings.Fields(string(fpOut)); len(fields) >= 2 {
						res.Fingerprint = fields[1]
					}
				}
				break
			}
		}
	}

	// 2. Probe SSH respecting ~/.ssh/config & ssh-agent unless explicit key chosen
	probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	args := []string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6", "-o", "StrictHostKeyChecking=accept-new"}
	if selectedKey != "" {
		args = append(args, "-i", selectedKey, "-o", "IdentitiesOnly=yes")
	}
	if port != "" && port != "22" {
		args = append(args, "-p", port)
	}
	args = append(args, "git@"+sshHost)

	cmd := exec.CommandContext(probeCtx, "ssh", args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	combined := strings.TrimSpace(out.String())
	res.RawSSHOutput = combined
	lower := strings.ToLower(combined)

	if strings.Contains(lower, "successfully authenticated") || strings.Contains(lower, "welcome to gitlab") || strings.Contains(lower, "hi there") || (err == nil && combined != "") {
		res.SSHOK = true
		if m := reSSHAccountGH.FindStringSubmatch(combined); m != nil {
			res.Account = m[1]
		} else if m := reSSHAccountGL.FindStringSubmatch(combined); m != nil {
			res.Account = m[1]
		}
	}

	// 3. Probe platform reachability (Gitea / GitLab version)
	res.PlatformInfo = probePlatformVersion(ctx, provider, host)

	// 4. Probe local Git HTTP(S) credential helper (e.g. macOS osxkeychain)
	if user := probeGitHTTPCredential(ctx, scheme, h); user != "" {
		res.HTTPSCredOK = true
		res.HTTPSUser = user
		if res.Account == "" {
			res.Account = user
		}
	}

	// 5. Check saved Access Token in Keychain / private store
	hasSavedToken := m.LoadVaultToken(h) != ""

	switch {
	case res.SSHOK:
		res.OK = true
		res.Detail = "本机 SSH 认证正常，可直接推拉仓库。"
	case hasSavedToken:
		res.OK = true
		res.Detail = "已配置该平台的 Access Token，支持自动列出仓库、页内建仓及 HTTPS 推拉同步。"
	case res.HTTPSCredOK:
		res.OK = true
		res.Detail = fmt.Sprintf("检测到本机 Git 已保存 %s 的 %s 凭据（账号：%s），可直接推拉同步仓库。", h, strings.ToUpper(scheme), res.HTTPSUser)
	default:
		res.OK = false
		portHint := ""
		if port == "" || port == "22" {
			portHint = "（当前测试端口 22；若自建 Gitea/GitLab 使用了 2222 等自定义 SSH 端口，请修改上方端口后重试）"
		}
		if len(res.AvailableKeys) == 0 {
			res.Detail = "未找到可用 SSH 公钥或本机 Git 凭据，请添加 Access Token 或一键生成 SSH 密钥。"
		} else if strings.Contains(lower, "permission denied") {
			res.Detail = "SSH 认证被拒绝（Permission denied）" + portHint + "，也可直接使用 Access Token。"
		} else {
			res.Detail = "无法通过 SSH 连接到 " + sshHost + portHint + "，请检查端口/网络或使用 Access Token。"
		}
	}
	return res
}

func parseHostURL(raw, provider string) (scheme, host, basePath string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		switch provider {
		case "gitlab":
			return "https", "gitlab.com", ""
		case "github":
			return "https", "github.com", ""
		default:
			return "https", "", ""
		}
	}
	scheme = "https"
	if strings.HasPrefix(s, "http://") {
		scheme = "http"
	} else if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return scheme, cleanHost(raw), ""
	}
	return u.Scheme, u.Host, strings.TrimRight(u.Path, "/")
}

func probePlatformVersion(ctx context.Context, provider, host string) string {
	base := apiBaseURL(provider, host)
	if base == "" {
		return ""
	}
	var endpoint string
	switch provider {
	case "gitea":
		endpoint = "/version"
	default:
		return ""
	}
	pCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(pCtx, http.MethodGet, base+endpoint, nil)
	if err != nil {
		return ""
	}
	resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var v struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&v) == nil && v.Version != "" {
		return "Gitea " + v.Version
	}
	return ""
}

func probeGitHTTPCredential(ctx context.Context, scheme, host string) string {
	user, pass := loadGitHTTPCredential(ctx, scheme, host)
	if user != "" && pass != "" {
		return user
	}
	return ""
}

func loadGitHTTPCredential(ctx context.Context, scheme, host string) (string, string) {
	if host == "" {
		return "", ""
	}
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	pCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pCtx, "git", "credential", "fill")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = strings.NewReader("protocol=" + scheme + "\nhost=" + host + "\n\n")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", ""
	}
	var user, pass string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "username=") {
			user = strings.TrimSpace(strings.TrimPrefix(line, "username="))
		} else if strings.HasPrefix(line, "password=") {
			pass = strings.TrimSpace(strings.TrimPrefix(line, "password="))
		}
	}
	if user != "" && pass != "" {
		return user, pass
	}
	return "", ""
}

// GenerateSSHKey creates a dedicated ed25519 SSH key pair in ~/.ssh/id_ed25519_fastskills
// (without overwriting any existing file) and returns the public key ready to paste.
func (m *Manager) GenerateSSHKey(ctx context.Context) (string, string, error) {
	sshDir := filepath.Join(m.store.Home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return "", "", err
	}
	privPath := filepath.Join(sshDir, "id_ed25519_fastskills")
	pubPath := privPath + ".pub"
	if data, err := os.ReadFile(pubPath); err == nil {
		return privPath, strings.TrimSpace(string(data)), nil
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "desktop"
	}
	cmd := exec.CommandContext(ctx, "ssh-keygen", "-t", "ed25519", "-N", "", "-C", "fast-skills@"+hostname, "-f", privPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", "", problem("SSH_KEYGEN_FAILED", "生成 SSH 密钥失败："+strings.TrimSpace(string(out)))
	}
	data, err := os.ReadFile(pubPath)
	if err != nil {
		return "", "", err
	}
	return privPath, strings.TrimSpace(string(data)), nil
}

func apiBaseURL(provider, host string) string {
	scheme, h, subPath := parseHostURL(host, provider)
	if h == "" {
		return ""
	}
	switch provider {
	case "github":
		if h == "github.com" {
			return "https://api.github.com"
		}
		return scheme + "://" + h + subPath + "/api/v3"
	case "gitlab":
		return scheme + "://" + h + subPath + "/api/v4"
	case "gitea":
		return scheme + "://" + h + subPath + "/api/v1"
	default:
		return ""
	}
}

func extractAPIError(data []byte, code int) string {
	var body struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(data, &body) == nil {
		if body.Message != "" {
			return fmt.Sprintf("HTTP %d: %s", code, body.Message)
		}
		if body.Error != "" {
			return fmt.Sprintf("HTTP %d: %s", code, body.Error)
		}
	}
	return fmt.Sprintf("HTTP %d", code)
}

func (m *Manager) resolveAPIAuth(ctx context.Context, provider, host, explicitToken string) (token, basicUser, basicPass string) {
	if explicitToken != "" {
		return explicitToken, "", ""
	}
	if saved := m.LoadVaultToken(host); saved != "" {
		return saved, "", ""
	}
	scheme, h, _ := parseHostURL(host, provider)
	u, p := loadGitHTTPCredential(ctx, scheme, h)
	if u != "" && p != "" {
		return "", u, p
	}
	return "", "", ""
}

func (m *Manager) apiDo(ctx context.Context, provider, host, token, method, endpoint string, body any) ([]byte, int, error) {
	return m.apiDoWithAuth(ctx, provider, host, token, "", "", method, endpoint, body)
}

func (m *Manager) apiDoWithAuth(ctx context.Context, provider, host, token, basicUser, basicPass, method, endpoint string, body any) ([]byte, int, error) {
	base := apiBaseURL(provider, host)
	if base == "" {
		return nil, 0, problem("UNSUPPORTED_PROVIDER", "通用 Git 不支持平台 API，请直接填写仓库地址。")
	}
	var payloadBytes []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		payloadBytes = b
	}
	authKind := "none"
	if token != "" {
		authKind = "token"
	} else if basicUser != "" {
		authKind = "git-credential(" + basicUser + ")"
	}
	start := time.Now()
	client := &http.Client{Timeout: 20 * time.Second}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			m.LogWarn("vault.api", fmt.Sprintf("%s %s%s attempt %d/3 retrying: %v", method, base, endpoint, attempt+1, lastErr))
			select {
			case <-ctx.Done():
				return nil, 0, problem("NETWORK_ERROR", "连接托管平台 API 已取消或超时。")
			case <-time.After(time.Duration(attempt) * 400 * time.Millisecond):
			}
		}
		var reader io.Reader
		if payloadBytes != nil {
			reader = bytes.NewReader(payloadBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, base+endpoint, reader)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Accept", "application/json")
		if payloadBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			switch provider {
			case "gitlab":
				req.Header.Set("PRIVATE-TOKEN", token)
			case "gitea":
				req.Header.Set("Authorization", "token "+token)
			default:
				req.Header.Set("Authorization", "Bearer "+token)
			}
		} else if basicUser != "" && basicPass != "" {
			req.SetBasicAuth(basicUser, basicPass)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			m.LogWarn("vault.api", fmt.Sprintf("%s %s%s -> HTTP %d (%dms) auth=%s detail=%s", method, base, endpoint, resp.StatusCode, time.Since(start).Milliseconds(), authKind, extractAPIError(data, resp.StatusCode)))
		} else {
			m.LogInfo("vault.api", fmt.Sprintf("%s %s%s -> HTTP %d (%dms) auth=%s", method, base, endpoint, resp.StatusCode, time.Since(start).Milliseconds(), authKind))
		}
		return data, resp.StatusCode, readErr
	}
	m.LogError("vault.api", fmt.Sprintf("%s %s%s failed (%dms) auth=%s err=%v", method, base, endpoint, time.Since(start).Milliseconds(), authKind, lastErr))
	return nil, 0, problem("NETWORK_ERROR", "连接托管平台 API 失败："+lastErr.Error())
}

// VerifyAndSaveToken validates a Personal Access Token against GitHub/GitLab/Gitea
// and securely stores it in the system keychain / private credentials store.
func (m *Manager) VerifyAndSaveToken(ctx context.Context, provider, host, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", problem("INVALID_INPUT", "请输入 Access Token。")
	}
	data, code, err := m.apiDo(ctx, provider, host, token, http.MethodGet, "/user", nil)
	if err != nil {
		return "", err
	}
	if code < 200 || code >= 300 {
		return "", problem("AUTH_FAILED", "凭据验证失败（"+extractAPIError(data, code)+"），请检查 Token 权限与实例地址。")
	}
	var user struct {
		Login    string `json:"login"`
		Username string `json:"username"`
	}
	_ = json.Unmarshal(data, &user)
	account := user.Login
	if account == "" {
		account = user.Username
	}
	if err := m.SaveVaultToken(host, token); err != nil {
		return "", err
	}
	return account, nil
}

// ListVaultRepos lists user repositories from GitHub, GitLab, or Gitea using a saved token
// or automatically falling back to the local Git HTTPS credential helper (e.g. macOS Keychain).
func (m *Manager) ListVaultRepos(ctx context.Context, provider, host string) ([]RemoteRepo, error) {
	token, basicUser, basicPass := m.resolveAPIAuth(ctx, provider, host, "")
	if token == "" && basicUser == "" {
		return nil, problem("AUTH_REQUIRED", "拉取仓库列表需要填写 Access Token 或配置本机 Git HTTPS 凭据，也可切到「手动填写仓库地址」。")
	}
	var endpoint string
	switch provider {
	case "github":
		endpoint = "/user/repos?sort=updated&per_page=30&affiliation=owner"
	case "gitlab":
		endpoint = "/projects?owned=true&order_by=updated_at&per_page=30"
	case "gitea":
		endpoint = "/user/repos?limit=30"
	default:
		return nil, problem("UNSUPPORTED_PROVIDER", "当前平台不支持自动列出仓库。")
	}
	data, code, err := m.apiDoWithAuth(ctx, provider, host, token, basicUser, basicPass, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if code < 200 || code >= 300 {
		return nil, problem("API_ERROR", "获取仓库列表失败（"+extractAPIError(data, code)+"）。")
	}
	repos := []RemoteRepo{}
	if provider == "gitlab" {
		var raw []struct {
			PathWithNamespace string `json:"path_with_namespace"`
			Path              string `json:"path"`
			HTTPURLToRepo     string `json:"http_url_to_repo"`
			SSHURLToRepo      string `json:"ssh_url_to_repo"`
			Visibility        string `json:"visibility"`
			Description       string `json:"description"`
			DefaultBranch     string `json:"default_branch"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, err
		}
		for _, r := range raw {
			owner := ""
			if idx := strings.IndexByte(r.PathWithNamespace, '/'); idx > 0 {
				owner = r.PathWithNamespace[:idx]
			}
			repos = append(repos, RemoteRepo{
				FullName: r.PathWithNamespace, Owner: owner, Name: r.Path,
				CloneURL: r.HTTPURLToRepo, SSHURL: r.SSHURLToRepo,
				Private: r.Visibility != "public", Description: r.Description, DefaultBranch: r.DefaultBranch,
			})
		}
		return repos, nil
	}
	var raw []struct {
		FullName      string `json:"full_name"`
		Name          string `json:"name"`
		CloneURL      string `json:"clone_url"`
		SSHURL        string `json:"ssh_url"`
		Private       bool   `json:"private"`
		Description   string `json:"description"`
		DefaultBranch string `json:"default_branch"`
		Owner         struct {
			Login    string `json:"login"`
			Username string `json:"username"`
		} `json:"owner"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	for _, r := range raw {
		owner := r.Owner.Login
		if owner == "" {
			owner = r.Owner.Username
		}
		repos = append(repos, RemoteRepo{
			FullName: r.FullName, Owner: owner, Name: r.Name,
			CloneURL: r.CloneURL, SSHURL: r.SSHURL,
			Private: r.Private, Description: r.Description, DefaultBranch: r.DefaultBranch,
		})
	}
	return repos, nil
}

// CreateVaultRepo creates a new repository on GitHub, GitLab, or Gitea via REST API,
// using either a saved Access Token or the local Git HTTPS credential helper (e.g. macOS Keychain).
func (m *Manager) CreateVaultRepo(ctx context.Context, input CreateRepoInput) (RemoteRepo, error) {
	input.Name = strings.TrimSpace(input.Name)
	if err := safeName(input.Name); err != nil {
		return RemoteRepo{}, problem("INVALID_INPUT", "仓库名称格式无效，请使用字母、数字和短横线。")
	}
	token, basicUser, basicPass := m.resolveAPIAuth(ctx, input.Provider, input.Host, "")
	if token == "" && basicUser == "" {
		return RemoteRepo{}, problem("AUTH_REQUIRED", "创建仓库需要先在 Step 1 配置 Access Token 或本机 Git HTTPS 凭据。")
	}
	var endpoint string
	var payload map[string]any
	switch input.Provider {
	case "github":
		endpoint = "/user/repos"
		payload = map[string]any{"name": input.Name, "description": input.Description, "private": input.Private, "auto_init": true}
	case "gitlab":
		endpoint = "/projects"
		vis := "private"
		if !input.Private {
			vis = "public"
		}
		payload = map[string]any{"name": input.Name, "description": input.Description, "visibility": vis, "initialize_with_readme": true}
	case "gitea":
		endpoint = "/user/repos"
		payload = map[string]any{"name": input.Name, "description": input.Description, "private": input.Private, "auto_init": true, "default_branch": "main"}
	default:
		return RemoteRepo{}, problem("UNSUPPORTED_PROVIDER", "当前平台不支持 API 创建仓库。")
	}

	data, code, err := m.apiDoWithAuth(ctx, input.Provider, input.Host, token, basicUser, basicPass, http.MethodPost, endpoint, payload)
	if err != nil {
		return RemoteRepo{}, err
	}
	if code < 200 || code >= 300 {
		return RemoteRepo{}, problem("API_ERROR", "创建仓库失败（"+extractAPIError(data, code)+"）。")
	}
	if input.Provider == "gitlab" {
		var r struct {
			PathWithNamespace string `json:"path_with_namespace"`
			Path              string `json:"path"`
			HTTPURLToRepo     string `json:"http_url_to_repo"`
			SSHURLToRepo      string `json:"ssh_url_to_repo"`
			DefaultBranch     string `json:"default_branch"`
		}
		_ = json.Unmarshal(data, &r)
		owner := ""
		if idx := strings.IndexByte(r.PathWithNamespace, '/'); idx > 0 {
			owner = r.PathWithNamespace[:idx]
		}
		return RemoteRepo{FullName: r.PathWithNamespace, Owner: owner, Name: r.Path, CloneURL: r.HTTPURLToRepo, SSHURL: r.SSHURLToRepo, Private: input.Private, DefaultBranch: r.DefaultBranch}, nil
	}
	var r struct {
		FullName      string `json:"full_name"`
		Name          string `json:"name"`
		CloneURL      string `json:"clone_url"`
		SSHURL        string `json:"ssh_url"`
		DefaultBranch string `json:"default_branch"`
		Owner         struct {
			Login    string `json:"login"`
			Username string `json:"username"`
		} `json:"owner"`
	}
	_ = json.Unmarshal(data, &r)
	owner := r.Owner.Login
	if owner == "" {
		owner = r.Owner.Username
	}
	if r.DefaultBranch == "" {
		r.DefaultBranch = "main"
	}
	return RemoteRepo{FullName: r.FullName, Owner: owner, Name: r.Name, CloneURL: r.CloneURL, SSHURL: r.SSHURL, Private: input.Private, DefaultBranch: r.DefaultBranch}, nil
}
