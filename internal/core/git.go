package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var shorthandRemote = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+$`)
var sshRemote = regexp.MustCompile(`^[a-zA-Z0-9_.-]+@[a-zA-Z0-9_.-]+:[^\s]+$`)

func NormalizeRemote(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\r\n\x00") {
		return "", problem("INVALID_INPUT", "请输入 Git 仓库地址。")
	}
	if shorthandRemote.MatchString(value) {
		value = "https://github.com/" + value + ".git"
	}
	if strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "ssh://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Host == "" {
			return "", problem("INVALID_INPUT", "Git 仓库地址无效。")
		}
		if parsed.RawQuery != "" || parsed.Fragment != "" {
			return "", problem("INVALID_INPUT", "仓库地址不能包含凭据、查询参数或片段。")
		}
		if parsed.User != nil {
			_, password := parsed.User.Password()
			if parsed.Scheme != "ssh" || password {
				return "", problem("INVALID_INPUT", "仓库地址不能包含密码或 token，请使用本机 Git 凭据管理器或 SSH。")
			}
		}
		if parsed.Hostname() == "github.com" && (strings.Contains(parsed.Path, "/tree/") || strings.Contains(parsed.Path, "/blob/")) {
			return "", problem("INVALID_INPUT", "请使用仓库地址，分支和技能路径分别填写。")
		}
		return value, nil
	}
	if sshRemote.MatchString(value) || filepath.IsAbs(value) {
		return value, nil
	}
	return "", problem("INVALID_INPUT", "支持 HTTPS / SSH 仓库、owner/repo 或本地 Git 仓库的绝对路径。")
}

// Git commands use argv, never a shell. Stderr is intentionally not surfaced:
// remote URLs and credential helpers can contain credentials.
func git(ctx context.Context, directory string, args ...string) (string, error) {
	run := func(forceHTTP11 bool) (string, string, error) {
		c, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		flags := []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}
		if forceHTTP11 {
			flags = append(flags, "-c", "http.version=HTTP/1.1")
		}
		if directory != "" {
			flags = append(flags, "-C", directory)
		}
		flags = append(flags, args...)
		command := exec.CommandContext(c, "git", flags...)
		command.WaitDelay = 2 * time.Second
		command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT=0")
		var output, stderr bytes.Buffer
		command.Stdout = &output
		command.Stderr = &stderr
		err := command.Run()
		return strings.TrimSpace(output.String()), strings.TrimSpace(stderr.String()), err
	}

	// Apple Git links LibreSSL which frequently hits transient SSL_ERROR_SYSCALL
	// over HTTP/2 or TUN/proxy paths. Force HTTP/1.1 on macOS and retry transient TLS resets.
	forceHTTP11 := runtime.GOOS == "darwin"
	var out, errText string
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", problem("GIT_ERROR", "Git 操作已取消或超时。")
			case <-time.After(time.Duration(attempt) * 400 * time.Millisecond):
			}
		}
		out, errText, err = run(forceHTTP11 || attempt > 0)
		if err == nil {
			return out, nil
		}
		if errors.Is(err, exec.ErrNotFound) || ctx.Err() != nil || !isTransientGitNetError(errText) {
			break
		}
	}
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", problem("GIT_UNAVAILABLE", "未找到 Git，请先安装 Git 或检查桌面应用的 PATH。")
		}
		if ctx.Err() != nil {
			return "", problem("GIT_ERROR", "Git 操作已取消或超时。")
		}
		return "", problem("GIT_ERROR", fmt.Sprintf("Git %s 失败，请检查仓库、分支、网络和本机 Git 认证配置。", args[0]))
	}
	return out, nil
}

func isGitHTTP2SSLError(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "ssl_error_syscall") ||
		strings.Contains(lower, "libressl") ||
		strings.Contains(lower, "http/2") ||
		strings.Contains(lower, "framing layer")
}

func isTransientGitNetError(stderr string) bool {
	lower := strings.ToLower(stderr)
	return isGitHTTP2SSLError(stderr) ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "recv failure") ||
		strings.Contains(lower, "unexpected eof") ||
		strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "tls") ||
		strings.Contains(lower, "gnutls") ||
		strings.Contains(lower, "early eof") ||
		strings.Contains(lower, "empty reply from server")
}

func validateBranch(ctx context.Context, branch string) error {
	if strings.TrimSpace(branch) == "" || strings.HasPrefix(branch, "-") {
		return problem("INVALID_INPUT", "请输入有效的 Git 分支名称。")
	}
	_, err := git(ctx, "", "check-ref-format", "--branch", branch)
	return err
}
