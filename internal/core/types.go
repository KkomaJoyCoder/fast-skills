package core

import (
	"errors"
	"fmt"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func (e *Error) Error() string           { return e.Message }
func problem(code, message string) error { return &Error{Code: code, Message: message} }
func ErrorCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "IO_ERROR"
}

type Agent struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	AutoMount    *bool  `json:"autoMount,omitempty"`
	Exists       bool   `json:"exists,omitempty"`
	Detected     bool   `json:"detected,omitempty"`
	InstallCount int    `json:"installCount,omitempty"`
}

// AutoMountEnabled reports whether managed skills should automatically be symlinked
// into this agent directory. Detected agents default to enabled unless explicitly toggled off.
func (a Agent) AutoMountEnabled() bool {
	if a.AutoMount != nil {
		return *a.AutoMount
	}
	return a.Detected
}

type Source struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Type           string   `json:"type"`
	Path           string   `json:"path,omitempty"`
	URL            string   `json:"url,omitempty"`
	Branch         string   `json:"branch,omitempty"`
	SkillPath      *string  `json:"skillPath,omitempty"`
	SkillName      string   `json:"skillName,omitempty"`
	OriginPath     string   `json:"originPath,omitempty"`
	SharedPath     string   `json:"sharedPath,omitempty"`
	SharedTarget   string   `json:"sharedTarget,omitempty"`
	Storage        string   `json:"storage,omitempty"`
	Revision       string   `json:"revision,omitempty"`
	RemoteRevision string   `json:"remoteRevision,omitempty"`
	Status         string   `json:"status"`
	AutoUpdate     bool     `json:"autoUpdate"`
	Pinned         bool     `json:"pinned"`
	Error          string   `json:"error,omitempty"`
	CreatedAt      string   `json:"createdAt"`
	CheckedAt      string   `json:"checkedAt,omitempty"`
	UpdatedAt      string   `json:"updatedAt,omitempty"`
	SkillCount     int      `json:"skillCount,omitempty"`
	Available      bool     `json:"available,omitempty"`
	Warnings       []string `json:"warnings,omitempty"`
}

type Skill struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
	SourceID     string `json:"sourceId,omitempty"`
	SourceName   string `json:"sourceName,omitempty"`
	SourceType   string `json:"sourceType,omitempty"`
}

type Install struct {
	ID          string `json:"id"`
	SkillID     string `json:"skillId"`
	SourceID    string `json:"sourceId"`
	Name        string `json:"name"`
	AgentID     string `json:"agentId"`
	Path        string `json:"path"`
	Target      string `json:"target"`
	Kind        string `json:"kind"`
	BackupID    string `json:"backupId,omitempty"`
	InstalledAt string `json:"installedAt"`
	Status      string `json:"status,omitempty"`
}

type Backup struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	OriginalPath string `json:"originalPath"`
	AgentID      string `json:"agentId"`
	Name         string `json:"name"`
	CreatedAt    string `json:"createdAt"`
}

type Event struct {
	ID      string         `json:"id"`
	Action  string         `json:"action"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
	Time    string         `json:"time"`
}

type Settings struct {
	IntervalMinutes int  `json:"intervalMinutes"`
	KeepRunning     bool `json:"keepRunning"`
}

type Config struct {
	Version         int          `json:"version"`
	Agents          []Agent      `json:"agents"`
	DismissedAgents []string     `json:"dismissedAgents,omitempty"`
	Sources         []Source     `json:"sources"`
	Installs        []Install    `json:"installs"`
	Backups         []Backup     `json:"backups"`
	Events          []Event      `json:"events"`
	Settings        Settings     `json:"settings"`
	Vault           *VaultConfig `json:"vault,omitempty"`
}

type VaultConfig struct {
	Provider    string                     `json:"provider"`
	Host        string                     `json:"host"`
	Owner       string                     `json:"owner"`
	Repo        string                     `json:"repo"`
	RemoteURL   string                     `json:"remoteUrl"`
	Branch      string                     `json:"branch"`
	AuthMethod  string                     `json:"authMethod"` // ssh | token | https-credential
	TokenUser   string                     `json:"tokenUser,omitempty"`
	SSHKeyPath  string                     `json:"sshKeyPath,omitempty"`
	SSHPort     string                     `json:"sshPort,omitempty"`
	Strategy    string                     `json:"strategy"`
	MachineName string                     `json:"machineName,omitempty"`
	LastSyncAt  string                     `json:"lastSyncAt,omitempty"`
	Tracked     map[string]VaultSkillState `json:"tracked,omitempty"`
}

type VaultSkillState struct {
	BaseHash    string `json:"baseHash"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
	LastMachine string `json:"lastMachine,omitempty"`
	DeletedAt   string `json:"deletedAt,omitempty"`
}

type SSHStatus struct {
	OK            bool     `json:"ok"`
	SSHOK         bool     `json:"sshOk"`
	HTTPSCredOK   bool     `json:"httpsCredOk"`
	HTTPSUser     string   `json:"httpsUser,omitempty"`
	PlatformInfo  string   `json:"platformInfo,omitempty"`
	Host          string   `json:"host"`
	SSHPort       string   `json:"sshPort,omitempty"`
	Account       string   `json:"account,omitempty"`
	KeyPath       string   `json:"keyPath,omitempty"`
	Fingerprint   string   `json:"fingerprint,omitempty"`
	PublicKey     string   `json:"publicKey,omitempty"`
	AvailableKeys []string `json:"availableKeys,omitempty"`
	Detail        string   `json:"detail"`
	RawSSHOutput  string   `json:"rawSshOutput,omitempty"`
}

