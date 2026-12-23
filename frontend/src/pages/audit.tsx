// 操作日志：读取服务端统一审计，支持按时间、动作、结果和关键词筛选。
import { useEffect, useMemo, useRef, useState } from "react";
import { Calendar, Check, ChevronDown } from "lucide-react";
import { api } from "../lib/api";
import { fmtNum } from "../lib/format";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { PagedTable, type Col } from "../components/table";
import { Note } from "../components/note";
import { cn, Card, LoadingBar, SearchBox, Skeleton } from "../components/ui";
import { StatusBadge } from "../components/console";

type AuditResult = "success" | "failed" | "denied" | "pending";
type RangeKey = "1" | "7" | "30" | "90";
const AUDIT_RANGE_OPTIONS: ReadonlyArray<readonly [RangeKey, string]> = [
  ["1", "近 1 天"],
  ["7", "近 7 天"],
  ["30", "近 30 天"],
  ["90", "近 90 天"],
];
const AUDIT_RANGES: readonly RangeKey[] = AUDIT_RANGE_OPTIONS.map(([key]) => key);
const AUDIT_RESULTS: readonly ("all" | AuditResult)[] = ["all", "success", "failed", "denied", "pending"];

type ApiAuditItem = {
  id: number;
  created_at: string;
  actor: string;
  entry?: string;
  action: string;
  object?: string;
  reason?: string;
  result: string;
  detail?: string;
  request_id?: string;
  remote_ip?: string;
};

type ApiAuditResponse = {
  items: ApiAuditItem[];
  total: number;
  limit: number;
  offset: number;
  counts?: Record<string, number>;
  actions: Array<{ code: string; label: string }>;
};

type AuditRow = {
  id: string;
  action: string;
  actionLabel: string;
  target: string;
  actor: string;
  source: string;
  ip: string;
  at: string;
  result: AuditResult;
  reason: string;
  requestId: string;
  detail: string;
};

function formatTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  }).format(date);
}

function resultOf(value: string): AuditResult {
  if (value === "success" || value === "denied" || value === "pending") return value;
  return "failed";
}

function ResultBadge({ result }: { result: AuditResult }) {
  if (result === "success") return <StatusBadge tone="success">成功</StatusBadge>;
  if (result === "denied") return <StatusBadge tone="warning">拒绝</StatusBadge>;
  if (result === "pending") return <StatusBadge tone="info">处理中</StatusBadge>;
  return <StatusBadge tone="danger">失败</StatusBadge>;
}

function sourceLabel(entry?: string) {
  switch (entry) {
    case "password":
      return "账号密码";
    case "oidc":
      return "OIDC";
    case "token":
      return "访问令牌";
    case "demo":
      return "演示";
    default:
      return entry || "—";
  }
}


