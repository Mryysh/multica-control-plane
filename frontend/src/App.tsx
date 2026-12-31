import { useEffect, useRef, useState } from "react";
import {
  Activity,
  BarChart3,
  Bot,
  Boxes,
  Calendar,
  ChartPie,
  Check,
  ChevronDown,
  CircleDollarSign,
  FolderKanban,
  Laptop,
  LayoutDashboard,
  Link2,
  Menu,
  ListTree,
  RefreshCw,
  ScrollText,
  Server,
  ShieldCheck,
  Users,
  X,
  type LucideIcon,
} from "lucide-react";
import { api, getJSON, setUnauthorizedHandler, watchGeneratedAt } from "./lib/api";
import { fmtClock } from "./lib/format";
import type { AuthConfig, FilterOptions, Me, Page, StatsTab, WorkspaceRow } from "./lib/types";
import { CommandPalette, type CommandItem } from "./components/command-palette";
import { Button, btnClass } from "./components/button";
import { Skeleton, TIME_RANGES } from "./components/ui";
import { ReportFilterControls } from "./components/report-filters";
import { Tabs } from "./components/tabs";
import { UserMenu, type ThemeMode } from "./components/user-menu";
import { LoginPage } from "./pages/login";
import { lazy, Suspense } from "react";
import { PAGE_META } from "./pages/meta";
import { t } from "./i18n";

// 页面按需加载：首屏只带总览，其余页面切到才下载。
const AgentsPage = lazy(() => import("./pages/agents").then((m) => ({ default: m.AgentsPage })));
const AuditPage = lazy(() => import("./pages/audit").then((m) => ({ default: m.AuditPage })));
const ClientsPage = lazy(() => import("./pages/clients").then((m) => ({ default: m.ClientsPage })));
const ErrorsPage = lazy(() => import("./pages/errors").then((m) => ({ default: m.ErrorsPage })));
const MembersPage = lazy(() => import("./pages/members").then((m) => ({ default: m.MembersPage })));
const OpsPage = lazy(() => import("./pages/ops").then((m) => ({ default: m.OpsPage })));
const OverviewPage = lazy(() => import("./pages/overview").then((m) => ({ default: m.OverviewPage })));
const PricesPage = lazy(() => import("./pages/prices").then((m) => ({ default: m.PricesPage })));
const ProjectsPage = lazy(() => import("./pages/projects").then((m) => ({ default: m.ProjectsPage })));
const RuntimesPage = lazy(() => import("./pages/runtimes").then((m) => ({ default: m.RuntimesPage })));
const RunsPage = lazy(() => import("./pages/runs").then((m) => ({ default: m.RunsPage })));
const UsagePage = lazy(() => import("./pages/usage").then((m) => ({ default: m.UsagePage })));
const WorkspacesPage = lazy(() => import("./pages/workspaces").then((m) => ({ default: m.WorkspacesPage })));

// 一级导航按任务域分组：统计分析看数、AI 资源管理管分发、平台运营管权限与价格、运行监控看服务状态。
// 「设置」不再单设一组——权限、价格、反馈各有归属，避免什么都往里塞。
// 页面键与 URL 不变，避免破坏旧链接。
// 每个入口都有图标：分组标题与子项同一套尺寸，避免出现「有的有图标、有的只有圆点」。
const STATS_NAV: Array<[Page, string]> = [
  ["stats", t("统计")],
  ["runs", t("运行记录")],
  ["members", t("成员")],
  ["agents", t("智能体")],
  ["workspaces", t("工作区")],
  ["projects", t("项目")],
  ["runtimes", t("运行时")],
  ["clients", t("客户端")],
];
const PLATFORM_NAV: Array<[Page, string]> = [
  ["prices", t("模型价目")],
  ["audit", t("操作日志")],
];
// 这一页只读：服务、队列、失败运行与数据更新，不提供重试/取消/升级，所以叫「运行监控」而不是「运维」。
const OBSERVABILITY_NAV: Array<[Page, string]> = [["ops", t("运行监控")]];
const ADMIN_NAV: Page[] = ["ops", "prices", "audit"];
const STATS_PAGES = STATS_NAV.map(([page]) => page);

// 每个页面一个图标；分组标题另有自己的图标，避免子项只剩圆点。
const NAV_ICON: Partial<Record<Page, LucideIcon>> = {
  stats: BarChart3,
  members: Users,
  agents: Bot,
  workspaces: Boxes,
  projects: FolderKanban,
  runtimes: Server,
  clients: Laptop,
  runs: ListTree,
  prices: CircleDollarSign,
  audit: ScrollText,
  ops: Activity,
};

type NavItem = {
  page: Page;
  label: string;
  icon?: LucideIcon;
  matches: Page[];
};

type NavGroup = {
  id: string;
  label?: string;
  icon?: LucideIcon;
  items: NavItem[];
  adminOnly?: boolean;
};

