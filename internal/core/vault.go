package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

type vaultManifest struct {
	Version int                           `json:"version"`
	Skills  map[string]vaultManifestEntry `json:"skills"`
}

type vaultManifestEntry struct {
	Hash      string `json:"hash,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Machine   string `json:"machine,omitempty"`
	Deleted   bool   `json:"deleted,omitempty"`
	DeletedAt string `json:"deletedAt,omitempty"`
}

func parseVaultTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func setDirModTime(dir string, t time.Time) {
	if t.IsZero() {
		return
	}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		_ = os.Chtimes(p, t, t)
		return nil
	})
}

func (m *Manager) vaultRepoDir() string {
	return filepath.Join(m.store.Root, "vault", "repo")
}

func (m *Manager) sharedSkillPath(name string) string {
	return filepath.Join(m.managedSkillsRoot(), name)
}

func defaultMachineName() string {
	h, err := os.Hostname()
	if err != nil || strings.TrimSpace(h) == "" {
		return "本机"
	}
	return strings.TrimSuffix(strings.TrimSpace(h), ".local")
}

// shouldIgnoreSkillEntry skips VCS metadata, OS junk, and transient dependency/bytecode
// caches so local and remote Vault hashes always converge cleanly without syncing bloat.
func shouldIgnoreSkillEntry(name string, isDir bool) bool {
	if isDir {
		switch name {
		case ".git", "node_modules", "__pycache__", ".fast-skills-backups", ".venv", "venv":
			return true
		}
		return false
	}
	if name == ".DS_Store" || strings.HasPrefix(name, "._") || strings.HasSuffix(name, ".pyc") || strings.HasSuffix(name, ".pyo") {
		return true
	}
	return false
}

// hashSkillDir computes a deterministic content hash across all files in dir,
// ignoring transient caches/metadata, so multi-machine sync never depends on filesystem mtime.
func hashSkillDir(dir string) (string, error) {
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", problem("INVALID_SKILL", "技能路径不是目录："+dir)
	}
	files := []string{}
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		name := d.Name()
		if path != dir && shouldIgnoreSkillEntry(name, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, rel := range files {
		h.Write([]byte(rel))
		h.Write([]byte{0})
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return "", err
		}
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12], nil
}

// gitVault executes git commands for the personal vault using:
// - HTTP Basic Authorization header via git -c http.extraHeader (cross-platform, never persisted to .git/config) for token auth
// - System git credential helper (e.g. macOS osxkeychain) for https-credential auth
// - User's ~/.ssh/config & ssh-agent (or explicitly selected SSHKeyPath / SSHPort) for SSH auth
func (m *Manager) gitVault(ctx context.Context, vault VaultConfig, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	flags := []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}
	if strings.HasPrefix(vault.RemoteURL, "http") {
		// Force HTTP/1.1 to avoid Apple Git (LibreSSL) SSL_ERROR_SYSCALL over HTTP/2 + TUN proxies.
		flags = append(flags, "-c", "http.version=HTTP/1.1")
	}
	if vault.AuthMethod == "token" && strings.HasPrefix(vault.RemoteURL, "http") {
		if token := m.LoadVaultToken(vault.Host); token != "" {
			user := vault.TokenUser
			switch vault.Provider {
			case "gitlab":
				user = "oauth2"
			case "github":
				if user == "" {
					user = "x-access-token"
				}
			default: // gitea / custom
				if user == "" {
					user = vault.Owner
				}
				if user == "" {
					user = "token"
				}
			}
			encoded := base64.StdEncoding.EncodeToString([]byte(user + ":" + token))
			flags = append(flags, "-c", "http.extraHeader=Authorization: Basic "+encoded)
		}
	}
	if dir != "" {
		flags = append(flags, "-C", dir)
	}
	flags = append(flags, args...)
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if vault.AuthMethod == "ssh" {
		sshArgs := []string{"ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new"}
		if strings.TrimSpace(vault.SSHKeyPath) != "" {
			sshArgs = append(sshArgs, "-i", fmt.Sprintf("%q", vault.SSHKeyPath), "-o", "IdentitiesOnly=yes")
		}
		if p := strings.TrimSpace(vault.SSHPort); p != "" && p != "22" {
			sshArgs = append(sshArgs, "-p", p)
		}
		env = append(env, "GIT_SSH_COMMAND="+strings.Join(sshArgs, " "))
	}

	start := time.Now()
	op := ""
	if len(args) > 0 {
		op = args[0]
	}
	var lastOut, lastMsg string
	var lastErr error
	maxAttempts := 1
	if op == "ls-remote" || op == "clone" || op == "fetch" || op == "push" || op == "pull" {
		maxAttempts = 5
	}
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			m.LogWarn("vault.git", fmt.Sprintf("%s attempt %d/%d retrying after transient error: %s", op, attempt+1, maxAttempts, lastMsg))
			select {
			case <-ctx.Done():
				return "", problem("VAULT_GIT_ERROR", "托管仓库网络操作已取消或超时。")
			case <-time.After(time.Duration(attempt) * 450 * time.Millisecond):
			}
		}
		cmd := exec.CommandContext(ctx, "git", flags...)
		cmd.WaitDelay = 2 * time.Second
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		lastErr = cmd.Run()
		lastOut = strings.TrimSpace(stdout.String())
		lastMsg = strings.TrimSpace(stderr.String())
		if lastErr == nil {
			if maxAttempts > 1 || op == "commit" {
				m.LogInfo("vault.git", fmt.Sprintf("%s ok (%dms) attempt=%d remote=%s", op, time.Since(start).Milliseconds(), attempt+1, vault.RemoteURL))
			}
			return lastOut, nil
		}
		if ctx.Err() != nil || !isTransientGitNetError(lastMsg) {
			break
		}
	}

	msg := lastMsg
	if msg == "" && lastErr != nil {
		msg = lastErr.Error()
	}
	m.LogError("vault.git", fmt.Sprintf("%s failed (%dms) remote=%s err=%s", op, time.Since(start).Milliseconds(), vault.RemoteURL, msg))
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "repository not found") || strings.Contains(lower, "not found"):
		return "", problem("VAULT_REPO_NOT_FOUND", fmt.Sprintf("远端仓库不存在或无访问权限（%s）。请确认仓库已在平台创建，或在 Step 1 填写 Access Token 后点「+ 页面直接新建仓库」。", vault.RemoteURL))
	case strings.Contains(lower, "authentication failed") || strings.Contains(lower, "401") || strings.Contains(lower, "403"):
		return "", problem("VAULT_AUTH_FAILED", fmt.Sprintf("仓库认证失败（%s），请检查 Access Token / SSH 公钥或本机 Git 凭据权限。", msg))
	case isGitHTTP2SSLError(msg):
		return "", problem("VAULT_TLS_ERROR", fmt.Sprintf("HTTPS TLS 握手多次重试后仍失败（%s），请检查当前代理/VPN 对该域名的分流规则，或改用 SSH 连接。", msg))
	}
	return "", problem("VAULT_GIT_ERROR", fmt.Sprintf("托管仓库 git %s 失败：%s", args[0], msg))
}

// probeRemoteRepo verifies remote reachability/auth via git ls-remote --symref
// and returns (isEmpty, detectedDefaultBranch, error). Never swallows auth or 404 errors!
func (m *Manager) probeRemoteRepo(ctx context.Context, vault VaultConfig) (bool, string, error) {
	out, err := m.gitVault(ctx, vault, "", "ls-remote", "--symref", "--", vault.RemoteURL)
	if err != nil {
		return false, "", err
	}
	if strings.TrimSpace(out) == "" {
		return true, "", nil
	}
	detectedBranch := ""
	for _, line := range strings.Split(out, "\n") {
		// Example: "ref: refs/heads/master\tHEAD"
		if strings.HasPrefix(line, "ref: refs/heads/") && strings.Contains(line, "\tHEAD") {
			b := strings.TrimPrefix(line, "ref: refs/heads/")
			if idx := strings.IndexByte(b, '\t'); idx > 0 {
				detectedBranch = strings.TrimSpace(b[:idx])
			}
		}
	}
	return false, detectedBranch, nil
}

func (m *Manager) ensureVaultRepo(ctx context.Context, vault VaultConfig) (string, error) {
	repoDir := m.vaultRepoDir()
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(repoDir), 0o700); err != nil {
			return "", err
		}
		isEmpty, _, err := m.probeRemoteRepo(ctx, vault)
		if err != nil {
			return "", err
		}
		if isEmpty {
			if err := os.MkdirAll(repoDir, 0o700); err != nil {
				return "", err
			}
			if _, initErr := m.gitVault(ctx, vault, repoDir, "init", "-b", vault.Branch); initErr != nil {
				return "", initErr
			}
			if _, remErr := m.gitVault(ctx, vault, repoDir, "remote", "add", "origin", vault.RemoteURL); remErr != nil {
				return "", remErr
			}
		} else {
			if _, cloneErr := m.gitVault(ctx, vault, "", "clone", "--", vault.RemoteURL, repoDir); cloneErr != nil {
				return "", cloneErr
			}
		}
	} else {
		_, _ = m.gitVault(ctx, vault, repoDir, "remote", "set-url", "origin", vault.RemoteURL)
	}
	// Ensure git identity for local commits inside the vault mirror
	if name, _ := m.gitVault(ctx, vault, repoDir, "config", "user.name"); name == "" {
		_, _ = m.gitVault(ctx, vault, repoDir, "config", "user.name", "Fast Skills")
	}
	if email, _ := m.gitVault(ctx, vault, repoDir, "config", "user.email"); email == "" {
		_, _ = m.gitVault(ctx, vault, repoDir, "config", "user.email", "fast-skills@local")
	}
	return repoDir, nil
}

func readVaultManifest(repoDir string) vaultManifest {
	mf := vaultManifest{Version: 1, Skills: map[string]vaultManifestEntry{}}
	data, err := os.ReadFile(filepath.Join(repoDir, "fast-skills.manifest.json"))
	if err != nil {
		return mf
	}
	_ = json.Unmarshal(data, &mf)
	if mf.Skills == nil {
		mf.Skills = map[string]vaultManifestEntry{}
	}
	return mf
}

func writeVaultManifest(repoDir string, mf vaultManifest) error {
	mf.Version = 1
	if mf.Skills == nil {
		mf.Skills = map[string]vaultManifestEntry{}
	}
	return atomicJSON(filepath.Join(repoDir, "fast-skills.manifest.json"), mf)
}

// ConfigureVault saves the user's personal hosting repository configuration
// and initializes the local vault mirror.
func (m *Manager) ConfigureVault(ctx context.Context, cfg VaultConfig) (VaultConfig, error) {
	cfg.RemoteURL = strings.TrimSpace(cfg.RemoteURL)
	if cfg.RemoteURL == "" {
		return VaultConfig{}, problem("INVALID_INPUT", "请提供托管仓库地址。")
	}
	if cfg.Branch == "" {
		cfg.Branch = "main"
	}
	if cfg.Strategy == "" {
		cfg.Strategy = "lww"
	}
	if cfg.MachineName == "" {
		cfg.MachineName = defaultMachineName()
	}
	if cfg.AuthMethod == "" {
		cfg.AuthMethod = "ssh"
	}
	if cfg.Tracked == nil {
		cfg.Tracked = map[string]VaultSkillState{}
	}
	if cfg.Owner == "" || cfg.Repo == "" {
		// Derive owner/repo from remote URL
		trim := strings.TrimSuffix(cfg.RemoteURL, ".git")
		trim = strings.ReplaceAll(trim, ":", "/")
		parts := strings.Split(strings.Trim(trim, "/"), "/")
		if len(parts) >= 2 {
			cfg.Owner = parts[len(parts)-2]
			cfg.Repo = parts[len(parts)-1]
		}
	}
	if cfg.Host == "" {
		cfg.Host = "github.com"
	}

	// Verify remote reachability & auto-detect default branch (e.g. master vs main).
	// If the repo does not exist yet on GitHub/GitLab/Gitea and we have API auth (Token or local Git HTTPS cred),
	// automatically create it as a private repository so the user doesn't have to leave the app!
	isEmpty, detectedBranch, err := m.probeRemoteRepo(ctx, cfg)
	if err != nil && ErrorCode(err) == "VAULT_REPO_NOT_FOUND" && cfg.Repo != "" && (cfg.Provider == "gitea" || cfg.Provider == "github" || cfg.Provider == "gitlab") {
		if tok, u, _ := m.resolveAPIAuth(ctx, cfg.Provider, cfg.Host, ""); tok != "" || u != "" {
			created, cErr := m.CreateVaultRepo(ctx, CreateRepoInput{
				Provider:    cfg.Provider,
				Host:        cfg.Host,
				Name:        cfg.Repo,
				Description: "Fast Skills 个人跨机器技能托管仓库",
				Private:     true,
			})
			if cErr != nil {
				return VaultConfig{}, problem("VAULT_AUTO_CREATE_FAILED", fmt.Sprintf("远端仓库不存在，自动在平台创建「%s」失败：%s", cfg.Repo, cErr.Error()))
			}
			if cfg.AuthMethod == "ssh" && created.SSHURL != "" {
				cfg.RemoteURL = created.SSHURL
			} else if created.CloneURL != "" {
				cfg.RemoteURL = created.CloneURL
			}
			if created.Owner != "" {
				cfg.Owner = created.Owner
			}
			if created.DefaultBranch != "" {
				cfg.Branch = created.DefaultBranch
			}
			isEmpty, detectedBranch, err = m.probeRemoteRepo(ctx, cfg)
		}
	}
	if err != nil {
		return VaultConfig{}, err
	}
	if !isEmpty && detectedBranch != "" && (cfg.Branch == "" || cfg.Branch == "main") {
		cfg.Branch = detectedBranch
	}
	if cfg.Branch == "" {
		cfg.Branch = "main"
	}

	// Reset local mirror if remote changed
	existing, _ := m.store.Read()
	if existing.Vault != nil && existing.Vault.RemoteURL != cfg.RemoteURL {
		_ = os.RemoveAll(m.vaultRepoDir())
	}
	if _, err := m.ensureVaultRepo(ctx, cfg); err != nil {
		return VaultConfig{}, err
	}

	err = m.store.update(func(config *Config, _ *transaction) error {
		if config.Vault != nil && config.Vault.RemoteURL == cfg.RemoteURL && len(cfg.Tracked) == 0 {
			cfg.Tracked = config.Vault.Tracked
		}
		copyCfg := cfg
		config.Vault = &copyCfg
		record(config, "vault.configure", fmt.Sprintf("已绑定个人托管仓库 %s/%s（%s）。", cfg.Owner, cfg.Repo, cfg.Provider), nil)
		return nil
	})
	return cfg, err
}

// SetVaultStrategy changes the multi-machine conflict resolution strategy (safe | lww | manual).
func (m *Manager) SetVaultStrategy(strategy string) error {
	if strategy != "safe" && strategy != "lww" && strategy != "manual" {
		return problem("INVALID_INPUT", "无效的同步策略。")
	}
	return m.store.update(func(config *Config, _ *transaction) error {
		if config.Vault == nil {
			return problem("VAULT_NOT_CONFIGURED", "请先配置个人托管仓库。")
		}
		config.Vault.Strategy = strategy
		record(config, "vault.strategy", "已更新多机同步策略为 "+strategy+"。", nil)
		return nil
	})
}

func (m *Manager) fetchVaultRemote(ctx context.Context, vault VaultConfig, repoDir string) (hasRemoteBranch bool, err error) {
	if _, err := m.gitVault(ctx, vault, repoDir, "fetch", "origin", vault.Branch); err != nil {
		// Remote branch may not exist yet on an empty repo
		if _, checkErr := m.gitVault(ctx, vault, repoDir, "ls-remote", "--heads", "origin", vault.Branch); checkErr == nil {
			return false, nil
		}
		return false, err
	}
	if _, err := m.gitVault(ctx, vault, repoDir, "rev-parse", "--verify", "origin/"+vault.Branch); err != nil {
		return false, nil
	}
	return true, nil
}

func (m *Manager) readRemoteVaultState(ctx context.Context, vault VaultConfig, repoDir string, hasRemote bool) (vaultManifest, map[string]string, map[string]string, error) {
	mf := vaultManifest{Version: 1, Skills: map[string]vaultManifestEntry{}}
	hashes := map[string]string{}
	contents := map[string]string{}
	if !hasRemote {
		return mf, hashes, contents, nil
	}
	tmp, err := os.MkdirTemp("", "fast-skills-vault-remote-*")
	if err != nil {
		return mf, hashes, contents, err
	}
	defer os.RemoveAll(tmp)

	// Export origin/<branch> cleanly into tmp without touching current worktree
	archiveCmd := exec.CommandContext(ctx, "git", "-C", repoDir, "archive", "origin/"+vault.Branch)
	var tarBuf bytes.Buffer
	archiveCmd.Stdout = &tarBuf
	if err := archiveCmd.Run(); err != nil {
		return mf, hashes, contents, nil
	}
	if err := extractPlainTar(&tarBuf, tmp); err != nil {
		return mf, hashes, contents, err
	}
	mf = readVaultManifest(tmp)
	skillsRoot := filepath.Join(tmp, "skills")
	entries, err := os.ReadDir(skillsRoot)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			dir := filepath.Join(skillsRoot, e.Name())
			if h, err := hashSkillDir(dir); err == nil && h != "" {
				hashes[e.Name()] = h
			}
			if raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md")); err == nil {
				contents[e.Name()] = string(raw)
			}
		}
	}
	return mf, hashes, contents, nil
}

func extractPlainTar(r io.Reader, dest string) error {
	// archive produces uncompressed tar
	// reuse archive/tar via standard library
	return extractTarStream(r, dest)
}

// VaultStatus inspects local managed skills against the remote personal vault
// using three-way content hashes (baseHash, localHash, remoteHash).
func (m *Manager) VaultStatus(ctx context.Context) ([]VaultSkillDiff, error) {
	config, err := m.store.Read()
	if err != nil {
		return nil, err
	}
	if config.Vault == nil {
		return nil, problem("VAULT_NOT_CONFIGURED", "尚未配置个人托管仓库。")
	}
	vault := *config.Vault
	repoDir, err := m.ensureVaultRepo(ctx, vault)
	if err != nil {
		return nil, err
	}
	hasRemote, err := m.fetchVaultRemote(ctx, vault, repoDir)
	if err != nil {
		return nil, err
	}
	remoteMF, remoteHashes, remoteContents, err := m.readRemoteVaultState(ctx, vault, repoDir, hasRemote)
	if err != nil {
		return nil, err
	}

	_, catalog := m.catalog(config)
	localByName := map[string]Skill{}
	for _, sk := range catalog {
		localByName[sk.Name] = sk
	}

	allNames := map[string]bool{}
	for name := range localByName {
		allNames[name] = true
	}
	for name := range remoteHashes {
		allNames[name] = true
	}
	for name := range remoteMF.Skills {
		allNames[name] = true
	}
	for name := range vault.Tracked {
		allNames[name] = true
	}

	names := make([]string, 0, len(allNames))
	for name := range allNames {
		names = append(names, name)
	}
	sort.Strings(names)

	diffs := make([]VaultSkillDiff, 0, len(names))
	for _, name := range names {
		tracked := vault.Tracked[name]
		sk, hasLocal := localByName[name]
		rHash := remoteHashes[name]
		rEntry := remoteMF.Skills[name]

		// Skip skills already absent on both sides (e.g., completed deletions)
		if !hasLocal && rHash == "" {
			continue
		}

		var lHash, lContent, desc, lTimeStr string
		var lModTime time.Time
		if hasLocal {
			lHash, _ = hashSkillDir(sk.Path)
			lModTime = skillDirModTime(sk.Path).UTC()
			if !lModTime.IsZero() {
				lTimeStr = lModTime.Format(time.RFC3339Nano)
			}
			if raw, err := os.ReadFile(filepath.Join(sk.Path, "SKILL.md")); err == nil {
				lContent = string(raw)
			}
			desc = sk.Description
		}

		rModTime := parseVaultTime(rEntry.UpdatedAt)
		rDelTime := parseVaultTime(rEntry.DeletedAt)
		base := tracked.BaseHash
		st := "synced"
		remoteTimeDisplay := rEntry.UpdatedAt

		switch {
		case hasLocal && rHash == "":
			if rEntry.Deleted && !rDelTime.IsZero() && (lModTime.IsZero() || !lModTime.After(rDelTime)) {
				st = "delete-local"
				remoteTimeDisplay = rEntry.DeletedAt
			} else {
				// Unified hosting: any managed skill not yet in remote vault is queued for push
				st = "push"
			}
		case !hasLocal && rHash != "":
			st = "pull"
		case lHash == rHash && lHash != "":
			st = "synced"
		case base != "" && lHash != base && rHash == base:
			st = "push"
		case base != "" && lHash == base && rHash != base:
			st = "pull"
		default:
			// Both sides modified or first-time convergence across machines
			if vault.Strategy == "lww" {
				if !rModTime.IsZero() && rModTime.After(lModTime) {
					st = "pull"
				} else {
					st = "push"
				}
			} else {
				st = "conflict"
			}
		}

		diffs = append(diffs, VaultSkillDiff{
			Name:          name,
			Status:        st,
			LocalHash:     lHash,
			RemoteHash:    rHash,
			BaseHash:      base,
			LocalTime:     lTimeStr,
			RemoteTime:    remoteTimeDisplay,
			RemoteMachine: rEntry.Machine,
			LocalContent:  lContent,
			RemoteContent: remoteContents[name],
			Description:   desc,
		})
	}
	return diffs, nil
}

// VaultSync executes multi-machine sync according to the configured strategy
// (default latest-wins: pushing newer local skills, pulling newer remote skills,
// applying remote delete tombstones safely with backups, and auto-mounting enabled Agents).
func (m *Manager) VaultSync(ctx context.Context, onlySkills []string) (VaultSyncSummary, error) {
	start := time.Now()
	diffs, err := m.VaultStatus(ctx)
	if err != nil {
		return VaultSyncSummary{}, err
	}
	config, err := m.store.Read()
	if err != nil || config.Vault == nil {
		return VaultSyncSummary{}, problem("VAULT_NOT_CONFIGURED", "尚未配置个人托管仓库。")
	}
	vault := *config.Vault
	repoDir, err := m.ensureVaultRepo(ctx, vault)
	if err != nil {
		return VaultSyncSummary{}, err
	}

	// Sync working tree of vault mirror to origin/<branch> if it exists
	if _, err := m.gitVault(ctx, vault, repoDir, "rev-parse", "--verify", "origin/"+vault.Branch); err == nil {
		_, _ = m.gitVault(ctx, vault, repoDir, "checkout", "-B", vault.Branch, "origin/"+vault.Branch)
		_, _ = m.gitVault(ctx, vault, repoDir, "clean", "-fdx")
	} else {
		_, _ = m.gitVault(ctx, vault, repoDir, "checkout", "-B", vault.Branch)
	}

	summary := VaultSyncSummary{Pushed: []string{}, Pulled: []string{}, Deleted: []string{}, Conflicts: []string{}}
	mf := readVaultManifest(repoDir)
	_, catalog := m.catalog(config)
	localByName := map[string]Skill{}
	for _, sk := range catalog {
		localByName[sk.Name] = sk
	}

	needPush := false
	updates := map[string]VaultSkillState{}
	newSources := []string{}
	deleteLocalNames := []string{}
	detachedGitSources := map[string]string{} // sourceID -> new shared path
	newBackups := []Backup{}

	for _, d := range diffs {
		if len(onlySkills) > 0 && !slices.Contains(onlySkills, d.Name) {
			continue
		}
		action := d.Status
		if action == "conflict" {
			if vault.Strategy == "lww" && len(onlySkills) == 0 {
				lT := parseVaultTime(d.LocalTime)
				rT := parseVaultTime(d.RemoteTime)
				if !rT.IsZero() && rT.After(lT) {
					action = "pull"
				} else {
					action = "push"
				}
			} else {
				summary.Conflicts = append(summary.Conflicts, d.Name)
				continue
			}
		}

		switch action {
		case "push":
			sk, ok := localByName[d.Name]
			if !ok {
				continue
			}
			dest := filepath.Join(repoDir, "skills", d.Name)
			if err := replaceDirAtomicFiltered(sk.Path, dest); err != nil {
				return summary, err
			}
			modTime := skillDirModTime(sk.Path).UTC()
			if modTime.IsZero() {
				modTime = time.Now().UTC()
			}
			ts := modTime.Format(time.RFC3339Nano)
			mf.Skills[d.Name] = vaultManifestEntry{Hash: d.LocalHash, UpdatedAt: ts, Machine: vault.MachineName}
			updates[d.Name] = VaultSkillState{BaseHash: d.LocalHash, UpdatedAt: ts, LastMachine: vault.MachineName}
			summary.Pushed = append(summary.Pushed, d.Name)
			needPush = true

		case "pull":
			src := filepath.Join(repoDir, "skills", d.Name)
			targetDest := m.sharedSkillPath(d.Name)
			if existingSk, exists := localByName[d.Name]; exists {
				// Respect in-place local path; detach git-link safely if needed
				if existingSrc, err := findByID(config.Sources, existingSk.SourceID, func(s Source) string { return s.ID }, "来源"); err == nil {
					if existingSrc.Storage == "git-link" {
						detachedGitSources[existingSrc.ID] = targetDest
					} else if existingSk.Path != "" {
						targetDest = existingSk.Path
					}
				}
			}
			// Always back up existing local copy before overwriting with remote version
			if _, statErr := os.Stat(targetDest); statErr == nil && d.LocalHash != "" && d.LocalHash != d.RemoteHash {
				if bk, bkErr := m.backupSkillDir(d.Name, targetDest); bkErr == nil {
					newBackups = append(newBackups, bk)
				}
			}
			if err := replaceDirAtomic(src, targetDest); err != nil {
				return summary, err
			}
			if rTime := parseVaultTime(d.RemoteTime); !rTime.IsZero() {
				setDirModTime(targetDest, rTime)
			}
			remoteTS := d.RemoteTime
			if remoteTS == "" {
				remoteTS = timestamp()
			}
			updates[d.Name] = VaultSkillState{BaseHash: d.RemoteHash, UpdatedAt: remoteTS, LastMachine: d.RemoteMachine}
			summary.Pulled = append(summary.Pulled, d.Name)
			if _, exists := localByName[d.Name]; !exists {
				newSources = append(newSources, targetDest)
			}

		case "delete-local":
			deleteLocalNames = append(deleteLocalNames, d.Name)
			updates[d.Name] = VaultSkillState{DeletedAt: d.RemoteTime, UpdatedAt: timestamp(), LastMachine: d.RemoteMachine}
		}
	}

	if needPush {
		if err := writeVaultManifest(repoDir, mf); err != nil {
			return summary, err
		}
		if _, err := m.gitVault(ctx, vault, repoDir, "add", "-A"); err != nil {
			return summary, err
		}
		if statusOut, _ := m.gitVault(ctx, vault, repoDir, "status", "--porcelain"); statusOut != "" {
			msg := fmt.Sprintf("sync(%s): %s", vault.MachineName, strings.Join(summary.Pushed, ", "))
			if _, err := m.gitVault(ctx, vault, repoDir, "commit", "-m", msg); err != nil {
				return summary, err
			}
			if _, err := m.gitVault(ctx, vault, repoDir, "push", "-u", "origin", vault.Branch); err != nil {
				return summary, err
			}
		}
	}

	// Register any newly pulled skills as local shared sources so they appear in Skills Library immediately
	for _, path := range newSources {
		_, _ = m.AddSource(ctx, SourceInput{Type: "local", Path: path})
	}

	// Apply remote delete tombstones locally (backing up before removal)
	for _, name := range deleteLocalNames {
		if delErr := m.removeLocalManagedSkill(name); delErr != nil {
			m.LogWarn("vault.sync", fmt.Sprintf("apply remote delete for %s failed: %v", name, delErr))
			continue
		}
		summary.Deleted = append(summary.Deleted, name)
	}

	err = m.store.update(func(cfg *Config, _ *transaction) error {
		if cfg.Vault == nil {
			return nil
		}
		if cfg.Vault.Tracked == nil {
			cfg.Vault.Tracked = map[string]VaultSkillState{}
		}
		for k, v := range updates {
			cfg.Vault.Tracked[k] = v
		}
		for i := range cfg.Sources {
			if newPath, ok := detachedGitSources[cfg.Sources[i].ID]; ok {
				dot := "."
				cfg.Sources[i].Type = "local"
				cfg.Sources[i].Path = newPath
				cfg.Sources[i].SharedPath = newPath
				cfg.Sources[i].SharedTarget = ""
				cfg.Sources[i].Storage = "shared"
				cfg.Sources[i].SkillPath = &dot
				cfg.Sources[i].Status = "local"
			}
		}
		cfg.Vault.LastSyncAt = timestamp()
		cfg.Backups = append(newBackups, cfg.Backups...)
		if len(summary.Pushed) > 0 || len(summary.Pulled) > 0 || len(summary.Deleted) > 0 {
			record(cfg, "vault.sync", fmt.Sprintf("多机同步完成：推送 %d 项，拉取 %d 项，移除 %d 项。", len(summary.Pushed), len(summary.Pulled), len(summary.Deleted)), nil)
		}
		return nil
	})
	if err != nil {
		return summary, err
	}

	// Automatically mount all managed skills into all enabled Agents
	if mounted, mountErr := m.ReconcileAutoMounts(); mountErr != nil {
		m.LogWarn("vault.sync", fmt.Sprintf("auto-mount after sync failed: %v", mountErr))
	} else {
		summary.Mounted = mounted
	}

	m.LogInfo("vault.sync", fmt.Sprintf("同步完成 (%dms): 推送=%d %v, 拉取=%d %v, 移除=%d %v, 冲突=%d %v, 自动挂载=%d",
		time.Since(start).Milliseconds(),
		len(summary.Pushed), summary.Pushed,
		len(summary.Pulled), summary.Pulled,
		len(summary.Deleted), summary.Deleted,
		len(summary.Conflicts), summary.Conflicts,
		summary.Mounted,
	))
	return summary, nil
}

// removeLocalManagedSkill backs up the managed skill directory, unlinks all Agent symlinks
// for that skill, removes the local managed directory, and deletes its Source entry.
func (m *Manager) removeLocalManagedSkill(skillName string) error {
	skillName = strings.TrimSpace(skillName)
	if skillName == "" {
		return problem("INVALID_INPUT", "技能名称不能为空。")
	}
	managedRoot, _ := canonicalPath(m.managedSkillsRoot())

	return m.store.update(func(cfg *Config, _ *transaction) error {
		matchedSourceIDs := map[string]bool{}
		var localDirs []string
		for _, src := range cfg.Sources {
			if src.SkillName == skillName || src.Name == skillName {
				matchedSourceIDs[src.ID] = true
				if src.SharedPath != "" {
					localDirs = append(localDirs, src.SharedPath)
				} else if src.Type == "local" && src.Path != "" {
					localDirs = append(localDirs, src.Path)
				}
			}
		}
		sharedPath := m.sharedSkillPath(skillName)
		if !slices.Contains(localDirs, sharedPath) {
			localDirs = append(localDirs, sharedPath)
		}

		// 1. Remove managed Agent symlinks & install records
		keptInstalls := make([]Install, 0, len(cfg.Installs))
		for _, ins := range cfg.Installs {
			if ins.Name != skillName && !matchedSourceIDs[ins.SourceID] {
				keptInstalls = append(keptInstalls, ins)
				continue
			}
			st, _ := installationStatus(ins)
			if st == "linked" || st == "broken" {
				_ = os.Remove(ins.Path)
			}
		}
		cfg.Installs = keptInstalls

		// 2. Back up and remove managed local directory (never delete non-managed external paths)
		backedUp := false
		for _, dir := range localDirs {
			info, lErr := lstat(dir)
			if lErr != nil || info == nil {
				continue
			}
			if !backedUp {
				if realDir, rErr := filepath.EvalSymlinks(dir); rErr == nil {
					if bk, bkErr := m.backupSkillDir(skillName, realDir); bkErr == nil {
						cfg.Backups = append([]Backup{bk}, cfg.Backups...)
						backedUp = true
					}
				}
			}
			if info.Mode()&os.ModeSymlink != 0 {
				_ = os.Remove(dir)
			} else if managedRoot != "" && inside(managedRoot, dir) && dir != managedRoot {
				_ = os.RemoveAll(dir)
			}
		}

		// 3. Remove Source entries and any cached git source repo
		keptSources := make([]Source, 0, len(cfg.Sources))
		for _, src := range cfg.Sources {
			if matchedSourceIDs[src.ID] {
				if src.Type == "git" {
					_ = os.RemoveAll(filepath.Join(m.store.Root, "sources", src.ID))
				}
				continue
			}
			keptSources = append(keptSources, src)
		}
		cfg.Sources = keptSources
		record(cfg, "skill.delete", "已删除托管技能「"+skillName+"」（本机旧副本已备份）。", map[string]any{"skill": skillName})
		return nil
	})
}

// DeleteManagedSkill deletes a managed skill locally (backing it up and removing all
// Agent symlinks) and, when deleteRemote is true and a Vault is configured, pushes a
// deletion tombstone to the remote repository so other machines remove and back it up
// on their next sync without resurrecting it.
func (m *Manager) DeleteManagedSkill(ctx context.Context, skillName string, deleteRemote bool) error {
	skillName = strings.TrimSpace(skillName)
	if skillName == "" {
		return problem("INVALID_INPUT", "技能名称不能为空。")
	}
	if err := m.removeLocalManagedSkill(skillName); err != nil {
		m.LogError("skill.delete", fmt.Sprintf("delete local skill=%s failed: %v", skillName, err))
		return err
	}

	cfg, err := m.store.Read()
	if err != nil {
		return err
	}
	if cfg.Vault == nil || !deleteRemote {
		m.LogInfo("skill.delete", fmt.Sprintf("deleted skill=%s locally (deleteRemote=%v)", skillName, deleteRemote))
		return nil
	}

	vault := *cfg.Vault
	repoDir, err := m.ensureVaultRepo(ctx, vault)
	if err != nil {
		return err
	}
	hasRemote, err := m.fetchVaultRemote(ctx, vault, repoDir)
	if err != nil {
		return err
	}
	if hasRemote {
		_, _ = m.gitVault(ctx, vault, repoDir, "checkout", "-B", vault.Branch, "origin/"+vault.Branch)
	} else {
		_, _ = m.gitVault(ctx, vault, repoDir, "checkout", "-B", vault.Branch)
	}

	mf := readVaultManifest(repoDir)
	_ = os.RemoveAll(filepath.Join(repoDir, "skills", skillName))
	now := timestamp()
	mf.Skills[skillName] = vaultManifestEntry{
		Deleted:   true,
		DeletedAt: now,
		Machine:   vault.MachineName,
	}
	if err := writeVaultManifest(repoDir, mf); err != nil {
		return err
	}
	if _, err := m.gitVault(ctx, vault, repoDir, "add", "-A"); err != nil {
		return err
	}
	if statusOut, _ := m.gitVault(ctx, vault, repoDir, "status", "--porcelain"); statusOut != "" {
		msg := fmt.Sprintf("delete(%s): %s", vault.MachineName, skillName)
		if _, err := m.gitVault(ctx, vault, repoDir, "commit", "-m", msg); err != nil {
			return err
		}
		if _, err := m.gitVault(ctx, vault, repoDir, "push", "-u", "origin", vault.Branch); err != nil {
			return err
		}
	}

	err = m.store.update(func(c *Config, _ *transaction) error {
		if c.Vault == nil {
			return nil
		}
		if c.Vault.Tracked == nil {
			c.Vault.Tracked = map[string]VaultSkillState{}
		}
		c.Vault.Tracked[skillName] = VaultSkillState{DeletedAt: now, UpdatedAt: now, LastMachine: vault.MachineName}
		c.Vault.LastSyncAt = now
		record(c, "vault.delete", "已从个人托管仓库同步删除技能「"+skillName+"」（其他设备下次同步将备份后移除）。", map[string]any{"skill": skillName})
		return nil
	})
	if err != nil {
		return err
	}
	m.LogInfo("skill.delete", fmt.Sprintf("deleted skill=%s locally and pushed tombstone to remote vault", skillName))
	return nil
}

// ResolveVaultConflict resolves a two-way skill conflict ("local", "remote", or "both"),
// always creating a restorable backup before overwriting either side.
func (m *Manager) ResolveVaultConflict(ctx context.Context, skillName, choice string) error {
	diffs, err := m.VaultStatus(ctx)
	if err != nil {
		return err
	}
	var target *VaultSkillDiff
	for i := range diffs {
		if diffs[i].Name == skillName {
			target = &diffs[i]
			break
		}
	}
	if target == nil {
		return problem("NOT_FOUND", "未找到技能："+skillName)
	}
	config, err := m.store.Read()
	if err != nil || config.Vault == nil {
		return problem("VAULT_NOT_CONFIGURED", "尚未配置个人托管仓库。")
	}
	vault := *config.Vault
	repoDir, err := m.ensureVaultRepo(ctx, vault)
	if err != nil {
		return err
	}
	_, _ = m.gitVault(ctx, vault, repoDir, "checkout", "-B", vault.Branch, "origin/"+vault.Branch)
	mf := readVaultManifest(repoDir)
	sharedDest := m.sharedSkillPath(skillName)
	localDest := sharedDest
	var detachGitSourceID string
	if snap, snapErr := m.Snapshot(); snapErr == nil {
		for _, sk := range snap.Skills {
			if sk.Name == skillName {
				if existingSrc, err := findByID(config.Sources, sk.SourceID, func(s Source) string { return s.ID }, "来源"); err == nil {
					if existingSrc.Storage == "git-link" {
						detachGitSourceID = existingSrc.ID
						localDest = sharedDest
					} else if sk.Path != "" {
						localDest = sk.Path
					}
				}
				break
			}
		}
	}

	var createdBackup *Backup
	switch choice {
	case "local":
		// Backup remote version first
		remoteSrc := filepath.Join(repoDir, "skills", skillName)
		if bk, err := m.backupSkillDir(skillName+"-remote", remoteSrc); err == nil {
			createdBackup = &bk
		}
		if err := replaceDirAtomic(localDest, remoteSrc); err != nil {
			return err
		}
		now := timestamp()
		mf.Skills[skillName] = vaultManifestEntry{Hash: target.LocalHash, UpdatedAt: now, Machine: vault.MachineName}
		if err := writeVaultManifest(repoDir, mf); err != nil {
			return err
		}
		_, _ = m.gitVault(ctx, vault, repoDir, "add", "-A")
		_, _ = m.gitVault(ctx, vault, repoDir, "commit", "-m", fmt.Sprintf("resolve(%s): keep local %s", vault.MachineName, skillName))
		if _, err := m.gitVault(ctx, vault, repoDir, "push", "-u", "origin", vault.Branch); err != nil {
			return err
		}
		return m.store.update(func(cfg *Config, _ *transaction) error {
			if cfg.Vault.Tracked == nil {
				cfg.Vault.Tracked = map[string]VaultSkillState{}
			}
			cfg.Vault.Tracked[skillName] = VaultSkillState{BaseHash: target.LocalHash, UpdatedAt: now, LastMachine: vault.MachineName}
			if createdBackup != nil {
				cfg.Backups = append([]Backup{*createdBackup}, cfg.Backups...)
			}
			record(cfg, "vault.resolve", "冲突解决：保留本机「"+skillName+"」并推送到托管仓库（远端旧版已备份）。", nil)
			return nil
		})

	case "remote":
		// Backup local version first
		if bk, err := m.backupSkillDir(skillName, localDest); err == nil {
			createdBackup = &bk
		}
		remoteSrc := filepath.Join(repoDir, "skills", skillName)
		if err := replaceDirAtomic(remoteSrc, localDest); err != nil {
			return err
		}
		now := timestamp()
		return m.store.update(func(cfg *Config, _ *transaction) error {
			if cfg.Vault.Tracked == nil {
				cfg.Vault.Tracked = map[string]VaultSkillState{}
			}
			cfg.Vault.Tracked[skillName] = VaultSkillState{BaseHash: target.RemoteHash, UpdatedAt: now, LastMachine: target.RemoteMachine}
			if detachGitSourceID != "" {
				for i := range cfg.Sources {
					if cfg.Sources[i].ID == detachGitSourceID {
						dot := "."
						cfg.Sources[i].Type = "local"
						cfg.Sources[i].Path = localDest
						cfg.Sources[i].SharedPath = localDest
						cfg.Sources[i].SharedTarget = ""
						cfg.Sources[i].Storage = "shared"
						cfg.Sources[i].SkillPath = &dot
						cfg.Sources[i].Status = "local"
					}
				}
			}
			if createdBackup != nil {
				cfg.Backups = append([]Backup{*createdBackup}, cfg.Backups...)
			}
			record(cfg, "vault.resolve", "冲突解决：采用远端「"+skillName+"」更新本机（本机旧版已备份）。", nil)
			return nil
		})

	case "both":
		// Save local copy under <name>-local and pull remote into <name>
		copyName := skillName + "-local"
		copyDest := m.sharedSkillPath(copyName)
		if err := replaceDirAtomic(localDest, copyDest); err != nil {
			return err
		}
		_, _ = m.AddSource(ctx, SourceInput{Type: "local", Path: copyDest})
		return m.ResolveVaultConflict(ctx, skillName, "remote")

	default:
		return problem("INVALID_INPUT", "无效的冲突解决选项。")
	}
}

// ScanLocalSkillGroups discovers skills across all configured Code Agents and groups
// same-name skills together with content hashes, modification timestamps, and SKILL.md
// content so the UI can compare versions and unify duplicates with symlinks.
func (m *Manager) ScanLocalSkillGroups() ([]LocalSkillGroup, error) {
	discoveries, err := m.Discover()
	if err != nil {
		return nil, err
	}
	sharedRoot, _ := canonicalPath(m.managedSkillsRoot())
	byName := map[string]*LocalSkillGroup{}
	order := []string{}

	for _, d := range discoveries {
		for _, sk := range d.Skills {
			info, _ := os.Lstat(sk.Path)
			isLink := info != nil && info.Mode()&os.ModeSymlink != 0
			realPath := sk.Path
			if resolved, rErr := filepath.EvalSymlinks(sk.Path); rErr == nil && resolved != "" {
				realPath = resolved
			}
			hash, _ := hashSkillDir(realPath)
			modTime := skillDirModTime(realPath)
			modStr := ""
			var modUnix int64
			if !modTime.IsZero() {
				modStr = modTime.Local().Format("2006-01-02 15:04:05")
				modUnix = modTime.Unix()
			}
			content := ""
			if raw, rErr := os.ReadFile(filepath.Join(realPath, "SKILL.md")); rErr == nil {
				content = string(raw)
			}
			cp := LocalSkillCopy{
				AgentID:      d.AgentID,
				AgentName:    d.AgentName,
				Path:         sk.Path,
				RealPath:     realPath,
				Hash:         hash,
				ModifiedAt:   modStr,
				ModifiedUnix: modUnix,
				IsSymlink:    isLink,
				Content:      content,
				Description:  sk.Description,
			}
			grp, ok := byName[sk.Name]
			if !ok {
				grp = &LocalSkillGroup{Name: sk.Name}
				byName[sk.Name] = grp
				order = append(order, sk.Name)
			}
			grp.Copies = append(grp.Copies, cp)
		}
	}

	sort.Strings(order)
	groups := make([]LocalSkillGroup, 0, len(order))
	for _, name := range order {
		grp := byName[name]
		// Sort copies: newest ModifiedUnix first; tie-break non-symlink & sharedRoot first
		sort.SliceStable(grp.Copies, func(i, j int) bool {
			a, b := grp.Copies[i], grp.Copies[j]
			if a.ModifiedUnix != b.ModifiedUnix {
				return a.ModifiedUnix > b.ModifiedUnix
			}
			aShared := sharedRoot != "" && inside(sharedRoot, a.RealPath)
			bShared := sharedRoot != "" && inside(sharedRoot, b.RealPath)
			if aShared != bShared {
				return aShared
			}
			if a.IsSymlink != b.IsSymlink {
				return !a.IsSymlink
			}
			return a.AgentName < b.AgentName
		})

		realPaths := map[string]bool{}
		hashes := map[string]bool{}
		seenAgent := map[string]bool{}
		for _, cp := range grp.Copies {
			realPaths[cp.RealPath] = true
			if cp.Hash != "" {
				hashes[cp.Hash] = true
			}
			if !seenAgent[cp.AgentID] {
				seenAgent[cp.AgentID] = true
				grp.AgentIDs = append(grp.AgentIDs, cp.AgentID)
				grp.AgentNames = append(grp.AgentNames, cp.AgentName)
			}
		}
		grp.DistinctCopies = len(realPaths)
		grp.HasDiff = len(hashes) > 1
		grp.AllSameHash = grp.DistinctCopies > 1 && len(hashes) <= 1
		if len(grp.Copies) > 0 {
			grp.LatestPath = grp.Copies[0].Path
		}
		groups = append(groups, *grp)
	}
	return groups, nil
}

func skillDirModTime(dir string) time.Time {
	var latest time.Time
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if p != dir && shouldIgnoreSkillEntry(name, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if info, sErr := d.Info(); sErr == nil {
			if info.ModTime().After(latest) {
				latest = info.ModTime()
			}
		}
		return nil
	})
	if latest.IsZero() {
		if info, err := os.Stat(dir); err == nil {
			latest = info.ModTime()
		}
	}
	return latest
}

// AdoptLocalSkillPlans canonicalizes each planned skill into the shared skills directory
// using its chosen (default latest) copy, registers it as a managed local source, and
// replaces all associated Code Agent copies with managed symlinks (backing up replaced copies).
func (m *Manager) AdoptLocalSkillPlans(ctx context.Context, plans []EnrollSkillPlan) ([]string, int, error) {
	if len(plans) == 0 {
		return nil, 0, problem("INVALID_INPUT", "请至少选择一个技能。")
	}
	adoptedNames := []string{}
	linkedTotal := 0
	var sharedBackups []Backup

	for _, p := range plans {
		name := strings.TrimSpace(p.Name)
		primary := strings.TrimSpace(p.PrimaryPath)
		if name == "" && primary != "" {
			name = filepath.Base(primary)
		}
		if name == "" {
			continue
		}
		if primary != "" {
			expanded, err := expandPath(primary, m.store.Home)
			if err != nil {
				return nil, linkedTotal, err
			}
			realPrimary, err := filepath.EvalSymlinks(expanded)
			if err != nil {
				return nil, linkedTotal, fmt.Errorf("无法读取技能目录 %s：%w", expanded, err)
			}
			sharedDest := m.sharedSkillPath(name)
			realShared, sharedErr := filepath.EvalSymlinks(sharedDest)

			// 1. Copy chosen/latest version into canonical managed skills root (~/.fast-skills/skills/<name>)
			if sharedErr != nil || realShared != realPrimary {
				if stInfo, lErr := os.Lstat(sharedDest); lErr == nil && stInfo != nil {
					if stInfo.Mode()&os.ModeSymlink == 0 {
						if bk, bkErr := m.backupSkillDir(name, sharedDest); bkErr == nil {
							sharedBackups = append(sharedBackups, bk)
						}
					}
				}
				if err := replaceDirAtomic(realPrimary, sharedDest); err != nil {
					return nil, linkedTotal, err
				}
			}

			// 2. Ensure sharedDest is registered as a managed local Source
			snap, err := m.Snapshot()
			if err != nil {
				return nil, linkedTotal, err
			}
			var skillID string
			var existingPath string
			var existingSrcID string
			for _, sk := range snap.Skills {
				if sk.Name == name {
					skillID = sk.ID
					existingPath = sk.Path
					existingSrcID = sk.SourceID
					break
				}
			}
			if skillID == "" {
				if _, err := m.AddSource(ctx, SourceInput{Type: "local", Path: sharedDest}); err != nil && ErrorCode(err) != "SOURCE_EXISTS" {
					return nil, linkedTotal, err
				}
				if snap2, err := m.Snapshot(); err == nil {
					for _, sk := range snap2.Skills {
						if sk.Name == name {
							skillID = sk.ID
							existingPath = sk.Path
							existingSrcID = sk.SourceID
							break
						}
					}
				}
			} else if existingPath != sharedDest && existingSrcID != "" {
				// Canonicalize an existing in-place source so its agent directory can be safely symlinked
				_ = m.store.update(func(cfg *Config, _ *transaction) error {
					for i := range cfg.Sources {
						if cfg.Sources[i].ID == existingSrcID {
							dot := "."
							cfg.Sources[i].Type = "local"
							cfg.Sources[i].Path = sharedDest
							cfg.Sources[i].SharedPath = sharedDest
							cfg.Sources[i].SharedTarget = ""
							cfg.Sources[i].Storage = "existing"
							cfg.Sources[i].SkillPath = &dot
							cfg.Sources[i].Status = "local"
						}
					}
					return nil
				})
			}

			// 3. Unify all associated Code Agent directories via managed symlinks (backing up old copies)
			if skillID != "" && len(p.AgentIDs) > 0 {
				uniqAgents := []string{}
				seen := map[string]bool{}
				for _, aid := range p.AgentIDs {
					if aid != "" && !seen[aid] {
						seen[aid] = true
						uniqAgents = append(uniqAgents, aid)
					}
				}
				if previews, pErr := m.PreviewInstall([]string{skillID}, uniqAgents); pErr == nil {
					installable := []string{}
					for _, pr := range previews {
						if pr.Action != "managed-conflict" {
							installable = append(installable, pr.AgentID)
						}
					}
					if len(installable) > 0 {
						if installed, iErr := m.Install([]string{skillID}, installable, true); iErr == nil {
							linkedTotal += len(installed)
						}
					}
				}
			}
		}
		adoptedNames = append(adoptedNames, name)
	}

	if len(sharedBackups) > 0 {
		_ = m.store.update(func(cfg *Config, _ *transaction) error {
			cfg.Backups = append(sharedBackups, cfg.Backups...)
			return nil
		})
	}
	if autoMounted, _ := m.ReconcileAutoMounts(); autoMounted > 0 {
		linkedTotal += autoMounted
	}
	return adoptedNames, linkedTotal, nil
}

// EnrollSkillPlansToVault adopts the planned local skills (using each skill's chosen/latest
// copy and unifying all associated Code Agent directories via symlinks) and pushes them to the vault.
func (m *Manager) EnrollSkillPlansToVault(ctx context.Context, plans []EnrollSkillPlan) (VaultSyncSummary, error) {
	names, _, err := m.AdoptLocalSkillPlans(ctx, plans)
	if err != nil {
		return VaultSyncSummary{}, err
	}
	if len(names) == 0 {
		return VaultSyncSummary{}, problem("INVALID_INPUT", "请至少选择一个技能纳入托管。")
	}
	if err := m.store.update(func(cfg *Config, _ *transaction) error {
		if cfg.Vault == nil {
			return problem("VAULT_NOT_CONFIGURED", "请先配置个人托管仓库。")
		}
		if cfg.Vault.Tracked == nil {
			cfg.Vault.Tracked = map[string]VaultSkillState{}
		}
		for _, n := range names {
			if _, ok := cfg.Vault.Tracked[n]; !ok {
				cfg.Vault.Tracked[n] = VaultSkillState{BaseHash: "", UpdatedAt: timestamp(), LastMachine: cfg.Vault.MachineName}
			}
		}
		return nil
	}); err != nil {
		return VaultSyncSummary{}, err
	}
	return m.VaultSync(ctx, names)
}

// EnrollSkillsToVault adds selected local skill directories or managed skill names
// into the personal vault and pushes them cleanly.
func (m *Manager) EnrollSkillsToVault(ctx context.Context, skillPaths []string) (VaultSyncSummary, error) {
	if len(skillPaths) == 0 {
		return VaultSyncSummary{}, problem("INVALID_INPUT", "请至少选择一个技能纳入托管。")
	}
	plans := make([]EnrollSkillPlan, 0, len(skillPaths))
	for _, p := range skillPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if filepath.IsAbs(p) || strings.HasPrefix(p, "~") {
			plans = append(plans, EnrollSkillPlan{Name: filepath.Base(p), PrimaryPath: p})
		} else {
			plans = append(plans, EnrollSkillPlan{Name: p})
		}
	}
	return m.EnrollSkillPlansToVault(ctx, plans)
}

func copyDir(src, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return copySkill(context.Background(), src, dest)
}

// replaceDirAtomic stages src into a sibling temp directory before removing dest,
// so a failed copy never leaves the user with an empty/deleted skill directory.
func replaceDirAtomic(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".fast-skills-stage-*")
	if err != nil {
		return err
	}
	if err := copySkill(context.Background(), src, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return nil
}

// replaceDirAtomicFiltered stages src into dest while skipping transient build/cache
// entries (node_modules, __pycache__, .DS_Store, *.pyc, etc.) for clean Vault commits.
func replaceDirAtomicFiltered(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".fast-skills-stage-*")
	if err != nil {
		return err
	}
	if err := copySkill(context.Background(), src, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	// Strip ignored cache dirs/files from the staged copy before publishing to Vault repo
	_ = filepath.WalkDir(tmp, func(p string, d os.DirEntry, wErr error) error {
		if wErr != nil || p == tmp {
			return nil
		}
		if shouldIgnoreSkillEntry(d.Name(), d.IsDir()) {
			_ = os.RemoveAll(p)
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	if err := os.RemoveAll(dest); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return nil
}

func (m *Manager) backupSkillDir(name, srcDir string) (Backup, error) {
	id := rand.Text()
	backupRoot := filepath.Join(m.store.Root, "vault-backups", id)
	if err := copyDir(srcDir, backupRoot); err != nil {
		return Backup{}, err
	}
	return Backup{
		ID:           id,
		Path:         backupRoot,
		OriginalPath: srcDir,
		AgentID:      "vault",
		Name:         name,
		CreatedAt:    timestamp(),
	}, nil
}
