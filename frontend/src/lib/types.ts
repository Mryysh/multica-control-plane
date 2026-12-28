export type Page =
  | "overview"
  | "members"
  | "agents"
  | "workspaces"
  | "projects"
  | "runtimes"
  | "clients"
  | "stats"
  | "runs"
  | "prices"
  | "audit"
  | "ops"
export type StatsTab = "usage" | "errors";

export type CountPair = { total: number; active: number };

/** 任务（Multica 的 issue）：总数是存量，created / done 看窗口。 */
export type IssueTotals = { total: number; created: number; done: number; daily?: IssueDay[] };
/** 每日新建任务数：存量没有时间维度，只有新建的量能画趋势线。 */
export type IssueDay = { date: string; created: number };

export type DailyUsage = {
  date: string;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  cost_usd: number;
  cost_input_usd: number;
  cost_output_usd: number;
  cost_cache_read_usd: number;
  cost_cache_write_usd: number;
  cache_savings_usd: number;
  tasks: number;
  cancelled_tasks: number;
  run_seconds: number;
  failed_tasks: number;
  /** 仅按周折叠时有值：这一周实际覆盖了几天。不足 7 天时图表画成半透明并标注。 */
  days_covered?: number;
};

/** 缺价目的用量标识，以及它名下仍未报价的 Token 量；按 Token 从多到少排。 */
export type UnmappedModel = {
  key: string;
  tokens: number;
  /** 未映射的性质：model 待补价型号、unreported 模型名未上报、gateway 网关路由分组。 */
  kind?: "model" | "unreported" | "gateway" | string;
  /** 机器提议的候选价目行（按相似度），点「采用」才写别名。 */
  candidates?: { price_key: string; why: string; score?: number }[];
  /** 已标记为「不计价」：仍在未映射清单里，但不计入缺价目提醒。 */
  ignored?: boolean;
};

export type UsageTotals = {
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  cost_usd: number;
  cost_usd_ticks: number;
  cache_savings_usd: number;
  uncosted_tokens: number;
  unmapped_models?: UnmappedModel[];
  tasks_without_usage: number;
  tasks: number;
  cancelled_tasks: number;
  run_seconds: number;
  failed_tasks: number;
};

export type DailyModelUsage = {
  date: string;
  model: string;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  cost_usd: number;
};

export type NamedUsage = {
  id?: string;
  name: string;
  workspace?: string;
  total_tokens: number;
  cost_usd: number;
  tasks: number;
  cancelled_tasks: number;
  run_seconds: number;
  failed_tasks: number;
  /** 已结束但没上报用量的运行数；大于 0 时 Token / 费用只是下限。 */
  tasks_without_usage?: number;
};

export type PriceHit = {
  usage_key: string;
  catalog_key: string;
  how: string;
  source: string;
  input: number;
  output: number;
  cache_read: number;
  cache_write: number;
  /** 命中的价目行被人工标为「已确认免费」：费用本来就是 0。 */
  free?: boolean;
  tokens: number;
};

export type SquadMemberUsage = {
  squad_id: string;
  agent_id: string;
  agent_name: string;
  workspace?: string;
  total_tokens: number;
  cost_usd: number;
  run_seconds: number;
  tasks: number;
  failed_tasks: number;
  cancelled_tasks: number;
  tasks_without_usage: number;
  /** 该成员是否是所在小队的队长（squad.leader_id）。 */
  is_leader?: boolean;
};

export type UsageReport = {
  active_window_days: number;
  totals: UsageTotals;
  previous?: UsageTotals;
  generated_at?: string;
  daily: DailyUsage[];
  daily_models?: DailyModelUsage[];
  by_workspace: NamedUsage[];
  by_agent: NamedUsage[];
  by_user: NamedUsage[];
  by_model: NamedUsage[];
  by_provider: NamedUsage[];
  by_project: NamedUsage[];
  by_squad: NamedUsage[];
  squad_members?: SquadMemberUsage[];
  by_runtime: NamedUsage[];
  by_task: TaskUsage[];
  issues: IssueTotals;
  unmapped_models?: UnmappedModel[];
  price_hits?: PriceHit[];
  /** 按「按模型」维度的名称给出价格状态：priced / free / unpriced。 */
  model_price_states?: Record<string, string>;
  tasks_without_usage: number;
  runtime: {
    total: number;
    registrations?: number;
    online: number;
    offline: number;
    local: number;
    cloud_service: number;
    cloud: number;
    cache_hit_rate: number;
    by_provider: { name: string; count: number; cache_hit_rate?: number }[];
  };
  duration_buckets: { key: string; label: string; count: number; seconds: number }[];
};