// 参考成熟 SaaS 控制台：分组可见、子项可扫读，不把全部入口平铺，也不把子项藏进页内标签。
const NAV_GROUPS: NavGroup[] = [
  {
    id: "overview",
    items: [{ page: "overview", label: t("总览"), icon: LayoutDashboard, matches: ["overview"] }],
  },
  {
    id: "analytics",
    label: t("统计分析"),
    icon: ChartPie,
    items: STATS_NAV.map(([page, label]) => ({ page, label, icon: NAV_ICON[page], matches: [page] })),
  },
  {
    id: "platform",
    label: t("治理"),
    icon: ShieldCheck,
    adminOnly: true,
    items: PLATFORM_NAV.map(([page, label]) => ({ page, label, icon: NAV_ICON[page], matches: [page] })),
  },
  {
    id: "observability",
    adminOnly: true,
    items: OBSERVABILITY_NAV.map(([page, label]) => ({ page, label, icon: NAV_ICON[page], matches: [page] })),
  },

];

// 当前页面属于导航里的哪个分组：切页时用它把对应分组展开（初始与浏览器后退也要覆盖）。
function groupIdOfPage(page: Page) {
  return NAV_GROUPS.find((group) => group.items.some((item) => item.matches.includes(page)))?.id;
}

const COMMAND_ITEMS: CommandItem[] = [
  { page: "overview", label: t("总览"), group: t("导航") },
  ...STATS_NAV.map(([page, label]) => ({ page, label, group: t("统计分析") })),
  ...OBSERVABILITY_NAV.map(([page, label]) => ({ page, label, group: t("运行监控") })),
  ...PLATFORM_NAV.map(([page, label]) => ({ page, label, group: t("治理") })),
];

// 登录是独立页面：未登录访问任何页面都换到 /login，登录后再回看板。
const LOGIN_PATH = "/login";

// 合法页面以 PAGE_META 为准：统计页的用量 / 错误页签不单列侧栏入口。
const PAGES = Object.keys(PAGE_META) as Page[];

function isPage(v: string | null): v is Page {
  return !!v && PAGES.includes(v as Page);
}

// 旧的「访问控制」独立页已并回平台管理，旧链接直接落到平台管理；
// 原用量 / 错误两个独立页并入统计页的两个页签，旧链接保留并按原页签打开。
const LEGACY_PAGES: Record<string, Page> = { usage: "stats", errors: "stats" };

function statsTabOf(raw: string | null, params: URLSearchParams): StatsTab {
  if (raw === "errors") return "errors";
  if (raw === "usage") return "usage";
  return params.get("tab") === "errors" ? "errors" : "usage";
}

function pageOf(raw: string | null): Page {
  if (!raw) return "overview";
  const mapped = LEGACY_PAGES[raw] ?? raw;
  return isPage(mapped) ? mapped : "overview";
}

// 状态写进 URL：刷新不丢，链接能直接发给别人（不引入路由库）。
function urlFor(page: Page, days: number, q: string, tab: StatsTab = "usage", extra?: Record<string, string>) {
  const params = new URLSearchParams();
  params.set("p", page);
  params.set("days", String(days));
  if (q.trim()) params.set("q", q.trim());
  if (page === "stats" && tab === "errors") params.set("tab", "errors");
  for (const [key, value] of Object.entries(extra || {})) {
    if (value) params.set(key, value);
  }
  return `/?${params.toString()}`;
}

// 时区标签：与上游 useDataFreshness 同一套写法——Intl 的 shortOffset 会给出
// 「GMT+8」这种偏移量写法，而不是 IANA 名。统计窗口按上海自然日折算，
// 标签取 Asia/Shanghai 的偏移量，与后端 window.go 的折日基准一致。
// Intl 对无法识别的时区名会抛错，页头标签不值得为此让整页挂掉，所以兜住。
const tzLabel = (() => {
  try {
    return (
      new Intl.DateTimeFormat(undefined, { timeZone: "Asia/Shanghai", timeZoneName: "shortOffset" })
        .formatToParts(new Date())
        .find((p) => p.type === "timeZoneName")?.value ?? null
    );
  } catch {
    return null;
  }
})();

