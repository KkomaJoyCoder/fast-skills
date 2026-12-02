package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"fastskills/internal/core"
)

const Help = `Fast Skills 0.3.0 · 一份技能，连接所有 Agent

  fast-skills list
  fast-skills source list
  fast-skills source inspect <目录或 Git 地址> [--git] [--branch 分支]
  fast-skills source add <目录或 Git 地址> [--skill 相对路径]
      [--git] [--branch 分支] [--name 名称] [--auto-update] [--in-place]
  fast-skills source set <来源ID> [--auto-update | --no-auto-update] [--pin | --unpin]
  fast-skills source remove <来源ID>
  fast-skills agent list
  fast-skills agent scan
  fast-skills agent add --name 名称 --path 目录
  fast-skills agent set <AgentID> --name 名称 --path 目录
  fast-skills agent remove <AgentID>
  fast-skills discover
  fast-skills preview <技能ID...> --agent claude,qoder
  fast-skills install <技能ID...> --agent claude,qoder [--adopt]
  fast-skills uninstall <安装记录ID...>
  fast-skills check [来源ID]
  fast-skills update [来源ID]
  fast-skills sync
  fast-skills host [目录...]
  fast-skills watch [--interval 分钟]
  fast-skills backup list
  fast-skills backup restore <备份ID>

全局选项：--home 数据目录（或 FAST_SKILLS_HOME）、--json、--help / -h
默认数据目录 ~/.fast-skills，托管技能目录 ~/.fast-skills/skills。
桌面界面直接打开 Fast Skills.app；旧 serve 命令已随原生迁移移除。
桌面后台或 watch 运行期间，按各技能的自动更新设置检查更新。
`

type options struct {
	home, name, path, branch, skill, agent, interval          string
	json, help, git, inPlace, adopt, auto, noAuto, pin, unpin bool
	skillSet                                                  bool
}

// Standard flag parsing stops at the first positional argument. Move flags in
// front so existing commands keep accepting options after their skill IDs.
func parse(args []string) (options, []string, error) {
	var o options
	set := flag.NewFlagSet("fast-skills", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&o.home, "home", "", "")
	set.StringVar(&o.name, "name", "", "")
	set.StringVar(&o.path, "path", "", "")
	set.StringVar(&o.branch, "branch", "", "")
	set.StringVar(&o.skill, "skill", "", "")
	set.StringVar(&o.agent, "agent", "", "")
	set.StringVar(&o.interval, "interval", "", "")
	set.BoolVar(&o.json, "json", false, "")
	set.BoolVar(&o.help, "help", false, "")
	set.BoolVar(&o.help, "h", false, "")
	set.BoolVar(&o.git, "git", false, "")
	set.BoolVar(&o.inPlace, "in-place", false, "")
	set.BoolVar(&o.adopt, "adopt", false, "")
	set.BoolVar(&o.auto, "auto-update", false, "")
	set.BoolVar(&o.noAuto, "no-auto-update", false, "")
	set.BoolVar(&o.pin, "pin", false, "")
	set.BoolVar(&o.unpin, "unpin", false, "")
	flags, positional := []string{}, []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		known := set.Lookup(name)
		if known == nil {
			return o, nil, &core.Error{Code: "INVALID_INPUT", Message: "未知选项：" + arg}
		}
		flags = append(flags, arg)
		if !hasValue {
			if _, boolean := known.Value.(interface{ IsBoolFlag() bool }); !boolean {
				i++
				if i >= len(args) {
					return o, nil, &core.Error{Code: "INVALID_INPUT", Message: "选项缺少值：" + arg}
				}
				flags = append(flags, args[i])
			}
		}
	}
	if err := set.Parse(flags); err != nil {
		return o, nil, &core.Error{Code: "INVALID_INPUT", Message: err.Error()}
	}
	set.Visit(func(f *flag.Flag) {
		if f.Name == "skill" {
			o.skillSet = true
		}
	})
	if o.auto && o.noAuto || o.pin && o.unpin {
		return o, nil, &core.Error{Code: "INVALID_INPUT", Message: "相反的设置不能同时使用。"}
	}
	return o, positional, nil
}

func required(args []string, index int, label string) (string, error) {
	if index >= len(args) || args[index] == "" {
		return "", &core.Error{Code: "INVALID_INPUT", Message: "缺少" + label + "。使用 --help 查看用法。"}
	}
	return args[index], nil
}