export type Overview = {
  active_window_days: number;
  workspaces: CountPair;
  projects: CountPair;
  agents: CountPair;
  members: CountPair;
  progress: IssueProgress;
};

/** 跨项目 / 跨工作区的任务进度合计，口径与项目页一致。 */
export type IssueProgress = {
  scope: number;
  completed: number;
  started: number;
  unstarted: number;
  cancelled: number;
  percent: number;
};

/** 失败原因分类：与 Multica 统计页同一套七类。 */
export type FailureClass = "auth" | "rate_limit" | "timeout" | "provider" | "runtime" | "agent" | "other";

/** 某一天的错误：failed 是失败次数，total 是完成 + 失败（不含主动取消）。 */
export type FailureDay = {
  date: string;
  failed: number;
  total: number;
  classes: Record<string, number>;
};

export type FailureClassCount = { name: string; count: number };
export type FailureReasonCount = { name: string; class: FailureClass; count: number };

/** 一个智能体的失败情况；classes 用于分段条。 */
export type AgentFailure = {
  agent_id: string;
  agent_name: string;
  workspace: string;
  failed: number;
  total: number;
  classes: Record<string, number>;
};

export type SquadFailure = {
  squad_id: string;
  squad_name: string;
  workspace: string;
  failed: number;
  total: number;
  classes: Record<string, number>;
};

export type ErrorReport = {
  active_window_days: number;
  generated_at?: string;
  totals: { failed: number; total: number };
  daily: FailureDay[];
  classes: FailureClassCount[];
  reasons: FailureReasonCount[];
  by_agent: AgentFailure[];
  by_squad?: SquadFailure[];
};

export type TaskUsage = {
  task_id: string;
  agent_name: string;
  workspace: string;
  project?: string;
  provider: string;
  model: string;
  total_tokens: number;
  cost_usd: number;
  run_seconds: number;
  status: string;
  failed?: boolean;
  started_at: string;
};

export type WorkspaceRow = {
  id: string;
  name: string;
  slug: string;
  project_count: number;
  agent_count: number;
  member_count: number;
  issue_count: number;
  recent_issues: number;
  recent_runs: number;
  last_task_at?: string | null;
  active: boolean;
};

export type ProjectRow = {
  id: string;
  title: string;
  status: string;
  workspace: string;
  issue_count: number;
  /** scope = 总数 - 已取消，是完成度分母；percent 与 multica 官方进度同口径。 */
  scope: number;
  completed: number;
  percent: number;
  start_date: string;
  due_date: string;
  updated_at: string;
  active: boolean;
};

/** scope = 总数 - 已取消，是完成度分母；percent 与 multica 官方进度同口径。 */
export type ProjectProgress = IssueProgress & { unit: string };

export type ProjectProgressPoint = {
  date: string;
  scope: number;
  started: number;
  completed: number;
};

export type ProjectProgressForecast = {
  completion_date: string;
  weekly_velocity: number;
};

export type ProjectProgressAssignee = {
  assignee_type: string;
  assignee_id: string;
  name: string;
  scope: number;
  completed: number;
  started: number;
};

export type ProjectProgressLabel = {
  label_id: string;
  name: string;
  color: string;
  scope: number;
  completed: number;
  started: number;
};

export type ProjectProgressReport = {
  progress: ProjectProgress;
  by_assignee: ProjectProgressAssignee[];
  by_label: ProjectProgressLabel[];
  history: ProjectProgressPoint[];
  /** 历史不足一周、速度为 0 或已全部完成时为 null。 */
  forecast: ProjectProgressForecast | null;
};

