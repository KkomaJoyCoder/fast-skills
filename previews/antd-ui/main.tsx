import { useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  App,
  Alert,
  Button,
  Checkbox,
  ConfigProvider,
  Descriptions,
  Divider,
  Drawer,
  Dropdown,
  Empty,
  Form,
  Input,
  InputNumber,
  Menu,
  Popconfirm,
  Radio,
  Segmented,
  Select,
  Space,
  Steps,
  Switch,
  Table,
  Tabs,
  Tag,
  Timeline,
  Typography,
} from 'antd';
import zhCN from 'antd/locale/zh_CN';
import {
  ApiOutlined,
  AppstoreOutlined,
  ArrowUpOutlined,
  BranchesOutlined,
  CheckCircleFilled,
  CheckOutlined,
  CodeOutlined,
  DatabaseOutlined,
  DesktopOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  GithubOutlined,
  GlobalOutlined,
  HistoryOutlined,
  InfoCircleOutlined,
  LayoutOutlined,
  LinkOutlined,
  LockOutlined,
  MoreOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
  SettingOutlined,
  ToolOutlined,
} from '@ant-design/icons';
import type { TableColumnsType } from 'antd';
import 'antd/dist/reset.css';
import './styles.css';

type Agent = { id: string; name: string; path: string; abbreviation: string };
type Skill = {
  id: string;
  name: string;
  description: string;
  repository: string;
  type: 'git' | 'local';
  version: string;
  next?: string;
  branch: string;
  auto: boolean;
  pinned: boolean;
  agents: string[];
  icon: string;
  category: string;
};
type Event = { id: string; title: string; detail: string; time: string };
type Backup = { id: string; skill: string; agent: string; path: string };
const { Text } = Typography;
const sharedRoot = '~/.agents/skills';
const initialAgents: Agent[] = [
  { id: 'claude', name: 'Claude Code', path: '~/.claude/skills', abbreviation: 'CC' },
  { id: 'codex', name: 'Codex', path: sharedRoot, abbreviation: 'CX' },
  { id: 'qoder', name: 'Qoder', path: '~/.qoder/skills', abbreviation: 'Q' },
];
const initialSkills: Skill[] = [
  {
    id: 'frontend',
    name: 'frontend-design',
    description: '设计并构建有质感的前端界面',
    repository: 'community/design-skills',
    type: 'git',
    version: 'v1.4.0',
    branch: 'main',
    auto: true,
    pinned: false,
    agents: ['claude', 'codex', 'qoder'],
    icon: 'layout',
    category: '设计',
  },
  {
    id: 'review',
    name: 'code-review',
    description: '检查代码质量、边界情况与安全问题',
    repository: 'team/engineering-skills',
    type: 'git',
    version: 'v2.1.0',
    next: 'v2.2.0',
    branch: 'main',
    auto: true,
    pinned: false,
    agents: ['claude', 'codex'],
    icon: 'code',
    category: '开发',
  },
  {
    id: 'chrome',
    name: 'chrome-use',
    description: '在浏览器中查找信息与验证交互',
    repository: 'community/browser-skills',
    type: 'git',
    version: 'v0.8.3',
    branch: 'main',
    auto: true,
    pinned: false,
    agents: ['claude', 'codex', 'qoder'],
    icon: 'globe',
    category: '工具',
  },
  {
    id: 'creator',
    name: 'skill-creator',
    description: '创建、组织和完善可复用的技能',
    repository: 'community/agent-skills',
    type: 'git',
    version: '8e2b91f',
    branch: 'main',
    auto: false,
    pinned: true,
    agents: ['codex'],
    icon: 'tool',
    category: '工具',
  },
  {
    id: 'api',
    name: 'api-design',
    description: '定义清晰、一致且易于使用的 API',
    repository: '~/workspace/my-skills/api-design',
    type: 'local',
    version: '本地目录',
    branch: '',
    auto: false,
    pinned: false,
    agents: ['claude'],
    icon: 'api',
    category: '开发',
  },
  {
    id: 'commit',
    name: 'git-commit',
    description: '整理变更并生成规范的提交信息',
    repository: 'team/engineering-skills',
    type: 'git',
    version: 'v1.0.2',
    next: 'v1.1.0',
    branch: 'main',
    auto: false,
    pinned: false,
    agents: ['codex', 'qoder'],
    icon: 'branch',
    category: '开发',
  },
  {
    id: 'docs',
    name: 'doc-writer',
    description: '把实现和决策写成易读的项目文档',
    repository: '~/workspace/my-skills/doc-writer',
    type: 'local',
    version: '本地目录',
    branch: '',
    auto: false,
    pinned: false,
    agents: [],
    icon: 'file',
    category: '写作',
  },
  {
    id: 'sql',
    name: 'sql-review',
    description: '检查 SQL 查询、索引与数据一致性',
    repository: 'team/database-skills',
    type: 'git',
    version: 'v1.2.0',
    branch: 'main',
    auto: true,
    pinned: false,
    agents: [],
    icon: 'database',
    category: '开发',
  },
];
const initialEvents: Event[] = [
  {
    id: 'e1',
    title: '检查了 6 个 Git 技能',
    detail: 'code-review 和 git-commit 有新版本可用',
    time: '今天 10:42',
  },
  {
    id: 'e2',
    title: '连接 frontend-design 到 Qoder',
    detail: '已创建指向共享目录的软链接',
    time: '今天 10:30',
  },
  {
    id: 'e3',
    title: '固定 skill-creator 当前版本',
    detail: '跟踪版本 8e2b91f，暂停自动更新',
    time: '今天 09:56',
  },
  {
    id: 'e4',
    title: '添加本地技能 api-design',
    detail: '共享位置 ~/.agents/skills/api-design',
    time: '昨天 16:18',
  },
];
const icons = {
  layout: LayoutOutlined,
  code: CodeOutlined,
  globe: GlobalOutlined,
  tool: ToolOutlined,
  api: ApiOutlined,
  branch: BranchesOutlined,
  file: FileTextOutlined,
  database: DatabaseOutlined,
};
const pages = {
  skills: { title: '技能库', description: '一份技能，按需连接到每个 Agent。' },
  sources: { title: '来源跟踪', description: '每个技能独立跟踪版本，也独立决定何时更新。' },
  agents: { title: 'Agents', description: '选择技能的安装位置，已有的其他技能由你管理。' },
  history: { title: '操作记录', description: '每一次连接、更新与恢复，都有迹可循。' },
  settings: { title: '设置', description: '让共享存放与自动更新符合你的使用习惯。' },
};