// 复制当前页面链接：URL 已包含页面、时间范围与页内筛选（p / days / q / dim 等），
// 便于把同一视图直接发给同事（交互参考 Grafana 的 Share link）。
function CopyLinkButton() {
  const [status, setStatus] = useState<"idle" | "ok" | "fail">("idle");
  const timer = useRef<number | null>(null);
  useEffect(
    () => () => {
      if (timer.current) window.clearTimeout(timer.current);
    },
    [],
  );
  function flash(next: "ok" | "fail") {
    setStatus(next);
    if (timer.current) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setStatus("idle"), 2000);
  }
  async function copy() {
    const url = location.href;
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(url);
      } else {
        // 非 HTTPS 环境没有 Clipboard API，降级用临时文本框复制。
        const ta = document.createElement("textarea");
        ta.value = url;
        ta.setAttribute("readonly", "");
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        const ok = document.execCommand("copy");
        document.body.removeChild(ta);
        if (!ok) throw new Error("copy failed");
      }
      flash("ok");
    } catch {
      flash("fail");
    }
  }
  const label = status === "ok" ? t("已复制") : status === "fail" ? t("复制失败") : t("复制链接");
  return (
    <Button variant="ghost" size="md" onClick={copy} title={t("复制当前页面链接")} aria-label={t("复制当前页面链接")}>
      {status === "ok" ? <Check className="size-3.5 text-success" /> : <Link2 className="size-3.5" />}
      <span className={status === "ok" ? "text-success" : status === "fail" ? "text-destructive" : ""}>{label}</span>
    </Button>
  );
}