export type AgentRow = {
  id: string;
  name: string;
  /** 去掉所有者前缀后的显示名（可选扩展字段，上游为空）。 */
  diy_name?: string;
  owner_name?: string;
  owner_oa_account?: string;
  workspace_id: string;
  workspace: string;
  /** 智能体配置的模型；为空表示由运行时默认决定。 */
  model?: string;
  /** 创建来源模板名；老库未迁移来源字段时为空。 */
  template_name?: string;
  runtime_name: string;
  runtime_mode?: string;
  runtime_provider: string;
  runtime_status: string;
  last_seen_at?: string | null;
  /** 最近一次已开始的运行结束时间（不限窗口）。 */
  last_run_at?: string | null;
  /** 以下为窗口内指标，口径与统计页「按智能体」一致。 */
  tasks: number;
  completed_tasks: number;
  failed_tasks: number;
  cancelled_tasks: number;
  tasks_without_usage: number;
  run_seconds: number;
  total_tokens: number;
  cost_usd: number;
  active: boolean;
  labels?: string[];
  skills?: string[];
  mcp_servers?: string[];
  squads?: string[];
};

export type MemberRow = {
  id: string;
  name: string;
  email: string;
  /** 可选的姓名拆分列（上游为空）。 */
  chinese_name?: string;
  oa_account?: string;
  role: string;
  owner_seats: number;
  admin_seats: number;
  member_seats: number;
  workspace_count: number;
  workspace_names?: string[];
  issue_created: number;
  issue_done: number;
  task_count: number;
  task_failed: number;
  created_at?: string;
  active: boolean;
};

export type MemberDay = { date: string; created: number; done: number };
export type MemberAgent = { id?: string; name: string; count: number; scope?: "owned" | "public" | string };
export type MemberIssue = { title: string; status: string; priority: string; due_date: string };
/** 运维实时监控：窗口内运行量、失败率与耗时分位（只数完成 + 失败）。 */
export type MonitorDay = {
  date: string;
  runs: number;
  failed: number;
  p50_seconds: number;
  p95_seconds: number;
};

export type RunMonitor = {
  active_window_days: number;
  generated_at: string;
  totals: {
    runs: number;
    failed: number;
    agents: number;
    workspaces: number;
    p50_seconds: number;
    p95_seconds: number;
    avg_seconds: number;
  };
  daily: MonitorDay[];
};

/** 已完成任务按 assignee 归因：self 是本人/名下智能体，other 是别人，unassigned 是没指派。 */
export type MemberDoneBy = { self: number; other: number; unassigned: number };
export type MemberBoard = {
  id: string;
  name: string;
  total: number;
  done: number;
  open: number;
  overdue: number;
  done_by: MemberDoneBy;
  by_status: { name: string; count: number }[];
  by_priority: { name: string; count: number }[];
  by_agent: MemberAgent[];
  daily: MemberDay[];
  due_soon: MemberIssue[];
};

/** 运行时：执行智能体的本机 / 云端进程（Multica 的 agent_runtime）。 */
export type RuntimeRow = {
  id: string;
  name: string;
  workspace_id: string;
  workspace: string;
  owner_id?: string;
  owner?: string;
  provider: string;
  mode: string;
  /** 展示用部署类型：local 本地、cloud_service 云服务、cloud 云端。 */
  deploy?: string;
  status: string;
  device?: string;
  version?: string;
  /** agent 自己的 CLI 工具版本（Claude Code / Codex / Cursor…）；version 是 Multica 守护进程版本。 */
  tool_version?: string;
  daemon_id?: string;
  /** 自定义运行时配置（runtime_profile）的 ID；内置运行时为空。 */
  profile_id?: string;
  /** 自定义名称去掉所有者前缀后的显示名（可选扩展字段，上游为空）。 */
  custom_diy_name?: string;
  /** 私有运行时额外共享的成员 ID 与姓名。 */
  shared_with?: string[];
  shared_with_names?: string[];
  /** 运行时级并发上限；0 表示不限。 */
  max_concurrent_tasks?: number;
  /** 主服务记录的最新订阅额度快照（仅 Claude Code / Codex 会回报）。 */
  rate_limits?: RuntimeRateLimits | null;
  visibility?: string;
  last_seen_at?: string | null;
  created_at: string;
  agent_count: number;
  total_tokens: number;
  cost_usd: number;
  run_seconds: number;
  tasks: number;
  failed_tasks: number;
  tasks_without_usage: number;
};

export type RuntimeSummary = {
  total: number;
  registrations?: number;
  online: number;
  offline: number;
  local: number;
  /** 托管运行时：runtime_mode 为 cloud_service。 */
  cloud_service: number;
  cloud: number;
  active: number;
};