function Status({ skill }: { skill: Skill }) {
  if (skill.pinned)
    return (
      <span className="state state-muted">
        <LockOutlined /> 固定版本
      </span>
    );
  if (skill.type === 'local')
    return (
      <span className="state state-muted">
        <FolderOpenOutlined /> 本地技能
      </span>
    );
  if (skill.next)
    return (
      <Tag className="update-tag" icon={<ArrowUpOutlined />}>
        有更新
      </Tag>
    );
  return (
    <span className="state state-good">
      <CheckCircleFilled /> 已是最新
    </span>
  );
}

function Preview() {
  const { message } = App.useApp();
  const [page, setPage] = useState<keyof typeof pages>('skills');
  const [skills, setSkills] = useState(() => structuredClone(initialSkills));
  const [agents, setAgents] = useState(() => structuredClone(initialAgents));
  const [events, setEvents] = useState(() => structuredClone(initialEvents));
  const [backups, setBackups] = useState<Backup[]>([]);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [sourceFilter, setSourceFilter] = useState('all');
  const [agentFilter, setAgentFilter] = useState('all');
  const [selected, setSelected] = useState<React.Key[]>([]);
  const [drawer, setDrawer] = useState<'detail' | 'install' | 'add' | 'agent' | null>(null);
  const [detailId, setDetailId] = useState('frontend');
  const [detailTab, setDetailTab] = useState('overview');
  const [installIds, setInstallIds] = useState<string[]>([]);
  const [targetAgents, setTargetAgents] = useState<string[]>([]);
  const [showPlans, setShowPlans] = useState(false);
  const [adopt, setAdopt] = useState(false);
  const [busy, setBusy] = useState(false);
  const [addType, setAddType] = useState('git');
  const [location, setLocation] = useState('team/agent-skills');
  const [branch, setBranch] = useState('main');
  const [candidate, setCandidate] = useState('commit-message');
  const [inspected, setInspected] = useState(false);
  const [addAuto, setAddAuto] = useState(true);
  const [agentDraft, setAgentDraft] = useState<Partial<Agent>>({});
  const [interval, setInterval] = useState<number>(60);
  const [keepRunning, setKeepRunning] = useState(true);
  const detail = skills.find((s) => s.id === detailId);
  const updates = skills.filter((s) => s.next).length;
  const connected = skills.filter((s) => s.agents.length > 0).length;

  function record(title: string, description: string) {
    setEvents((items) => [
      {
        id: crypto.randomUUID(),
        title,
        detail: description,
        time:
          '今天 ' + new Date().toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' }),
      },
      ...items,
    ]);
  }
  function notify(text: string) {
    void message.success(text + '（预览）');
  }
  function updateSkill(id: string, patch: Partial<Skill>) {
    setSkills((items) => items.map((s) => (s.id === id ? { ...s, ...patch } : s)));
  }
  function openDetail(skill: Skill) {
    setDetailId(skill.id);
    setDetailTab('overview');
    setDrawer('detail');
  }
  function openAdd() {
    setInspected(false);
    setAddType('git');
    setLocation('team/agent-skills');
    setCandidate('commit-message');
    setDrawer('add');
  }
  function openInstall(ids: string[]) {
    const chosen = skills.filter((s) => ids.includes(s.id));
    setInstallIds(ids);
    setTargetAgents([]);
    setShowPlans(false);
    setAdopt(false);
    setDrawer('install');
    if (chosen.length === 0) setDrawer(null);
  }
  function checkUpdates() {
    setBusy(true);
    window.setTimeout(() => {
      setBusy(false);
      notify(`示例检查完成，${updates} 个技能有更新`);
      record('检查了技能来源', `${updates} 个技能有新版本可用`);
    }, 550);
  }
  function update(id: string) {
    const skill = skills.find((s) => s.id === id);
    if (!skill?.next || skill.pinned) return;
    updateSkill(id, { version: skill.next, next: undefined });
    record(`更新 ${skill.name}`, `${skill.version} 更新至 ${skill.next}，所有连接同步生效`);
    notify('已演示版本更新，真实文件未改变');
  }
  function reset() {
    setSkills(structuredClone(initialSkills));
    setAgents(structuredClone(initialAgents));
    setEvents(structuredClone(initialEvents));
    setBackups([]);
    setSelected([]);
    setQuery('');
    setFilter('all');
    setSourceFilter('all');
    setAgentFilter('all');
    setDrawer(null);
    setInterval(60);
    setKeepRunning(true);
    notify('示例数据已重置');
  }
  const filtered = useMemo(
    () =>
      skills.filter(
        (s) =>
          (!query ||
            (s.name + ' ' + s.description + ' ' + s.repository)
              .toLowerCase()
              .includes(query.toLowerCase())) &&
          (filter === 'all' ||
            (filter === 'connected' && s.agents.length > 0) ||
            (filter === 'uninstalled' && s.agents.length === 0) ||
            (filter === 'updates' && Boolean(s.next))) &&
          (sourceFilter === 'all' || s.type === sourceFilter) &&
          (agentFilter === 'all' || s.agents.includes(agentFilter)),
      ),
    [skills, query, filter, sourceFilter, agentFilter],
  );

  const plans = skills
    .filter((s) => installIds.includes(s.id))
    .flatMap((skill) =>
      targetAgents.map((id) => {
        const agent = agents.find((a) => a.id === id)!;
        return {
          skill,
          agent,
          existing: skill.agents.includes(id),
          native: agent.path === sharedRoot,
          conflict: skill.id === 'review' && id === 'qoder' && !skill.agents.includes(id),
        };
      }),
    );
  const hasConflict = plans.some((p) => p.conflict);
  function install() {
    setSkills((items) =>
      items.map((s) =>
        installIds.includes(s.id)
          ? { ...s, agents: [...new Set([...s.agents, ...targetAgents])] }
          : s,
      ),
    );
    const adopted = plans
      .filter((p) => p.conflict)
      .map((p) => ({
        id: crypto.randomUUID(),
        skill: p.skill.name,
        agent: p.agent.name,
        path: p.agent.path + '/' + p.skill.name,
      }));
    setBackups((items) => [...adopted, ...items]);
    record(
      '完成技能连接',
      `${installIds.length} 个技能连接到 ${targetAgents.map((id) => agents.find((a) => a.id === id)?.name).join('、')}`,
    );
    setDrawer(null);
    setSelected([]);
    notify('已演示安装，真实目录未改变');
  }
  function addSkill() {
    if (skills.some((s) => s.name === candidate)) {
      void message.warning('示例中已有这个技能，请选择其他技能。');
      return;
    }
    const item: Skill = {
      id: crypto.randomUUID(),
      name: candidate,
      description: '从示例来源中选择的单个技能',
      repository: location || (addType === 'git' ? 'team/agent-skills' : '~/workspace/my-skills'),
      type: addType as 'git' | 'local',
      version: addType === 'git' ? 'v1.0.0' : '本地目录',
      branch,
      auto: addAuto,
      pinned: false,
      agents: [],
      icon: 'code',
      category: '开发',
    };
    setSkills((items) => [...items, item]);
    record('添加 ' + candidate, '共享位置 ' + sharedRoot + '/' + candidate);
    setDrawer(null);
    notify('已添加示例技能');
  }

  const skillColumns: TableColumnsType<Skill> = [
    {
      title: '技能',
      key: 'skill',
      width: 300,
      render: (_, s) => {
        const Icon = icons[s.icon as keyof typeof icons] || CodeOutlined;
        return (
          <div className="skill-cell">
            <span className="skill-icon">
              <Icon />
            </span>
            <div className="skill-text">
              <Button type="link" className="skill-name" onClick={() => openDetail(s)}>
                {s.name}
              </Button>
              <div className="secondary skill-description">{s.description}</div>
            </div>
          </div>
        );
      },
    },
    {
      title: '来源 / 版本',
      key: 'source',
      width: 220,
      render: (_, s) => (
        <div className="source-cell">
          <div className="repository">
            {s.type === 'git' ? <GithubOutlined /> : <FolderOpenOutlined />}{' '}
            <span title={s.repository}>{s.type === 'git' ? s.repository : '本地目录'}</span>
          </div>
          <span className="version">
            {s.type === 'git' ? (
              <>
                <BranchesOutlined /> {s.branch}
                <span className="separator">·</span>
                <code>{s.version}</code>
              </>
            ) : (
              <span className="secondary">共享目录中的文件实时生效</span>
            )}
          </span>
        </div>
      ),
    },
    {
      title: '已连接 Agent',
      key: 'agents',
      width: 218,
      render: (_, s) =>
        s.agents.length ? (
          <div className="agent-tags">
            {s.agents.map((id) => (
              <Tag key={id} bordered={false}>
                {agents.find((a) => a.id === id)?.name || id}
              </Tag>
            ))}
          </div>
        ) : (
          <span className="secondary">尚未安装</span>
        ),
    },
    { title: '状态', key: 'status', width: 140, render: (_, s) => <Status skill={s} /> },
    {
      title: '',
      key: 'actions',
      width: 114,
      align: 'right',
      render: (_, s) => (
        <Space size={2}>
          <Button
            type="link"
            onClick={() => (s.next && !s.pinned ? update(s.id) : openInstall([s.id]))}
          >
            {s.next && !s.pinned ? '更新' : '安装'}
          </Button>
          <Dropdown
            trigger={['click']}
            menu={{
              items: [
                { key: 'detail', label: '查看详情', onClick: () => openDetail(s) },
                { key: 'connect', label: '安装到 Agent', onClick: () => openInstall([s.id]) },
                { key: 'source', label: '管理来源', onClick: () => setPage('sources') },
              ],
            }}
          >
            <Button type="text" icon={<MoreOutlined />} aria-label={'更多操作 ' + s.name} />
          </Dropdown>
        </Space>
      ),
    },
  ];

  const sourceColumns: TableColumnsType<Skill> = [
    {
      title: '技能与来源',
      key: 'skill',
      width: 325,
      render: (_, s) => (
        <div>
          <Button type="link" className="skill-name" onClick={() => openDetail(s)}>
            {s.name}
          </Button>
          <div className="secondary source-subline">
            {s.type === 'git' ? <GithubOutlined /> : <FolderOpenOutlined />} {s.repository}
          </div>
        </div>
      ),
    },
    {
      title: '跟踪版本',
      key: 'version',
      width: 145,
      render: (_, s) => (
        <div className="source-cell">
          <code>{s.version}</code>
          {s.type === 'git' && (
            <span className="secondary">
              <BranchesOutlined /> {s.branch}
            </span>
          )}
        </div>
      ),
    },
    { title: '状态', key: 'status', width: 140, render: (_, s) => <Status skill={s} /> },
    {
      title: '自动更新',
      key: 'auto',
      width: 120,
      render: (_, s) =>
        s.type === 'local' ? (
          <Text type="secondary">本地生效</Text>
        ) : (
          <Switch
            size="small"
            checked={s.auto}
            disabled={s.pinned}
            aria-label={'自动更新 ' + s.name}
            onChange={(value) => {
              updateSkill(s.id, { auto: value });
              notify(value ? '已启用自动更新' : '已关闭自动更新');
            }}
          />
        ),
    },
    {
      title: '固定版本',
      key: 'pin',
      width: 120,
      render: (_, s) =>
        s.type === 'git' ? (
          <Switch
            size="small"
            checked={s.pinned}
            aria-label={'固定版本 ' + s.name}
            onChange={(value) => {
              updateSkill(s.id, { pinned: value });
              record(`${value ? '固定' : '解除固定'} ${s.name}`, s.version);
            }}
          />
        ) : (
          <span className="secondary">不适用</span>
        ),
    },
    {
      title: '',
      key: 'action',
      width: 105,
      align: 'right',
      render: (_, s) => (
        <Button type="link" disabled={!s.next || s.pinned} onClick={() => update(s.id)}>
          更新
        </Button>
      ),
    },
  ];

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-logo">
            <LinkOutlined />
          </span>
          <span>
            Fast Skills<small>技能管理工作区</small>
          </span>
        </div>
        <div className="nav-heading">工作区</div>
        <Menu
          mode="inline"
          aria-label="主导航"
          selectedKeys={[page]}
          onClick={({ key }) => {
            setPage(key as keyof typeof pages);
            setSelected([]);
          }}
          items={[
            {
              key: 'skills',
              icon: <AppstoreOutlined />,
              label: (
                <span className="nav-label">
                  技能库<span className="nav-count">{skills.length}</span>
                </span>
              ),
            },
            {
              key: 'sources',
              icon: <BranchesOutlined />,
              label: (
                <span className="nav-label">
                  来源跟踪{updates > 0 && <span className="nav-update-count">{updates}</span>}
                </span>
              ),
            },
            { key: 'agents', icon: <DesktopOutlined />, label: 'Agents' },
            { key: 'history', icon: <HistoryOutlined />, label: '操作记录' },
          ]}
        />
        <div className="sidebar-bottom">
          <div className="shared-location">
            <FolderOpenOutlined />
            <div>
              <span className="secondary">共享技能目录</span>
              <code>~/.agents/skills</code>
            </div>
          </div>
          <Menu
            mode="inline"
            aria-label="偏好设置"
            selectedKeys={[page]}
            onClick={() => setPage('settings')}
            items={[{ key: 'settings', icon: <SettingOutlined />, label: '设置' }]}
          />
          <div className="local-workspace">
            <span className="workspace-avatar">
              <DesktopOutlined />
            </span>
            <div>
              <strong>本地工作区</strong>
              <span>一份存放，按需连接</span>
            </div>
          </div>
        </div>
      </aside>
      <div className="main-shell">
        <header className="topbar">
          <div className="breadcrumb">
            <span>工作区</span>
            <span className="breadcrumb-separator">/</span>
            <strong>{pages[page].title}</strong>
          </div>
          <Space size={15}>
            <span className="topbar-local">
              <DesktopOutlined /> 本机管理
            </span>
            <Tag className="preview-tag">界面预览</Tag>
          </Space>
        </header>
        <main className="workspace" id="main-content">
          <div className="page-heading">
            <div>
              <h1>{pages[page].title}</h1>
              <p>{pages[page].description}</p>
            </div>
            <div className="heading-actions">
              {(page === 'skills' || page === 'sources') && (
                <Button icon={<ReloadOutlined />} loading={busy} onClick={checkUpdates}>
                  检查更新
                </Button>
              )}
              {page === 'skills' && (
                <Button type="primary" icon={<PlusOutlined />} onClick={openAdd}>
                  添加技能
                </Button>
              )}
              {page === 'agents' && (
                <Button
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => {
                    setAgentDraft({});
                    setDrawer('agent');
                  }}
                >
                  添加 Agent
                </Button>
              )}
            </div>
          </div>

          {page === 'skills' && (
            <>
              <Tabs
                className="library-tabs"
                activeKey={filter}
                onChange={(value) => {
                  setFilter(value);
                  setSelected([]);
                }}
                items={[
                  {
                    key: 'all',
                    label: (
                      <>
                        全部技能 <span className="tab-count">{skills.length}</span>
                      </>
                    ),
                  },
                  {
                    key: 'connected',
                    label: (
                      <>
                        已连接 <span className="tab-count">{connected}</span>
                      </>
                    ),
                  },
                  {
                    key: 'uninstalled',
                    label: (
                      <>
                        未安装 <span className="tab-count">{skills.length - connected}</span>
                      </>
                    ),
                  },
                  {
                    key: 'updates',
                    label: (
                      <>
                        可更新 <span className="tab-count">{updates}</span>
                      </>
                    ),
                  },
                ]}
                tabBarExtraContent={<span className="tabs-note">共享存放，独立跟踪</span>}
              />
              <section className="library-surface" aria-label="技能列表">
                <div className="table-toolbar">
                  <Input
                    className="search-input"
                    prefix={<SearchOutlined />}
                    placeholder="搜索技能名称、描述或来源"
                    aria-label="搜索技能"
                    allowClear
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                  />
                  <div className="filter-actions">
                    <Select
                      aria-label="来源类型"
                      value={sourceFilter}
                      onChange={setSourceFilter}
                      options={[
                        { value: 'all', label: '全部来源' },
                        { value: 'git', label: 'Git 仓库' },
                        { value: 'local', label: '本地目录' },
                      ]}
                      style={{ width: 126 }}
                    />
                    <Select
                      aria-label="Agent 筛选"
                      value={agentFilter}
                      onChange={setAgentFilter}
                      options={[
                        { value: 'all', label: '全部 Agent' },
                        ...agents.map((a) => ({ value: a.id, label: a.name })),
                      ]}
                      style={{ width: 142 }}
                    />
                  </div>
                </div>
                {selected.length > 0 && (
                  <div className="selection-bar">
                    <span>
                      已选择 <strong>{selected.length}</strong> 个技能
                    </span>
                    <Space>
                      <Button size="small" onClick={() => setSelected([])}>
                        取消选择
                      </Button>
                      <Button
                        size="small"
                        type="primary"
                        onClick={() => openInstall(selected as string[])}
                      >
                        批量安装
                      </Button>
                    </Space>
                  </div>
                )}
                <Table
                  className="skills-table"
                  columns={skillColumns}
                  dataSource={filtered}
                  rowKey="id"
                  rowSelection={{
                    selectedRowKeys: selected,
                    onChange: setSelected,
                    columnWidth: 42,
                    getCheckboxProps: (skill) => ({ 'aria-label': '选择 ' + skill.name }),
                  }}
                  pagination={false}
                  scroll={{ x: 1000 }}
                  locale={{
                    emptyText: (
                      <Empty
                        image={Empty.PRESENTED_IMAGE_SIMPLE}
                        description="没有匹配的技能，试试其他搜索或筛选条件。"
                      />
                    ),
                  }}
                />
                <div className="table-footer">
                  <span>共 {filtered.length} 个技能</span>
                  <span>
                    <LinkOutlined /> 连接使用软链接，更新后自动生效
                  </span>
                </div>
              </section>
              <div className="library-bottom-note">
                <InfoCircleOutlined />
                <span>添加时只选择一个技能，Agent 目录中的其他技能不会被接管。</span>
              </div>
            </>
          )}

          {page === 'sources' && (
            <section className="library-surface">
              <div className="section-topline">
                <span>
                  <strong>{skills.filter((s) => s.type === 'git').length}</strong> 个 Git 技能
                  <span className="inline-dot">·</span>
                  {updates} 个有更新
                </span>
                <Text type="secondary">示例检查时间 10:42</Text>
              </div>
              <Table
                columns={sourceColumns}
                dataSource={skills}
                rowKey="id"
                pagination={false}
                scroll={{ x: 1000 }}
              />
              <div className="table-footer">
                <span>
                  <LockOutlined /> 固定版本的技能不会自动更新
                </span>
                <span>自动检查间隔：{interval} 分钟</span>
              </div>
            </section>
          )}

          {page === 'agents' && (
            <section className="agent-list">
              {agents.map((agent) => {
                const installed = skills.filter((s) => s.agents.includes(agent.id));
                return (
                  <article className="agent-row" key={agent.id}>
                    <div className="agent-row-header">
                      <span className="agent-monogram">{agent.abbreviation}</span>
                      <div className="agent-info">
                        <h2>
                          {agent.name}
                          {agent.path === sharedRoot && <Tag bordered={false}>共享目录</Tag>}
                        </h2>
                        <code>{agent.path}</code>
                      </div>
                      <span className="agent-count">{installed.length} 个受管技能</span>
                      <Button
                        onClick={() => {
                          setAgentDraft(agent);
                          setDrawer('agent');
                        }}
                      >
                        编辑目录
                      </Button>
                    </div>
                    <div className="installed-skill-list">
                      {installed.length ? (
                        installed.map((skill) => (
                          <div className="installed-skill" key={skill.id}>
                            <LinkOutlined className="good-icon" />
                            <Button
                              type="link"
                              className="skill-name"
                              onClick={() => openDetail(skill)}
                            >
                              {skill.name}
                            </Button>
                            <span className="secondary">
                              {agent.path === sharedRoot ? '共享目录直接可用' : '已连接'}
                            </span>
                            <Popconfirm
                              title="演示卸载这项安装？"
                              description="只更新预览数据，真实文件不会改变。"
                              okText="卸载"
                              cancelText="取消"
                              onConfirm={() => {
                                updateSkill(skill.id, {
                                  agents: skill.agents.filter((id) => id !== agent.id),
                                });
                                record('卸载 ' + skill.name, agent.name + ' 的受管安装');
                                notify('已演示卸载');
                              }}
                            >
                              <Button type="text" className="uninstall-button">
                                卸载
                              </Button>
                            </Popconfirm>
                          </div>
                        ))
                      ) : (
                        <Text type="secondary">还没有连接技能，可从技能库选择安装。</Text>
                      )}
                    </div>
                  </article>
                );
              })}
              <p className="quiet-note">
                <InfoCircleOutlined /> 这里只列出通过管理器安装的技能，不会收录目录中的其他内容。
              </p>
            </section>
          )}

          {page === 'history' && (
            <div className="history-page">
              <h2>最近操作</h2>
              <Timeline
                items={events.map((event, index) => ({
                  color: index === 0 ? '#26735b' : 'gray',
                  children: (
                    <div className="event">
                      <div>
                        <strong>{event.title}</strong>
                        <time>{event.time}</time>
                      </div>
                      <p>{event.detail}</p>
                    </div>
                  ),
                }))}
              />
              <Divider />
              <h2>
                接管前的备份 <span className="tab-count">{backups.length}</span>
              </h2>
              {backups.length ? (
                backups.map((backup) => (
                  <div className="backup-row" key={backup.id}>
                    <FolderOpenOutlined />
                    <div>
                      <strong>
                        {backup.skill} · {backup.agent}
                      </strong>
                      <code>{backup.path}</code>
                    </div>
                    <Popconfirm
                      title="演示恢复原副本？"
                      description="仅更新当前页面的示例记录。"
                      okText="恢复"
                      cancelText="取消"
                      onConfirm={() => {
                        setBackups((items) => items.filter((b) => b.id !== backup.id));
                        setSkills((items) =>
                          items.map((s) =>
                            s.name === backup.skill
                              ? {
                                  ...s,
                                  agents: s.agents.filter(
                                    (id) => agents.find((a) => a.id === id)?.name !== backup.agent,
                                  ),
                                }
                              : s,
                          ),
                        );
                        record('恢复 ' + backup.skill, '已演示恢复 ' + backup.agent + ' 的原副本');
                        notify('原副本恢复流程已演示');
                      }}
                    >
                      <Button>恢复副本</Button>
                    </Popconfirm>
                  </div>
                ))
              ) : (
                <div className="backup-empty">
                  <FolderOpenOutlined />
                  <div>
                    <strong>暂时没有需要恢复的副本</strong>
                    <p>安装时选择“备份并接管”，原有副本会保存在这里。</p>
                  </div>
                </div>
              )}
            </div>
          )}

          {page === 'settings' && (
            <div className="settings-page">
              <section>
                <h2>自动更新</h2>
                <div className="setting-row">
                  <div>
                    <strong>检查更新的间隔</strong>
                    <p>自动更新仅对已开启跟踪的技能生效。</p>
                  </div>
                  <Space>
                    <InputNumber
                      min={1}
                      max={10080}
                      value={interval}
                      onChange={(value) => value !== null && setInterval(value)}
                      aria-label="检查间隔"
                      style={{ width: 100 }}
                    />
                    <Text type="secondary">分钟</Text>
                  </Space>
                </div>
                <div className="setting-row">
                  <div>
                    <strong>关闭窗口后继续运行</strong>
                    <p>保留托盘中的后台检查，退出应用后停止。</p>
                  </div>
                  <Switch
                    checked={keepRunning}
                    onChange={setKeepRunning}
                    aria-label="关闭窗口后继续运行"
                  />
                </div>
                <Button
                  type="primary"
                  onClick={() => {
                    record('保存更新设置', `每 ${interval} 分钟检查一次`);
                    notify('已保存示例设置');
                  }}
                >
                  保存设置
                </Button>
              </section>
              <Divider />
              <section>
                <h2>数据存放</h2>
                <Descriptions
                  column={1}
                  items={[
                    { key: 'shared', label: '共享技能目录', children: <code>{sharedRoot}</code> },
                    { key: 'data', label: '管理数据目录', children: <code>~/.fast-skills</code> },
                  ]}
                />
                <p className="quiet-note">每个技能只保留一份，其他 Agent 通过软链接使用。</p>
              </section>
            </div>
          )}

          <footer className="preview-footer">
            <span>界面预览 · 示例数据，未连接本机技能</span>
            <Button type="text" size="small" onClick={reset} icon={<ReloadOutlined />}>
              重置示例
            </Button>
          </footer>
        </main>
      </div>

      <Drawer
        open={drawer === 'detail'}
        onClose={() => setDrawer(null)}
        width={540}
        title={
          <div className="drawer-title">
            <span className="drawer-kicker">技能详情</span>
            <strong>{detail?.name}</strong>
          </div>
        }
        footer={
          <div className="drawer-footer">
            <Button
              onClick={() => {
                setDrawer(null);
                setPage('sources');
              }}
            >
              管理来源
            </Button>
            <Button
              type="primary"
              icon={<LinkOutlined />}
              onClick={() => detail && openInstall([detail.id])}
            >
              安装到 Agent
            </Button>
          </div>
        }
      >
        {detail && (
          <>
            <p className="drawer-intro">{detail.description}</p>
            <div className="detail-badges">
              <Tag>{detail.category}</Tag>
              <Status skill={detail} />
            </div>
            <Tabs
              activeKey={detailTab}
              onChange={setDetailTab}
              items={[
                { key: 'overview', label: '概览' },
                { key: 'content', label: 'SKILL.md' },
                {
                  key: 'installs',
                  label: (
                    <>
                      安装位置 <span className="tab-count">{detail.agents.length}</span>
                    </>
                  ),
                },
              ]}
            />
            {detailTab === 'overview' && (
              <>
                <Descriptions
                  column={1}
                  layout="vertical"
                  className="detail-descriptions"
                  items={[
                    {
                      key: 'source',
                      label: '来源',
                      children: (
                        <Space>
                          {detail.type === 'git' ? <GithubOutlined /> : <FolderOpenOutlined />}
                          <Text copyable>{detail.repository}</Text>
                        </Space>
                      ),
                    },
                    {
                      key: 'path',
                      label: '共享位置',
                      children: (
                        <Text className="path" copyable>
                          {sharedRoot + '/' + detail.name}
                        </Text>
                      ),
                    },
                    {
                      key: 'version',
                      label: '跟踪版本',
                      children: (
                        <Space>
                          <Tag>{detail.branch || '本地'}</Tag>
                          <code>{detail.version}</code>
                          {detail.next && <Text type="warning">新版本 {detail.next}</Text>}
                        </Space>
                      ),
                    },
                  ]}
                />
                <Divider />
                <div className="detail-setting">
                  <div>
                    <strong>自动更新</strong>
                    <p>新版本通过检查后，所有连接同步生效。</p>
                  </div>
                  <Switch
                    checked={detail.auto}
                    disabled={detail.type === 'local' || detail.pinned}
                    aria-label="详情自动更新"
                    onChange={(value) => updateSkill(detail.id, { auto: value })}
                  />
                </div>
                <div className="detail-hint">
                  <LinkOutlined />
                  <span>安装到多个 Agent 时，仍然只维护这一份技能。</span>
                </div>
              </>
            )}
            {detailTab === 'content' && (
              <pre className="skill-markdown">{`---\nname: ${detail.name}\ndescription: ${detail.description}\n---\n\n# ${detail.name}\n\n根据用户的目标与项目上下文完成任务。\n\n## 工作流程\n\n1. 理解需求并阅读项目约定。\n2. 执行具体任务，保留现有工作。\n3. 验证结果，并说明关键变化。\n\n此处为界面预览使用的示例技能内容。`}</pre>
            )}
            {detailTab === 'installs' && (
              <div className="detail-installs">
                {detail.agents.map((id) => (
                  <div key={id}>
                    <CheckCircleFilled className="good-icon" />
                    <div>
                      <strong>{agents.find((a) => a.id === id)?.name}</strong>
                      <code>{agents.find((a) => a.id === id)?.path + '/' + detail.name}</code>
                    </div>
                  </div>
                ))}
                {detail.agents.length === 0 && (
                  <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="尚未安装到 Agent" />
                )}
              </div>
            )}
          </>
        )}
      </Drawer>

      <Drawer
        open={drawer === 'install'}
        onClose={() => setDrawer(null)}
        width={560}
        title="安装到 Agent"
        footer={
          <div className="drawer-footer">
            <Button onClick={() => setDrawer(null)}>取消</Button>
            <Button
              type="primary"
              disabled={targetAgents.length === 0 || (showPlans && hasConflict && !adopt)}
              onClick={() => (showPlans ? install() : setShowPlans(true))}
            >
              {showPlans ? '确认安装' : '预览安装'}
            </Button>
          </div>
        }
      >
        <p className="drawer-intro">为所选技能建立连接，保持一份源文件。</p>
        <div className="chosen-skills">
          {skills
            .filter((s) => installIds.includes(s.id))
            .map((s) => (
              <Tag key={s.id} icon={<CodeOutlined />}>
                {s.name}
              </Tag>
            ))}
        </div>
        <h3>选择安装目标</h3>
        <div className="target-agents">
          {agents.map((agent) => {
            const existing = skills
              .filter((s) => installIds.includes(s.id))
              .every((s) => s.agents.includes(agent.id));
            return (
              <Checkbox
                className={
                  'target-agent ' + (targetAgents.includes(agent.id) ? 'target-selected' : '')
                }
                key={agent.id}
                checked={targetAgents.includes(agent.id)}
                disabled={existing}
                aria-label={agent.name}
                onChange={(e) => {
                  setTargetAgents((items) =>
                    e.target.checked ? [...items, agent.id] : items.filter((id) => id !== agent.id),
                  );
                  setShowPlans(false);
                  setAdopt(false);
                }}
              >
                <span className="target-content">
                  <span className="agent-monogram small">{agent.abbreviation}</span>
                  <span className="target-agent-copy">
                    <strong>{agent.name}</strong>
                    <code>{agent.path}</code>
                  </span>
                  {existing ? (
                    <span className="target-existing">
                      <CheckOutlined /> 已连接
                    </span>
                  ) : agent.path === sharedRoot ? (
                    <Tag>共享目录</Tag>
                  ) : null}
                </span>
              </Checkbox>
            );
          })}
        </div>
        {showPlans && (
          <>
            <Divider />
            <h3>安装预览</h3>
            <div className="install-plans">
              {plans.map((plan) => (
                <div className="plan-row" key={plan.skill.id + plan.agent.id}>
                  <div>
                    <strong>{plan.skill.name}</strong>
                    <Tag color={plan.conflict ? 'warning' : 'default'}>
                      {plan.conflict
                        ? '同名副本'
                        : plan.existing
                          ? '已有连接'
                          : plan.native
                            ? '直接使用'
                            : '新建软链接'}
                    </Tag>
                  </div>
                  <span>{plan.agent.name}</span>
                  <code>{plan.agent.path + '/' + plan.skill.name}</code>
                  <small>链接至 {sharedRoot + '/' + plan.skill.name}</small>
                </div>
              ))}
            </div>
            {hasConflict && (
              <Alert
                type="warning"
                showIcon
                title="目标目录中有一个同名技能"
                description={
                  <>
                    <p>接管前会保留完整副本，可在操作记录中恢复。</p>
                    <Checkbox checked={adopt} onChange={(e) => setAdopt(e.target.checked)}>
                      备份已有副本并接管
                    </Checkbox>
                  </>
                }
              />
            )}
          </>
        )}
        <p className="preview-drawer-note">
          <InfoCircleOutlined /> 这是交互预览，不会创建真实软链接。
        </p>
      </Drawer>

      <Drawer
        open={drawer === 'add'}
        onClose={() => setDrawer(null)}
        width={560}
        title="添加一个技能"
        footer={
          <div className="drawer-footer">
            <Button onClick={() => setDrawer(null)}>取消</Button>
            <Button
              type="primary"
              disabled={!location.trim()}
              onClick={() => (inspected ? addSkill() : setInspected(true))}
            >
              {inspected ? '添加所选技能' : '查看示例技能'}
            </Button>
          </div>
        }
      >
        <p className="drawer-intro">从本地目录或 Git 仓库中选一项，其他技能保持原样。</p>
        <Steps
          size="small"
          current={inspected ? 1 : 0}
          items={[{ title: '选择来源' }, { title: '选择技能' }]}
        />
        <Form layout="vertical" className="add-form">
          <Form.Item label="来源类型">
            <Segmented
              block
              value={addType}
              onChange={(value) => {
                setAddType(value as string);
                setLocation(value === 'git' ? 'team/agent-skills' : '~/workspace/my-skills');
                setInspected(false);
              }}
              options={[
                { value: 'git', label: 'Git 仓库', icon: <GithubOutlined /> },
                { value: 'local', label: '本地目录', icon: <FolderOpenOutlined /> },
              ]}
            />
          </Form.Item>
          <Form.Item label={addType === 'git' ? '仓库地址' : '目录路径'} required>
            <Input
              value={location}
              aria-label="来源地址"
              onChange={(e) => {
                setLocation(e.target.value);
                setInspected(false);
              }}
              placeholder={
                addType === 'git' ? 'owner/repo 或 HTTPS / SSH 地址' : '~/workspace/my-skills'
              }
            />
          </Form.Item>
          {addType === 'git' && (
            <Form.Item label="分支">
              <Input
                value={branch}
                onChange={(e) => setBranch(e.target.value)}
                aria-label="Git 分支"
              />
            </Form.Item>
          )}
          {inspected && (
            <>
              <Divider />
              <Form.Item label="选择单个技能" extra="本预览展示示例候选，不会读取实际仓库。">
                <Radio.Group
                  value={candidate}
                  onChange={(e) => setCandidate(e.target.value)}
                  className="candidate-list"
                >
                  {[
                    { name: 'commit-message', description: '编写清晰的 Git 提交信息' },
                    { name: 'release-notes', description: '把变更记录整理为发布说明' },
                    { name: 'test-planner', description: '为关键路径制定验证计划' },
                  ].map((item) => (
                    <Radio key={item.name} value={item.name}>
                      <strong>{item.name}</strong>
                      <span>{item.description}</span>
                    </Radio>
                  ))}
                </Radio.Group>
              </Form.Item>
              <div className="shared-preview">
                <FolderOpenOutlined />
                <div>
                  <span>共享位置</span>
                  <code>{sharedRoot + '/' + candidate}</code>
                </div>
              </div>
              {addType === 'git' && (
                <Checkbox checked={addAuto} onChange={(e) => setAddAuto(e.target.checked)}>
                  自动更新这个技能
                </Checkbox>
              )}
            </>
          )}
        </Form>
        <p className="preview-drawer-note">
          <InfoCircleOutlined /> 添加操作仅更新当前页面的示例数据。
        </p>
      </Drawer>

      <Drawer
        open={drawer === 'agent'}
        onClose={() => setDrawer(null)}
        width={480}
        title={agentDraft.id ? '编辑 Agent' : '添加 Agent'}
        footer={
          <div className="drawer-footer">
            <Button onClick={() => setDrawer(null)}>取消</Button>
            <Button
              type="primary"
              disabled={!agentDraft.name?.trim() || !agentDraft.path?.trim()}
              onClick={() => {
                const value = {
                  id: agentDraft.id || crypto.randomUUID(),
                  name: agentDraft.name!.trim(),
                  path: agentDraft.path!.trim(),
                  abbreviation:
                    agentDraft.abbreviation || agentDraft.name!.slice(0, 2).toUpperCase(),
                };
                if (agents.some((a) => a.id !== value.id && a.path === value.path)) {
                  void message.warning('这个目录已用于其他 Agent。');
                  return;
                }
                setAgents((items) =>
                  agentDraft.id
                    ? items.map((a) => (a.id === value.id ? value : a))
                    : [...items, value],
                );
                record('保存 Agent ' + value.name, value.path);
                setDrawer(null);
                notify('已保存示例 Agent');
              }}
            >
              保存 Agent
            </Button>
          </div>
        }
      >
        <p className="drawer-intro">这里只设置安装目标，不会自动接管目录中的内容。</p>
        <Form layout="vertical">
          <Form.Item label="Agent 名称" required>
            <Input
              value={agentDraft.name || ''}
              onChange={(e) => setAgentDraft({ ...agentDraft, name: e.target.value })}
              aria-label="Agent 名称"
              placeholder="例如 Claude Code"
            />
          </Form.Item>
          <Form.Item label="技能目录" required>
            <Input
              value={agentDraft.path || ''}
              onChange={(e) => setAgentDraft({ ...agentDraft, path: e.target.value })}
              aria-label="技能目录"
              placeholder="~/.your-agent/skills"
            />
          </Form.Item>
        </Form>
      </Drawer>
    </div>
  );
}