// 日期范围收进下拉菜单，避免四个分段按钮占满日志筛选条；交互与账号菜单一致。
function AuditRangeMenu({ value, onChange }: { value: RangeKey; onChange: (value: RangeKey) => void }) {
  const [open, setOpen] = useState(false);
  const boxRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      if (!boxRef.current?.contains(event.target as Node)) setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);
  const current = AUDIT_RANGE_OPTIONS.find(([key]) => key === value) ?? AUDIT_RANGE_OPTIONS[1];
  return (
    <div ref={boxRef} className="relative">
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={"时间范围：" + current[1]}
        className="inline-flex h-7 items-center gap-1.5 rounded-md border border-surface-border bg-card px-2 text-caption hover:bg-muted"
        onClick={() => setOpen((next) => !next)}
      >
        <Calendar className="size-3.5 text-muted-foreground" />
        {current[1]}
        <ChevronDown className={cn("size-3.5 text-muted-foreground transition-transform", open && "rotate-180")} />
      </button>
      {open ? (
        <div
          role="listbox"
          aria-label="时间范围"
          className="absolute left-0 z-20 mt-1 w-32 rounded-lg border border-surface-border bg-popover p-1 shadow-[var(--floating-shadow)]"
        >
          {AUDIT_RANGE_OPTIONS.map(([key, label]) => (
            <button
              key={key}
              type="button"
              role="option"
              aria-selected={key === value}
              className={cn(
                "flex w-full items-center justify-between rounded-md px-2 py-1.5 text-left text-label hover:bg-muted",
                key === value ? "font-medium text-foreground" : "text-muted-foreground",
              )}
              onClick={() => {
                onChange(key);
                setOpen(false);
              }}
            >
              {label}
              {key === value ? <Check className="size-3.5 text-foreground" /> : null}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}

export function AuditPage({ tick = 0 }: { tick?: number }) {
  const [range, setRange] = useUrlParam<RangeKey>("range", "7", AUDIT_RANGES);
  const [query, setQuery] = useUrlParam<string>("q", "");
  const [action, setAction] = useUrlParam<string>("action", "all");
  const [result, setResult] = useUrlParam<"all" | AuditResult>("result", "all", AUDIT_RESULTS);
  const [pageParam, setPageParam] = useUrlParam<string>("apage", "1");
  const [sizeParam, setSizeParam] = useUrlParam<string>("asize", "20");
  const page = Math.max(1, Math.floor(Number(pageParam)) || 1);
  const pageSize = Math.min(200, Math.max(1, Math.floor(Number(sizeParam)) || 20));
  const setPage = (n: number) => setPageParam(n > 1 ? String(n) : "1");
  const setPageSize = (n: number) => setSizeParam(String(n));
  const [exportError, setExportError] = useState("");

  const filters = new URLSearchParams({ days: range });
  if (action !== "all") filters.set("action", action);
  if (result !== "all") filters.set("result", result);
  if (query.trim()) filters.set("q", query.trim());
  const params = new URLSearchParams(filters);
  params.set("limit", String(pageSize));
  params.set("offset", String((page - 1) * pageSize));

  const { data, error, loading } = useLoad<ApiAuditResponse>(
    `audit:${tick}:${params.toString()}`,
    (signal) => api<ApiAuditResponse>(`/api/audit?${params.toString()}`, { signal }),
  );

  const actionLabels = useMemo(
    () => new Map((data?.actions ?? []).map((item) => [item.code, item.label])),
    [data?.actions],
  );

  const allRows = useMemo<AuditRow[]>(
    () =>
      (data?.items ?? []).map((item) => ({
        id: String(item.id),
        action: item.action,
        actionLabel: actionLabels.get(item.action) || item.action,
        target: item.object || "—",
        actor: item.actor || "—",
        source: sourceLabel(item.entry),
        ip: item.remote_ip || "—",
        at: item.created_at,
        result: resultOf(item.result),
        reason: item.reason || "",
        requestId: item.request_id || "—",
        detail: item.detail || "",
      })),
    [actionLabels, data?.items],
  );

  const rows = allRows;

  const counts = data?.counts;
  const allCount = counts ? Object.values(counts).reduce((sum, n) => sum + n, 0) : (data?.total ?? 0);
  const summary = [
    { key: "all" as const, label: "范围内记录", value: allCount, hint: "时间、类型与搜索条件内" },
    { key: "success" as const, label: "成功", value: counts?.success ?? allRows.filter((row) => row.result === "success").length, hint: "已完成的操作" },
    { key: "failed" as const, label: "失败", value: counts?.failed ?? allRows.filter((row) => row.result === "failed").length, hint: "未生效，已留痕" },
    { key: "denied" as const, label: "拒绝", value: counts?.denied ?? allRows.filter((row) => row.result === "denied").length, hint: "越权或规则拒绝" },
  ];

  async function exportAudit() {
    setExportError("");
    try {
      const res = await fetch(`/api/audit/export?${filters.toString()}`, { credentials: "same-origin" });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error((body as { error?: string }).error || "导出失败，请稍后重试。");
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `操作日志-${new Date().toISOString().slice(0, 10)}.csv`;
      link.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setExportError((err as Error).message || "导出失败，请稍后重试。");
    }
  }

  const cols: Col<AuditRow>[] = [
    {
      key: "action",
      label: "操作", width: "13%",
      
      cell: (row) => <span className="font-medium">{row.actionLabel}</span>,
    },
    {
      key: "target",
      label: "操作内容", width: "27%",
      
      cell: (row) => (
        <div>
          <div>{row.target}</div>
          <div className="text-caption text-muted-foreground">
            {row.reason ? `原因：${row.reason}` : "未填写原因"}
          </div>
        </div>
      ),
    },
    { key: "actor", label: "操作人", width: "12%",  cell: (row) => row.actor },
    { key: "source", label: "操作入口", width: "12%",  cell: (row) => row.source },
    { key: "ip", label: "IP 地址", width: "11%",  cell: (row) => <span className="font-mono text-caption">{row.ip}</span> },
    // 13%（约 134px）放不下「2026/12/07 09:15:10」（19 字符需 149px），
    // 20 行的秒数末位全被裁掉。加到 16%。
    { key: "at", label: "操作时间", width: "16%", sort: (row) => row.at, cell: (row) => <span className="whitespace-nowrap">{formatTime(row.at)}</span> },
    { key: "result", label: "结果", width: "12%",  cell: (row) => <ResultBadge result={row.result} /> },
  ];

  if (!data && loading) return <Skeleton cards={0} />;
  if (!data && error) {
    return <Note tone="danger">{error}</Note>;
  }

  return (
    <div className="space-y-4">
      {error ? <Note tone="danger">刷新失败：{error}</Note> : null}
      {exportError ? <Note tone="danger">{exportError}</Note> : null}
      <LoadingBar active={loading} />

      <div className="grid grid-cols-2 items-start gap-3 xl:grid-cols-4">
        {summary.map((item) => (
          <button
            key={item.label}
            type="button"
            aria-pressed={result === item.key}
            className={`rounded-2xl border bg-card px-4 py-3 text-left transition-colors ${result === item.key ? "border-primary/40 ring-1 ring-primary/20" : "border-surface-border hover:border-primary/30"}`}
            onClick={() => {
              setResult(item.key);
              setPage(1);
            }}
          >
            <div className="text-caption text-muted-foreground">{item.label}</div>
            <div className="mt-1 text-kpi font-semibold tabular-nums">{item.value}</div>
            <div className="mt-0.5 text-caption text-faint-foreground">{item.hint}</div>
          </button>
        ))}
      </div>

      <Card>
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <AuditRangeMenu
            value={range}
            onChange={(value) => {
              setRange(value);
              setPage(1);
            }}
          />
          <SearchBox
            value={query}
            onChange={(value) => {
              setQuery(value);
              setPage(1);
            }}
            placeholder="搜索操作人 / 对象 / 请求编号"
          />
          <select
            aria-label="操作类型"
            className="h-7 rounded-md border border-surface-border bg-card px-2 text-caption"
            value={action}
            onChange={(event) => {
              setAction(event.target.value);
              setPage(1);
            }}
          >
            <option value="all">操作类型：全部</option>
            {(data?.actions ?? []).map((item) => (
              <option key={item.code} value={item.code}>
                {item.label}
              </option>
            ))}
          </select>
          <select
            aria-label="操作结果"
            className="h-7 rounded-md border border-surface-border bg-card px-2 text-caption"
            value={result}
            onChange={(event) => {
              setResult(event.target.value as "all" | AuditResult);
              setPage(1);
            }}
          >
            <option value="all">结果：全部</option>
            <option value="success">成功</option>
            <option value="failed">失败</option>
            <option value="denied">拒绝</option>
            <option value="pending">处理中</option>
          </select>
          <span className="ml-auto text-caption text-muted-foreground">
            当前页 {rows.length} 条 · 共 {fmtNum(data?.total ?? 0)} 条
          </span>
        </div>
        <PagedTable
          rows={rows}
          cols={cols}
          rowKey={(row) => row.id}
          rowActions={(row) => [{ label: "复制记录编号", value: row.id }]}
          serverTotal={data?.total ?? 0}
          serverPage={page}
          serverPageSize={pageSize}
          onServerPage={setPage}
          onServerPageSize={(size) => {
            setPageSize(size);
            setPage(1);
          }}
          onServerExport={exportAudit}
          detail={(row) => (
            <div className="grid items-start gap-3 text-caption sm:grid-cols-2 lg:grid-cols-4">
              <div>
                <div className="text-muted-foreground">真实操作人</div>
                <div className="mt-0.5 font-medium">{row.actor}</div>
              </div>
              <div>
                <div className="text-muted-foreground">操作入口</div>
                <div className="mt-0.5">{row.source}</div>
              </div>
              <div>
                <div className="text-muted-foreground">请求编号</div>
                <div className="mt-0.5 font-mono">{row.requestId}</div>
              </div>
              <div>
                <div className="text-muted-foreground">结果</div>
                <div className="mt-0.5">
                  <ResultBadge result={row.result} />
                </div>
              </div>
              <div className="sm:col-span-2 lg:col-span-4">
                <div className="text-muted-foreground">操作内容与结果</div>
                <div className="mt-0.5">
                  {row.target}。{row.detail || "未提供额外详情"}
                </div>
              </div>
            </div>
          )}
        />
      </Card>
    </div>
  );
}