export type RuntimeList = {
  active_window_days: number;
  summary: RuntimeSummary;
  items: RuntimeRow[];
};

/**
 * 守护进程版本分布时间线。
 *
 * 主服务的 agent_runtime.metadata 每次注册被整体覆盖，库里没有版本变更历史，
 * 所以历史只能由看板按天采样（daemon_version_snapshot）。snapshot_days 为 0
 * 表示还没有历史，界面不能把单日数据读成趋势。
 */
export type DaemonVersionPoint = {
  date: string;
  version: string;
  count: number;
};

export type DaemonVersionDay = {
  date: string;
  total: number;
  versions: DaemonVersionPoint[];
};

export type DaemonVersionCurrent = {
  version: string;
  count: number;
  active: number;
};

export type DaemonVersionTimeline = {
  days: DaemonVersionDay[];
  versions: string[];
  snapshot_days: number;
  current: DaemonVersionCurrent[];
  collected_at?: string;
};

/** 运行记录页的一行：窗口内有运行记录的任务。 */
export type RunIssueRow = {
  issue_id: string;
  identifier: string;
  title: string;
  workspace: string;
  project?: string;
  agent?: string;
  runs: number;
  failed: number;
  cancelled: number;
  run_seconds: number;
  last_run_at: string;
};

export type RunSummary = {
  runs: number;
  failed: number;
  cancelled: number;
  run_seconds: number;
  clean_tasks: number;
};

export type RunList = {
  active_window_days: number;
  total?: number;
  summary?: RunSummary;
  items: RunIssueRow[];
};

export type RunCost = {
  input: number;
  output: number;
  cache_read: number;
  cache_write: number;
  total: number;
};

export type RunModelUsage = {
  provider: string;
  model: string;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  cost_usd: number;
  unpriced?: boolean;
};

export type TaskRun = {
  run_id: string;
  agent_id?: string;
  agent: string;
  status: string;
  failure_reason?: string;
  trigger?: string;
  started_at: string;
  completed_at: string;
  run_seconds: number;
  has_usage: boolean;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  cost_usd: number;
  cost_breakdown: RunCost;
  cache_savings_usd: number;
  cache_hit_rate: number;
  models: RunModelUsage[];
  unpriced_models?: string[];
};

export type RunTotals = {
  runs: number;
  failed: number;
  cancelled: number;
  runs_without_usage: number;
  run_seconds: number;
  elapsed_seconds: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  cost_usd: number;
  cost_breakdown: RunCost;
  cache_savings_usd: number;
  cache_hit_rate: number;
  unpriced_models?: string[];
};

export type IssueRunDetail = {
  issue_id: string;
  identifier: string;
  title: string;
  workspace: string;
  project?: string;
  totals: RunTotals;
  runs: TaskRun[];
};

/** 全局搜索结果；type 决定跳到哪一页。 */
export type SearchHit = {
  type: "workspace" | "agent" | "member" | "project" | string;
  id: string;
  name: string;
  subtitle: string;
};

/** 热力图一格：某个自然日的费用与 Token。 */
export type HeatCell = { date: string; cost_usd: number; total_tokens: number };

export type RuntimeDetail = RuntimeRow & {
  cache_savings_usd: number;
  cache_hit_rate: number;
  /** 紧邻当前窗口之前的等长窗口费用，用于 KPI 环比；为 0 时前端不显示涨跌幅。 */
  prev_cost_usd: number;
  daily: DailyUsage[];
  /** 窗口内「日期 × 模型」明细，对应上游运行时详情的「每日明细表」。 */
  daily_models: DailyModelUsage[];
  heatmap: HeatCell[];
  by_agent: NamedUsage[];
  by_model: NamedUsage[];
  /** 窗口内按 Asia/Shanghai 小时分布（固定 24 桶，0..23，无用量为 0）。 */
  by_hour: HourUsage[];
  /** 此刻已派发 / 运行中 / 等待本地目录的任务数，用于对照并发上限。 */
  running_tasks: number;
};

/** 运行时订阅额度窗口（对齐主服务 runtime_rate_limit.snapshot）。 */
export type RuntimeRateLimitWindowKind = "session" | "weekly" | "weekly_opus" | "weekly_sonnet" | "other";
export type RuntimeRateLimitStatus = "allowed" | "warning" | "rejected" | "";