type RemoteRepo struct {
	FullName      string `json:"fullName"`
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	CloneURL      string `json:"cloneUrl"`
	SSHURL        string `json:"sshUrl"`
	Private       bool   `json:"private"`
	Description   string `json:"description,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
}

type CreateRepoInput struct {
	Provider    string `json:"provider"`
	Host        string `json:"host"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
}

type VaultSkillDiff struct {
	Name          string `json:"name"`
	Status        string `json:"status"` // synced | push | pull | delete-local | conflict
	LocalHash     string `json:"localHash,omitempty"`
	RemoteHash    string `json:"remoteHash,omitempty"`
	BaseHash      string `json:"baseHash,omitempty"`
	LocalTime     string `json:"localTime,omitempty"`
	RemoteTime    string `json:"remoteTime,omitempty"`
	RemoteMachine string `json:"remoteMachine,omitempty"`
	LocalContent  string `json:"localContent,omitempty"`
	RemoteContent string `json:"remoteContent,omitempty"`
	Description   string `json:"description,omitempty"`
}

type VaultSyncSummary struct {
	Pushed    []string `json:"pushed"`
	Pulled    []string `json:"pulled"`
	Deleted   []string `json:"deleted,omitempty"`
	Conflicts []string `json:"conflicts"`
	Mounted   int      `json:"mounted,omitempty"`
}

type ParsedInput struct {
	Kind        string `json:"kind"` // local | git | github-tree | npx-skills | npm | raw-url
	Label       string `json:"label"`
	Raw         string `json:"raw"`
	RepoURL     string `json:"repoUrl,omitempty"`
	Branch      string `json:"branch,omitempty"`
	SkillPath   string `json:"skillPath,omitempty"`
	PackageName string `json:"packageName,omitempty"`
	RawURL      string `json:"rawUrl,omitempty"`
	LocalPath   string `json:"localPath,omitempty"`
	Hint        string `json:"hint,omitempty"`
}

type State struct {
	Config
	Skills          []Skill `json:"skills"`
	UnmanagedSkills []Skill `json:"unmanagedSkills,omitempty"`
	Root            string  `json:"root"`
	SharedRoot      string  `json:"sharedRoot"`
}

type SourceInput struct {
	Type       string  `json:"type"`
	Path       string  `json:"path,omitempty"`
	URL        string  `json:"url,omitempty"`
	Branch     string  `json:"branch,omitempty"`
	Name       string  `json:"name,omitempty"`
	SkillPath  *string `json:"skillPath,omitempty"`
	AutoUpdate bool    `json:"autoUpdate"`
	InPlace    bool    `json:"inPlace"`
}

type ScanResult struct {
	Skills   []Skill  `json:"skills"`
	Warnings []string `json:"warnings"`
	Branch   string   `json:"branch,omitempty"`
}

type Discovery struct {
	AgentID   string   `json:"agentId"`
	AgentName string   `json:"agentName"`
	Path      string   `json:"path"`
	Count     int      `json:"count"`
	Skills    []Skill  `json:"skills"`
	Warnings  []string `json:"warnings"`
	Exists    bool     `json:"exists"`
}

// LocalSkillCopy represents one copy of a discovered skill inside a specific Code Agent directory.
type LocalSkillCopy struct {
	AgentID      string `json:"agentId"`
	AgentName    string `json:"agentName"`
	Path         string `json:"path"`
	RealPath     string `json:"realPath"`
	Hash         string `json:"hash"`
	ModifiedAt   string `json:"modifiedAt"`
	ModifiedUnix int64  `json:"modifiedUnix"`
	IsSymlink    bool   `json:"isSymlink"`
	Content      string `json:"content"`
	Description  string `json:"description"`
}

// LocalSkillGroup groups all discovered copies sharing the same skill name across Code Agents.
type LocalSkillGroup struct {
	Name           string           `json:"name"`
	Copies         []LocalSkillCopy `json:"copies"`
	AgentIDs       []string         `json:"agentIds"`
	AgentNames     []string         `json:"agentNames"`
	DistinctCopies int              `json:"distinctCopies"`
	HasDiff        bool             `json:"hasDiff"`
	AllSameHash    bool             `json:"allSameHash"`
	LatestPath     string           `json:"latestPath"`
}

// EnrollSkillPlan describes a local skill group to adopt (using PrimaryPath) and symlink across AgentIDs.
type EnrollSkillPlan struct {
	Name        string   `json:"name"`
	PrimaryPath string   `json:"primaryPath"`
	AgentIDs    []string `json:"agentIds"`
}

type Plan struct {
	SkillID   string `json:"skillId"`
	SourceID  string `json:"sourceId"`
	Name      string `json:"name"`
	AgentID   string `json:"agentId"`
	AgentName string `json:"agentName"`
	Path      string `json:"path"`
	Target    string `json:"target"`
	Action    string `json:"action"`
}

type SyncOptions struct {
	SourceIDs []string
	Apply     bool
	Automatic bool
}

type SyncResult struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	Code   string `json:"code,omitempty"`
}

func validateIDs(values []string, label string) ([]string, error) {
	if len(values) == 0 || len(values) > 1000 {
		return nil, problem("INVALID_INPUT", "请至少选择一个"+label+"（最多 1000 项）。")
	}
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if value == "" {
			return nil, problem("INVALID_INPUT", "无效的"+label+" ID。")
		}
		if !seen[value] {
			result = append(result, value)
			seen[value] = true
		}
	}
	return result, nil
}

func findByID[T any](items []T, id string, key func(T) string, label string) (T, error) {
	for _, item := range items {
		if key(item) == id {
			return item, nil
		}
	}
	var zero T
	return zero, problem("NOT_FOUND", fmt.Sprintf("%s不存在：%s", label, id))
}