func Run(ctx context.Context, args []string, out, stderr io.Writer) int {
	o, positionals, err := parse(args)
	if err == nil && (o.help || len(positionals) == 0) {
		fmt.Fprint(out, Help)
		return 0
	}
	var result any
	if err == nil {
		var manager *core.Manager
		manager, err = core.FromEnvironment(o.home)
		if err == nil {
			result, err = execute(ctx, manager, o, positionals, out)
		}
	}
	if err != nil {
		var detail *core.Error
		if !errors.As(err, &detail) {
			detail = &core.Error{Code: core.ErrorCode(err), Message: err.Error()}
		}
		json.NewEncoder(stderr).Encode(map[string]any{"error": detail})
		return 1
	}
	if result != nil {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if err = encoder.Encode(result); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if results, ok := result.([]core.SyncResult); ok {
		for _, r := range results {
			if r.Status == "error" {
				return 1
			}
		}
	}
	return 0
}

func execute(ctx context.Context, m *core.Manager, o options, args []string, out io.Writer) (any, error) {
	command := args[0]
	rest := args[1:]
	unknown := func() (any, error) {
		return nil, &core.Error{Code: "INVALID_INPUT", Message: "未知命令。使用 --help 查看用法。"}
	}
	switch command {
	case "list":
		state, err := m.Snapshot()
		if err != nil {
			return nil, err
		}
		if o.json {
			return state, nil
		}
		table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "技能 ID\t名称\t安装到 Agent")
		for _, s := range state.Skills {
			agents := []string{}
			for _, i := range state.Installs {
				if i.SkillID == s.ID {
					agents = append(agents, i.AgentID+":"+i.Status)
				}
			}
			fmt.Fprintf(table, "%s\t%s\t%s\n", s.ID, s.Name, strings.Join(agents, ", "))
		}
		return nil, table.Flush()
	case "discover":
		return m.Discover()
	case "source":
		sub, err := required(rest, 0, "来源命令")
		if err != nil {
			return nil, err
		}
		if sub == "list" {
			state, err := m.Snapshot()
			return state.Sources, err
		}
		id, err := required(rest, 1, "来源路径或 ID")
		if err != nil {
			return nil, err
		}
		switch sub {
		case "inspect", "add":
			kind := "local"
			_, statErr := os.Stat(id)
			remote := strings.HasPrefix(id, "http://") || strings.HasPrefix(id, "https://") || strings.HasPrefix(id, "ssh://") || strings.Contains(id, "@")
			if o.git || (os.IsNotExist(statErr) && !filepath.IsAbs(id) && (remote || strings.Count(id, "/") == 1)) {
				kind = "git"
			} else if remote {
				kind = "git"
			}
			input := core.SourceInput{Type: kind, Path: id, URL: id, Name: o.name, Branch: o.branch, AutoUpdate: o.auto, InPlace: o.inPlace}
			if o.skillSet {
				input.SkillPath = &o.skill
			}
			if sub == "inspect" {
				return m.InspectSource(ctx, input)
			}
			return m.AddSource(ctx, input)
		case "set":
			var auto, pinned *bool
			if o.auto || o.noAuto {
				auto = &o.auto
			}
			if o.pin || o.unpin {
				pinned = &o.pin
			}
			return m.SetSource(id, auto, pinned)
		case "remove":
			return map[string]string{"removed": id}, m.RemoveSource(id)
		default:
			return unknown()
		}
	case "agent":
		sub, err := required(rest, 0, "Agent 命令")
		if err != nil {
			return nil, err
		}
		if sub == "list" {
			state, err := m.Snapshot()
			return state.Agents, err
		}
		if sub == "scan" {
			return m.ScanLocalAgents()
		}
		if sub == "add" {
			return m.SaveAgent(core.Agent{Name: o.name, Path: o.path})
		}
		id, err := required(rest, 1, "Agent ID")
		if err != nil {
			return nil, err
		}
		if sub == "set" {
			return m.SaveAgent(core.Agent{ID: id, Name: o.name, Path: o.path})
		}
		if sub == "remove" {
			return map[string]string{"removed": id}, m.RemoveAgent(id)
		}
		return unknown()
	case "preview", "install":
		if o.agent == "" {
			return nil, &core.Error{Code: "INVALID_INPUT", Message: "请用 --agent 选择 Agent。"}
		}
		agents := strings.Split(o.agent, ",")
		for i := range agents {
			agents[i] = strings.TrimSpace(agents[i])
		}
		if command == "preview" {
			return m.PreviewInstall(rest, agents)
		}
		return m.Install(rest, agents, o.adopt)
	case "uninstall":
		return map[string]int{"removed": len(rest)}, m.Uninstall(rest)
	case "check", "update":
		var ids []string
		if len(rest) > 0 {
			ids = rest
		}
		return m.Sync(ctx, core.SyncOptions{SourceIDs: ids, Apply: command == "update"})
	case "sync":
		state, err := m.Snapshot()
		if err != nil {
			return nil, err
		}
		if state.Vault != nil {
			return m.VaultSync(ctx, nil)
		}
		mounted, err := m.ReconcileAutoMounts()
		return map[string]int{"mounted": mounted}, err
	case "host":
		adopted, mounted, sum, err := m.QuickHostManagedSkills(ctx, rest)
		return map[string]any{"adopted": adopted, "mounted": mounted, "sync": sum}, err
	case "backup":
		sub, err := required(rest, 0, "备份命令")
		if err != nil {
			return nil, err
		}
		if sub == "list" {
			state, err := m.Snapshot()
			return state.Backups, err
		}
		if sub == "restore" {
			id, err := required(rest, 1, "备份 ID")
			if err != nil {
				return nil, err
			}
			return map[string]string{"restored": id}, m.RestoreBackup(id)
		}
		return unknown()
	case "watch":
		if o.interval != "" {
			minutes, err := strconv.Atoi(o.interval)
			if err != nil {
				return nil, &core.Error{Code: "INVALID_INPUT", Message: "检查间隔必须为整数分钟。"}
			}
			state, err := m.Snapshot()
			if err != nil {
				return nil, err
			}
			state.Settings.IntervalMinutes = minutes
			if _, err = m.SetSettings(state.Settings); err != nil {
				return nil, err
			}
		}
		if !o.json {
			fmt.Fprintln(out, "正在定时同步托管仓库与 Agent 自动挂载。按 Ctrl+C 停止。")
		}
		m.Watch(ctx, func(results []core.SyncResult, err error) {
			if err != nil {
				json.NewEncoder(out).Encode(map[string]string{"error": err.Error()})
			} else if len(results) > 0 {
				json.NewEncoder(out).Encode(results)
			}
		})
		return nil, nil
	case "serve":
		return nil, &core.Error{Code: "NATIVE_APP", Message: "管理界面已迁移为原生桌面应用，请打开 Fast Skills.app。后台同步可使用 fast-skills watch。"}
	default:
		return unknown()
	}
}