createRoot(document.getElementById('root')!).render(
  <ConfigProvider
    locale={zhCN}
    theme={{
      token: {
        colorPrimary: '#26735b',
        colorSuccess: '#26735b',
        colorInfo: '#26735b',
        colorWarning: '#b77920',
        colorBgBase: '#fcfdfc',
        colorBgContainer: '#fcfdfc',
        colorBgLayout: '#f7f9f8',
        colorText: '#28352f',
        colorTextSecondary: '#657169',
        colorBorder: '#dce3df',
        colorBorderSecondary: '#eaf0ec',
        borderRadius: 7,
        fontSize: 14,
        controlHeight: 36,
        motion: false,
        fontFamily:
          '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif',
      },
      components: {
        Menu: {
          itemHeight: 42,
          itemMarginInline: 10,
          itemBorderRadius: 7,
          itemSelectedBg: '#e8f1ec',
          itemSelectedColor: '#21634e',
          iconSize: 17,
        },
        Table: {
          headerBg: '#f8faf9',
          headerColor: '#657169',
          headerSplitColor: 'transparent',
          rowHoverBg: '#f5f9f6',
          cellPaddingBlock: 13,
          cellPaddingInline: 16,
        },
        Tabs: { horizontalMargin: '0 0 0 0', itemColor: '#77827b', titleFontSize: 14 },
        Drawer: { footerPaddingBlock: 16, footerPaddingInline: 24 },
        Button: { primaryShadow: 'none' },
        Tag: { defaultBg: '#f1f4f2', defaultColor: '#627168' },
      },
    }}
  >
    <App>
      <Preview />
    </App>
  </ConfigProvider>,
);