export type RuntimeRateLimitWindow = {
  kind: RuntimeRateLimitWindowKind;
  /** 0-100，可能略超 100；CLI 未上报时缺省。 */
  used_percent?: number;
  /** 0 表示未知。 */
  window_minutes: number;
  resets_at?: string;
  status: RuntimeRateLimitStatus;
};

export type RuntimeRateLimits = {
  plan_type: string;
  status: RuntimeRateLimitStatus;
  windows: RuntimeRateLimitWindow[];
  credits?: { has_credits: boolean; unlimited: boolean; balance: string };
  observed_at: string;
};

/** 某个小时内的用量与费用拆分，字段与 DailyUsage 同名，图表复用同一套分段。 */
export type HourUsage = {
  hour: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  cost_usd: number;
  cost_input_usd: number;
  cost_output_usd: number;
  cost_cache_read_usd: number;
  cost_cache_write_usd: number;
};

/** 客户端活跃汇总：数据源 client_usage_daily，日期按 UTC 自然日。 */
export type ClientUsageTotals = {
  active_users: number;
  /** install_id 去重数：接口保留，页面不再展示（口径噪声大，与按人构成不一致）。 */
  active_installs: number;
  web_users: number;
  desktop_users: number;
  /** 按成员去重后的互斥构成：仅 Web / 双端 / 仅桌面端，三者之和 = active_users。 */
  web_only_users: number;
  both_users: number;
  desktop_only_users: number;
  rows: number;
  latest_active_at?: string | null;
};

export type ClientUsageDay = {
  date: string;
  users: number;
  web_users: number;
  desktop_users: number;
  /** 当天按成员去重后的互斥构成：仅 Web / 双端 / 仅桌面端，三者之和 = users。 */
  web_only: number;
  both: number;
  desktop_only: number;
  /** 当天按 install_id 去重数；接口保留，页面不再展示。 */
  installs: number;
};

export type ClientUsageBreakdown = { name: string; users: number; rows: number };

export type ClientVersionStatus = "latest" | "outdated" | "unknown";

export type ClientVersionRow = {
  client_type: string;
  version: string;
  /** 按成员窗口内最后使用的版本归属；同一成员每个端只计一次，可按端加总为活跃成员。 */
  users: number;
  /** 窗口内该版本出现的活跃记录数（保留历史使用量）。 */
  rows: number;
  status: ClientVersionStatus;
  last_active_at?: string | null;
};

export type ClientUserRow = {
  user_id: string;
  name: string;
  email?: string;
  oa_account?: string;
  active_days: number;
  /** 窗口内按 install_id 去重数；接口保留，页面不再展示。 */
  installs: number;
  web_days: number;
  desktop_days: number;
  last_active_at?: string | null;
  web_version?: string;
  web_os?: string;
  web_outdated?: boolean;
  desktop_version?: string;
  desktop_os?: string;
  desktop_outdated?: boolean;
  workspaces?: string[];
  probe_attempts?: number;
  probe_errors?: number;
};

export type ClientProbeSummary = {
  attempts: number;
  success: number;
  error: number;
  success_rate: number;
};

export type ClientUsageReport = {
  active_window_days: number;
  generated_at?: string;
  totals: ClientUsageTotals;
  daily: ClientUsageDay[];
  by_os: ClientUsageBreakdown[];
  by_version: ClientVersionRow[];
  /** 各端窗口内观察到的最高可比较版本；旧库/无数据时可能缺省。 */
  latest_versions?: Record<string, string>;
  by_user: ClientUserRow[];
  probe: ClientProbeSummary;
};

export type Price = {
  key: string;
  input: number;
  output: number;
  cache_read: number;
  cache_write: number;
  /** 人工确认这一行是免费的（四段单价必须都是 0）；不标的 0 价行只说明「现在是 0」。 */
  is_free?: boolean;
  source?: string;
  updated_at?: string;
  updated_by?: string;
};

/** 显式别名：把用量侧上报的用量名绑到一条已存在的价目行，估算时按那一行计价。 */
export type PriceAlias = {
  usage_key: string;
  price_key: string;
  note?: string;
  created_at?: string;
  created_by?: string;
};