export function App() {
  const initial = new URLSearchParams(location.search);
  const initialDays = Number(initial.get("days"));
  const [page, setPage] = useState<Page>(() => pageOf(initial.get("p")));
  const [statsTab, setStatsTab] = useState<StatsTab>(() => statsTabOf(initial.get("p"), initial));
  const [days, setDays] = useState(() => (TIME_RANGES.some((r) => r.days === initialDays) ? initialDays : 30));
  const [query, setQuery] = useState(() => initial.get("q") || "");
  const [projectId, setProjectId] = useState(() => initial.get("project_id") || "");
  const [squadId, setSquadId] = useState(() => initial.get("squad_id") || "");
  const [workspaceId, setWorkspaceId] = useState(() => initial.get("workspace_id") || "");
  const [workspaceOption, setWorkspaceOption] = useState<{ id: string; name: string } | null>(null);
  const workspaceName = workspaceOption?.id === workspaceId ? workspaceOption.name : "";
  const [reportFilterOptions, setReportFilterOptions] = useState<FilterOptions | null>(null);
  const [rangeOpen, setRangeOpen] = useState(false);
  // 分组默认展开「分析」「平台运营」，其余按需展开；停在其他分组的页面时初始也展开对应分组。
  const [openGroups, setOpenGroups] = useState<string[]>(() => {
    const base = ["analytics", "platform"];
    const initialGroup = groupIdOfPage(pageOf(initial.get("p")));
    return initialGroup && !base.includes(initialGroup) ? [...base, initialGroup] : base;
  });
  const [commandOpen, setCommandOpen] = useState(false);
  // 自动刷新是个人偏好，存在本机。
  const [autoRefresh, setAutoRefresh] = useState(() => localStorage.getItem("autoRefresh") === "1");
  // 窄屏（<lg）侧栏以抽屉形式出现，桌面端始终展开
  const [navOpen, setNavOpen] = useState(false);
  // 主题三态：跟随系统时不写死偏好，系统深浅色变化即时生效。
  const [theme, setTheme] = useState<ThemeMode>(() => {
    const saved = localStorage.getItem("theme");
    return saved === "light" || saved === "dark" ? saved : "system";
  });
  const [systemDark, setSystemDark] = useState(() => window.matchMedia("(prefers-color-scheme: dark)").matches);
  // tick 与 bustTick 总是成对推进，合到一个状态里：定时器用函数式更新，
  // 不需要把 tick 写进 ref 或在渲染期间改 ref。
  const [reload, setReload] = useState({ tick: 0, bustTick: -1 });
  const tick = reload.tick;
  const bustTick = reload.bustTick;
  // 登录页：路径是 /login，或接口回了 401，或服务端登录失败跳回来（/?auth=1）。
  const [needLogin, setNeedLogin] = useState(() => location.pathname === LOGIN_PATH || initial.get("auth") === "1");
  // 登录前停在哪，登录后回哪；已经是 /login 就回看板首页。
  const [next, setNext] = useState(() =>
    location.pathname === LOGIN_PATH ? "/" : location.pathname + location.search,
  );
  const [loginFailed, setLoginFailed] = useState(() => initial.get("error") === "1");
  const [hint, setHint] = useState("");
  const [auth, setAuth] = useState<AuthConfig | null>(null);
  const [me, setMe] = useState<Me | null>(null);
  const [dataAt, setDataAt] = useState<string | null>(null);

  function gotoLogin(message: string, failed: boolean) {
    setHint(message);
    setLoginFailed(failed);
    setNeedLogin(true);
    if (location.pathname !== LOGIN_PATH) {
      setNext(location.pathname + location.search);
      history.replaceState({}, "", LOGIN_PATH);
    }
  }

  const dark = theme === "system" ? systemDark : theme === "dark";

  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const sync = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    mq.addEventListener("change", sync);
    return () => mq.removeEventListener("change", sync);
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    localStorage.setItem("theme", theme);
  }, [dark, theme]);

  useEffect(() => {
    localStorage.setItem("autoRefresh", autoRefresh ? "1" : "0");
  }, [autoRefresh]);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setCommandOpen((open) => !open);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => watchGeneratedAt(setDataAt), []);

  useEffect(() => {
    const onPop = () => {
      const params = new URLSearchParams(location.search);
      const p = params.get("p");
      const d = Number(params.get("days"));
      const nextPage = pageOf(p);
      setPage(nextPage);
      setStatsTab(statsTabOf(p, params));
      const groupId = groupIdOfPage(nextPage);
      if (groupId) setOpenGroups((prev) => (prev.includes(groupId) ? prev : [...prev, groupId]));
      setDays(TIME_RANGES.some((r) => r.days === d) ? d : 30);
      setQuery(params.get("q") || "");
      setProjectId(params.get("project_id") || "");
      setSquadId(params.get("squad_id") || "");
    };
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  useEffect(() => {
    setUnauthorizedHandler(() => {
      // 已在登录页时，启动请求 /api/me 的 401 是预期状态，不显示「已过期」错误。
      if (location.pathname !== LOGIN_PATH) gotoLogin(t("登录已过期，请重新登录。"), false);
    });
    let live = true;
    (async () => {
      const cfg = await api<AuthConfig>("/api/auth/config").catch(() => null);
      if (!live) return;
      setAuth(cfg);
      // 侧栏显示登录人；401 会把页面换到 /login。
      try {
        const r = await getJSON<Me>("/api/me");
        if (!live) return;
        setMe(r);
        if (r.user && r.user !== "unknown") {
          // 已经有会话还停在登录页，就回看板。
          if (location.pathname === LOGIN_PATH) {
            history.replaceState({}, "", "/");
            setNeedLogin(false);
          }
        }
      } catch {
        // 401 已由 unauthorized 处理器换到登录页
      }
    })();
    return () => {
      live = false;
    };
    // 只在启动时跑一次
  }, []);

  function syncURL(next: { page?: Page; days?: number; q?: string; tab?: StatsTab; extra?: Record<string, string> }) {
    const p = next.page ?? page;
    const d = next.days ?? days;
    const q = next.q ?? query;
    const tab = next.tab ?? statsTab;
    // 只有切换页面时才重置页内筛选参数（dim / filter / page 等）；切时间范围、改搜索词或切换统计页签时保留。
    if (next.page !== undefined && next.page !== page) {
      history.pushState({}, "", urlFor(p, d, q, tab, next.extra));
      return;
    }
    const params = new URLSearchParams(location.search);
    params.set("p", p);
    params.set("days", String(d));
    if (q.trim()) params.set("q", q.trim());
    else params.delete("q");
    if (p === "stats" && tab === "errors") params.set("tab", "errors");
    else params.delete("tab");
    for (const [key, value] of Object.entries(next.extra || {})) {
      if (value) params.set(key, value);
    }
    history.pushState({}, "", "/?" + params.toString());
  }

  function goto(nextPage: Page, q?: string, tab?: StatsTab, extra?: Record<string, string>) {
    // 普通切页清空上一页的搜索词；只有显式带词跳转（排行榜行、需要关注项）才设置 q。
    // 否则 URL 里的 q 会被带到反馈 / 价目 / 审计 / 资产页的页内搜索框里。
    const nextQuery = q ?? "";
    const nextTab: StatsTab = nextPage === "stats" ? (tab ?? "usage") : statsTab;
    setQuery(nextQuery);
    if (nextPage !== page) {
      // 跨页深链可按 extra 带入项目 / 归属 / 工作区筛选；普通切页照旧清空。
      setProjectId(extra?.project_id || "");
      setSquadId(extra?.squad_id || "");
      setWorkspaceId(extra?.workspace_id || "");
    }
    if (nextPage === "stats") setStatsTab(nextTab);
    setPage(nextPage);
    // 切到某页时保证该页所在分组是展开的（例如从全局搜索或深链进入）。
    const groupId = groupIdOfPage(nextPage);
    if (groupId) setOpenGroups((prev) => (prev.includes(groupId) ? prev : [...prev, groupId]));
    // 换页 / 下钻不再强制绕过缓存
    setReload((prev) => ({ ...prev, bustTick: -1 }));
    syncURL({ page: nextPage, q: nextQuery, tab: nextTab, extra });
    // 窄屏是抽屉式侧栏，选完就收起
    setNavOpen(false);
  }

  function changeStatsTab(tab: StatsTab) {
    if (tab === statsTab) return;
    setStatsTab(tab);
    const params = new URLSearchParams(location.search);
    params.set("p", "stats");
    params.set("days", String(days));
    if (tab === "errors") {
      params.set("tab", "errors");
      // 错误页不消费搜索词，避免复制链接带上无意义参数。
      params.delete("q");
      setQuery("");
    } else {
      params.delete("tab");
    }
    history.pushState({}, "", "/?" + params.toString());
    setReload((prev) => ({ ...prev, bustTick: -1 }));
  }

  function changeQuery(q: string) {
    setQuery(q);
    const params = new URLSearchParams(location.search);
    params.set("p", page);
    params.set("days", String(days));
    if (q.trim()) params.set("q", q.trim());
    else params.delete("q");
    history.replaceState({}, "", "/?" + params.toString());
  }

  function changeReportFilter(key: "project_id" | "squad_id", value: string) {
    let nextProject = key === "project_id" ? value : projectId;
    let nextSquad = key === "squad_id" ? value : squadId;
    const projects = reportFilterOptions?.projects || [];
    const squads = reportFilterOptions?.squads || [];
    if (key === "project_id" && nextProject && nextSquad && nextSquad !== "__standalone__") {
      const project = projects.find((p) => p.id === nextProject);
      const squad = squads.find((s) => s.id === nextSquad);
      if (project?.workspace_id && squad?.workspace_id && project.workspace_id !== squad.workspace_id) {
        nextSquad = "";
      }
    }
    if (key === "squad_id" && nextSquad && nextSquad !== "__standalone__") {
      const squad = squads.find((s) => s.id === nextSquad);
      const project = projects.find((p) => p.id === nextProject);
      if (project?.workspace_id && squad?.workspace_id && project.workspace_id !== squad.workspace_id) {
        nextProject = "";
      }
    }
    setProjectId(nextProject);
    setSquadId(nextSquad);
    const params = new URLSearchParams(location.search);
    params.set("p", page);
    params.set("days", String(days));
    if (nextProject) params.set("project_id", nextProject);
    else params.delete("project_id");
    if (nextSquad) params.set("squad_id", nextSquad);
    else params.delete("squad_id");
    history.replaceState({}, "", "/?" + params.toString());
  }

  function clearReportFilters() {
    setProjectId("");
    setSquadId("");
    const params = new URLSearchParams(location.search);
    params.delete("project_id");
    params.delete("squad_id");
    history.replaceState({}, "", "/?" + params.toString());
  }

  function clearWorkspace() {
    setWorkspaceId("");
    const params = new URLSearchParams(location.search);
    params.delete("workspace_id");
    history.replaceState({}, "", "/?" + params.toString());
  }

  function refresh() {
    setReload((prev) => {
      const next = prev.tick + 1;
      return { tick: next, bustTick: next };
    });
  }

  // 这两个 effect 必须在登录分支之前：登录前后 hook 数量必须一致，
  // 否则 React 会报 "Rendered more hooks than during the previous render"。
  const showStatsTime = page === "overview" || STATS_PAGES.includes(page) || page === "ops" || page === "prices";
  const showReportFilter = page === "stats";
  const headerTz = page === "clients" ? "UTC" : (tzLabel || "GMT+8");
  // 工作区作用域下，项目 / 归属只列出该工作区的候选项。
  const scopedFilterOptions = reportFilterOptions && workspaceId
    ? {
        projects: reportFilterOptions.projects.filter((p) => !p.workspace_id || p.workspace_id === workspaceId),
        squads: reportFilterOptions.squads.filter((s) => !s.workspace_id || s.workspace_id === workspaceId),
      }
    : reportFilterOptions;
  // 项目 / 归属筛选项只在统计页需要；切换页面后按需拉取一次。
  useEffect(() => {
    if (!showReportFilter || needLogin) return;
    let live = true;
    getJSON<FilterOptions>("/api/filter-options")
      .then((next) => {
        if (!live) return;
        setReportFilterOptions(next);
        // 旧链接里若项目与 Squad 分属不同工作区，保留 Squad、清掉不兼容的项目。
        const params = new URLSearchParams(location.search);
        const p = params.get("project_id") || "";
        const s = params.get("squad_id") || "";
        let changed = false;
        if (p && s && s !== "__standalone__") {
          const project = next.projects.find((item) => item.id === p);
          const squad = next.squads.find((item) => item.id === s);
          if (project?.workspace_id && squad?.workspace_id && project.workspace_id !== squad.workspace_id) {
            setProjectId("");
            params.delete("project_id");
            changed = true;
          }
        }
        // 工作区作用域下，清掉不属于该工作区的项目 / 归属筛选。
        const ws = params.get("workspace_id") || "";
        if (ws && p && params.get("project_id")) {
          const project = next.projects.find((item) => item.id === p);
          if (project?.workspace_id && project.workspace_id !== ws) {
            setProjectId("");
            params.delete("project_id");
            changed = true;
          }
        }
        if (ws && s && s !== "__standalone__" && params.get("squad_id")) {
          const squad = next.squads.find((item) => item.id === s);
          if (squad?.workspace_id && squad.workspace_id !== ws) {
            setSquadId("");
            params.delete("squad_id");
            changed = true;
          }
        }
        if (changed) history.replaceState({}, "", "/?" + params.toString());
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [showReportFilter, needLogin]);

  // 工作区名称：从工作区列表下钻到统计页时按需读取；读取失败时退回显示工作区编号。
  useEffect(() => {
    if (!workspaceId || needLogin) return;
    let live = true;
    getJSON<{ items: WorkspaceRow[] }>("/api/workspaces", { days: 1 })
      .then((next) => {
        if (!live) return;
        setWorkspaceOption({ id: workspaceId, name: (next.items || []).find((w) => w.id === workspaceId)?.name || "" });
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [workspaceId, needLogin]);

  // 自动刷新：只在有时间范围的页生效，60 秒一次，并绕过接口缓存。
  useEffect(() => {
    if (!autoRefresh || !showStatsTime) return;
    const timer = window.setInterval(() => {
      setReload((prev) => {
        const next = prev.tick + 1;
        return { tick: next, bustTick: next };
      });
    }, 60_000);
    return () => window.clearInterval(timer);
  }, [autoRefresh, showStatsTime]);

  if (needLogin) {
    return (
      <LoginPage
        auth={auth}
        hint={hint}
        failed={loginFailed}
        next={next}
        dark={dark}
        onToggleTheme={() => setTheme(dark ? "light" : "dark")}
      />
    );
  }

  const [title, desc] = PAGE_META[page];
  // 角色以服务端 /api/me 为准；服务端仍会拒绝越权写操作，这里只决定看得到什么。
  const operator = me?.role === "operator";
  const roleLabel =
    me?.role === "admin" ? t("平台管理员") : me?.role === "operator" ? t("只读运营") : me?.role_label;
  const blocked = operator && ADMIN_NAV.includes(page);
  const visibleGroups = NAV_GROUPS.filter((group) => !group.adminOnly || !operator);
  const range = TIME_RANGES.find((r) => r.days === days) || TIME_RANGES[2];
  const noCache = tick > 0 && tick === bustTick;

  const renderNavItem = (item: NavItem, nested = false) => {
    const Icon = item.icon;
    const active = item.matches.includes(page);
    return (
      <button
        key={item.page}
        type="button"
        aria-current={active ? "page" : undefined}
        className={`inline-flex h-8 w-full items-center gap-2 rounded-lg text-left text-body transition-colors ${
          nested ? "pr-3 pl-8" : "px-3"
        } ${active ? "bg-sidebar-accent font-medium text-foreground" : "font-normal text-muted-foreground hover:bg-sidebar-accent/60 hover:text-foreground"}`}
        onClick={() => goto(item.page)}
      >
        {Icon ? (
          <Icon className="size-4 shrink-0" />
        ) : (
          <span className={`size-1.5 shrink-0 rounded-full ${active ? "bg-brand" : "bg-muted-foreground/40"}`} />
        )}
        {item.label}
      </button>
    );
  };

  return (
    <div className="flex h-full flex-col bg-app-shell text-foreground">
      {/* 全宽顶栏：品牌固定在最上方，侧栏从顶栏下方开始。
          账号入口留在侧栏左下角——管理后台的惯例位置，不随顶栏走。 */}
      <header className="flex h-12 shrink-0 items-center justify-between gap-3 border-b border-border bg-card px-4">
        <div className="flex min-w-0 items-center gap-2.5">
          <Button variant="ghost" size="sm" className="lg:hidden" aria-label={t("打开导航")} onClick={() => setNavOpen(true)}>
            <Menu className="size-4" />
          </Button>
          <span className="grid size-6 shrink-0 place-items-center rounded-md bg-brand/12 text-brand" aria-hidden="true">
            <ShieldCheck className="size-4" />
          </span>
          <span className="truncate text-title-sm font-semibold">Multica</span>
          <span className="hidden truncate text-caption text-muted-foreground sm:inline">Control Plane</span>
        </div>
      </header>
      <div className="flex min-h-0 flex-1">
        {navOpen ? (
          <div className="fixed inset-0 z-30 bg-black/30 lg:hidden" aria-hidden="true" onClick={() => setNavOpen(false)} />
        ) : null}
        <aside
          className={`fixed inset-y-0 left-0 top-14 z-40 flex w-60 shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground transition-transform duration-200 lg:static lg:top-0 lg:translate-x-0 ${
            navOpen ? "translate-x-0" : "-translate-x-full"
          }`}
        >
        <nav className="flex flex-1 flex-col gap-1 overflow-y-auto px-2 pt-3">
          {visibleGroups.map((group) => {
            if (group.items.length === 1 && !group.label) {
              return <div key={group.id}>{renderNavItem(group.items[0])}</div>;
            }
            const GroupIcon = group.icon;
            return (
              <details key={group.id} open={openGroups.includes(group.id)} className="group">
                <summary
                  className="flex h-8 cursor-pointer list-none items-center gap-2 rounded-lg px-3 text-body font-normal text-foreground transition-colors hover:bg-sidebar-accent/60 [&::-webkit-details-marker]:hidden"
                  onClick={(event) => {
                    event.preventDefault();
                    setOpenGroups((prev) => (prev.includes(group.id) ? prev.filter((id) => id !== group.id) : [...prev, group.id]));
                  }}
                >
                  {GroupIcon ? <GroupIcon className="size-4 shrink-0" /> : null}
                  {group.label}
                  <ChevronDown className="ml-auto size-3.5 shrink-0 transition-transform group-open:rotate-0 -rotate-90" />
                </summary>
                <div className="mt-0.5 space-y-px">{group.items.map((item) => renderNavItem(item, true))}</div>
              </details>
            );
          })}
        </nav>
        <UserMenu user={me?.entry === "demo" ? t("演示用户") : (me?.user ?? "")} roleLabel={roleLabel} theme={theme} onTheme={setTheme} />
      </aside>
      {/* scrollbar-gutter: stable：内容超高的页面会出现 15px 经典滚动条，
          导致卡片宽度在 1137 / 1152 之间跳变、切页时整页左右抖动。
          预留滚动条槽位后所有页面宽度一致。 */}
      <main className="min-w-0 flex-1 overflow-auto bg-page-canvas [scrollbar-gutter:stable]">
        <section className="px-6 py-6">
          <Suspense fallback={<Skeleton cards={4} />}>
          <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <h1 className="text-title font-semibold">{title}</h1>
              {desc || showStatsTime ? (
                <p className="mt-1 text-label text-muted-foreground">
                  {desc ? <span>{desc}</span> : null}
                  {desc && showStatsTime ? <span> · </span> : null}
                  {/* 与上游 timezone_and_updated 同一句式；客户端活跃按上游 UTC 日表统计，单独标 UTC。 */}
                  {showStatsTime && dataAt ? (
                    <span title={t("数据更新时间")}>{t("{tz} · 更新于 {time}", { tz: headerTz, time: fmtClock(dataAt) })}</span>
                  ) : showStatsTime ? (
                    <span>{headerTz}</span>
                  ) : null}
                </p>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {/* 筛选顺序统一为「条件筛选 → 时间范围（最后）」：统计页的项目/归属在前，时间范围在后。 */}
              {showReportFilter ? (
                <>
                  {workspaceId ? (
                    <span className="inline-flex h-8 items-center gap-1 rounded-md border border-surface-border bg-card pr-1 pl-2.5 text-label">
                      <Boxes className="size-3.5 text-muted-foreground" aria-hidden="true" />
                      <span className="text-muted-foreground">{t("工作区")}</span>
                      <span className="max-w-40 truncate font-medium" title={workspaceName || workspaceId}>
                        {workspaceName || workspaceId}
                      </span>
                      <button
                        type="button"
                        aria-label={t("清除工作区筛选")}
                        title={t("清除工作区筛选")}
                        className="ml-0.5 rounded p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground"
                        onClick={clearWorkspace}
                      >
                        <X className="size-3.5" />
                      </button>
                    </span>
                  ) : null}
                  <ReportFilterControls
                    options={scopedFilterOptions}
                    projectId={projectId}
                    squadId={squadId}
                    onProjectChange={(value) => changeReportFilter("project_id", value)}
                    onSquadChange={(value) => changeReportFilter("squad_id", value)}
                  />
                  {projectId || squadId ? (
                    <Button variant="ghost" size="md" onClick={clearReportFilters} aria-label={t("清除项目和归属筛选")} title={t("清除项目和归属筛选")}>
                      <X className="size-3.5" />
                      {t("清除筛选")}
                    </Button>
                  ) : null}
                </>
              ) : null}
              {showStatsTime ? (
                <div className="relative">
                  <Button variant="outline" size="md" aria-expanded={rangeOpen} aria-haspopup="listbox" onClick={() => setRangeOpen(!rangeOpen)}>
                    <Calendar className="size-3.5" />
                    {range.label}
                    {/* 下拉指向：没有这个箭头，用户不知道点开有选项 */}
                    <ChevronDown className={`size-3.5 transition-transform ${rangeOpen ? "rotate-180" : ""}`} />
                  </Button>
                  {rangeOpen ? (
                    <div
                      role="listbox"
                      className="absolute right-0 z-20 mt-1 w-32 rounded-lg border border-surface-border bg-popover p-1 shadow-[var(--floating-shadow)]"
                    >
                      {TIME_RANGES.map((r) => (
                        <button
                          key={r.days}
                          type="button"
                          role="option"
                          aria-selected={r.days === days}
                          className={`flex w-full items-center justify-between rounded-md px-2 py-1.5 text-left text-label hover:bg-muted ${
                            r.days === days ? "font-medium text-foreground" : "text-muted-foreground"
                          }`}
                          onClick={() => {
                            setDays(r.days);
                            setRangeOpen(false);
                            setReload((prev) => ({ ...prev, bustTick: -1 }));
                            syncURL({ days: r.days });
                          }}
                        >
                          {r.label}
                          {r.days === days ? <Check className="size-3.5 text-foreground" /> : null}
                        </button>
                      ))}
                    </div>
                  ) : null}
                </div>
              ) : null}
              {showStatsTime ? (
                <label className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-md px-2.5 text-label text-muted-foreground hover:bg-muted">
                  <input
                    type="checkbox"
                    checked={autoRefresh}
                    onChange={(e) => setAutoRefresh(e.target.checked)}
                    className="size-3.5 accent-foreground"
                  />
                  {t("自动刷新")}
                </label>
              ) : null}
              <CopyLinkButton />
              <Button variant="ghost" size="md" onClick={refresh} aria-label={t("刷新")} title={t("刷新")}>
                <RefreshCw className="size-3.5" />
              </Button>
            </div>
          </div>
          {page === "overview" ? <OverviewPage days={days} reload={tick} noCache={noCache} onNavigate={goto} /> : null}
          {page === "workspaces" ? (
            <WorkspacesPage days={days} reload={tick} noCache={noCache} onNavigate={goto} query={query} onQuery={changeQuery} />
          ) : null}
          {page === "projects" ? (
            <ProjectsPage days={days} reload={tick} noCache={noCache} onNavigate={goto} query={query} onQuery={changeQuery} />
          ) : null}
          {page === "agents" ? <AgentsPage days={days} reload={tick} noCache={noCache} onNavigate={goto} query={query} onQuery={changeQuery} /> : null}
          {page === "members" ? (
            <MembersPage days={days} reload={tick} noCache={noCache} onNavigate={goto} query={query} onQuery={changeQuery} />
          ) : null}
          {page === "runtimes" ? (
            <RuntimesPage days={days} reload={tick} noCache={noCache} onNavigate={goto} query={query} onQuery={changeQuery} />
          ) : null}
          {page === "clients" ? (
            <ClientsPage days={days} reload={tick} noCache={noCache} onNavigate={goto} query={query} onQuery={changeQuery} />
          ) : null}
          {page === "stats" ? (
            <div className="space-y-4">
              <Tabs
                label={t("统计视图")}
                value={statsTab}
                options={[
                  ["usage", t("用量")],
                  ["errors", t("错误")],
                ]}
                onChange={changeStatsTab}
              />
              {statsTab === "usage" ? (
                <UsagePage days={days} reload={tick} noCache={noCache} query={query} onQuery={changeQuery} onNavigate={goto} projectId={projectId} squadId={squadId} workspaceId={workspaceId} squadName={(reportFilterOptions?.squads || []).find((s) => s.id === squadId)?.name || ""} />
              ) : (
                <ErrorsPage days={days} reload={tick} noCache={noCache} onNavigate={goto} projectId={projectId} squadId={squadId} workspaceId={workspaceId} />
              )}
            </div>
          ) : null}
          {page === "runs" ? (
            <RunsPage days={days} reload={tick} noCache={noCache} onNavigate={goto} query={query} onQuery={changeQuery} />
          ) : null}
          {blocked ? (
            <div className="mx-auto max-w-xl rounded-2xl bg-card px-6 py-10 text-center">
              <ShieldCheck className="mx-auto size-8 text-muted-foreground" aria-hidden="true" />
              <h2 className="mt-3 text-title-sm font-semibold">{t("这个页面需要平台管理员权限")}</h2>
              <p className="mt-2 text-body text-muted-foreground">
                {t("当前账号为只读运营，仅可查看数据。如需管理权限，请联系平台管理员。")}
              </p>
              <button
                type="button"
                className={btnClass("outline", "md")}
                onClick={() => goto("overview")}
              >
                {t("回到总览")}
              </button>
            </div>
          ) : null}
          {!blocked && page === "prices" ? <PricesPage tick={tick} noCache={noCache} onChanged={refresh} days={days} /> : null}

          {!blocked && page === "audit" ? <AuditPage tick={tick} /> : null}
          {!blocked && page === "ops" ? <OpsPage days={days} reload={tick} noCache={noCache} onNavigate={goto} /> : null}
          </Suspense>
        </section>
      </main>
      </div>
      <CommandPalette
        open={commandOpen}
        onClose={() => setCommandOpen(false)}
        onNavigate={goto}
        items={operator ? COMMAND_ITEMS.filter((item) => !ADMIN_NAV.includes(item.page)) : COMMAND_ITEMS}
      />
    </div>
  );
}