/** 价目「不计价」清单里的一条：用量名确认无需计价，不计入缺价目提醒。 */
export type PriceIgnore = {
  usage_key: string;
  note?: string;
  created_at?: string;
  created_by?: string;
};

export type FeedbackAction = {
  key: string;
  label: string;
  status?: string;
  accept?: boolean;
  kind?: string;
};

export type FeedbackRow = {
  id: string;
  user_name: string;
  user_email: string;
  workspace?: string;
  message: string;
  url?: string;
  platform?: string;
  version?: string;
  os?: string;
  created_at: string;
  status?: string;
  status_label?: string;
  handler?: string;
  note?: string;
  actions?: FeedbackAction[];
};

export type FeedbackEvent = {
  id: number;
  feedback_id: string;
  from_status?: string;
  to_status: string;
  actor: string;
  note?: string;
  created_at: string;
};

export type FeedbackList = {
  items: FeedbackRow[];
  total: number;
  limit: number;
  offset: number;
  statuses?: { code: string; label: string; terminal?: boolean }[];
};

export type AuthConfig = {
  password: boolean;
  oidc: { enabled: boolean };
};

/** 看板内的最小角色：平台管理员可写，只读运营只能看统计数据。 */
export type Role = "admin" | "operator";

export type Me = {
  user: string;
  role: Role;
  role_label?: string;
  entry?: string;
};

/** 运维视图的状态词，与服务端 store.OpsStatus* 一致。 */
export type OpsStatus = "ok" | "warn" | "bad" | "unknown";

export type OpsCheck = { key: string; label: string; status: OpsStatus; detail: string };

export type OpsInstance = {
  name: string;
  role: "multica" | "dashboard" | string;
  status: OpsStatus;
  summary: string;
  checked_at: string;
  latency_ms: number;
  checks: OpsCheck[];
};

/** 排队最久的一条任务的上下文（只读展示，用于定位是谁的任务在等）。 */
export type OpsQueueTask = {
  id: string;
  agent_id: string;
  agent_name: string;
  workspace_id?: string;
  workspace_name: string;
  issue_title?: string;
  created_at: string;
};

export type OpsQueue = {
  status: OpsStatus;
  summary: string;
  hint: string;
  queued: number;
  /** 排队超过 15 分钟仍未被领取的滞留任务数。 */
  stale: number;
  dispatched: number;
  running: number;
  oldest_wait_seconds: number;
  oldest_dispatch_seconds: number;
  observed_at: string;
  oldest_task?: OpsQueueTask;
};

/** 数据新鲜度：watermark 是源数据高水位，collected_at 只对汇总任务有意义。 */
export type OpsFreshness = {
  key: string;
  label: string;
  feeds: string;
  source: string;
  kind: "collected" | "direct" | string;
  status: OpsStatus;
  watermark: string | null;
  collected_at: string | null;
  lag_seconds: number;
  detail: string;
  /** 采集任务写下的最近一次错误，只在诊断区展示。 */
  error?: string;
};

export type OpsConsistency = {
  hours: number;
  hourly_tokens: number;
  raw_tokens: number;
  /** 汇总表相对原始明细的偏差百分比（绝对值）。 */
  deviation: number;
  status: OpsStatus;
  detail: string;
};

export type OpsDimensionCheck = {
  key: string;
  label: string;
  tokens: number;
  /** 与明细总量之差：多计为正、少计为负。 */
  diff: number;
};

export type OpsCrossDimension = {
  hours: number;
  total_tokens: number;
  status: OpsStatus;
  detail: string;
  dimensions: OpsDimensionCheck[];
};

export type OpsView = {
  generated_at: string;
  instances: { status: OpsStatus; items: OpsInstance[] };
  queue: OpsQueue;
  freshness: { status: OpsStatus; summary: string; items: OpsFreshness[] };
  consistency: OpsConsistency;
  cross_dimension?: OpsCrossDimension;
};

export type FilterProject = {
  id: string;
  name: string;
  workspace_id?: string;
  workspace?: string;
};

export type FilterSquad = {
  id: string;
  name: string;
  workspace_id?: string;
  workspace?: string;
  archived?: boolean;
};

export type FilterOptions = {
  projects: FilterProject[];
  squads: FilterSquad[];
};
