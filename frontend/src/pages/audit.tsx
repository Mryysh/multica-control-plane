// 操作日志：读取服务端统一审计，支持按时间、动作、结果和关键词筛选。
import { useMemo, useState } from "react";
import { Calendar } from "lucide-react";
import { api } from "../lib/api";
import { getLocale, t } from "../i18n";
import { fmtNum } from "../lib/format";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { SearchSelect, type SearchSelectOption } from "../components/search-select";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { DEFAULT_PAGE_SIZE } from "../components/pager";
import { Heading } from "../components/field";
import { Note } from "../components/note";
import { ErrorState, Kpi, KpiStrip, LoadingBar, SearchBox, Seg, Skeleton } from "../components/ui";
import { StatusBadge } from "../components/console";

type AuditResult = "success" | "failed" | "denied" | "pending";
type RangeKey = "1" | "7" | "30" | "90";
const AUDIT_RANGE_OPTIONS: ReadonlyArray<readonly [RangeKey, string]> = [
  ["1", t("近 1 天")],
  ["7", t("近 7 天")],
  ["30", t("近 30 天")],
  ["90", t("近 90 天")],
];
const AUDIT_RANGES: readonly RangeKey[] = AUDIT_RANGE_OPTIONS.map(([key]) => key);
const AUDIT_RESULTS: readonly ("all" | AuditResult)[] = ["all", "success", "failed", "denied", "pending"];
const AUDIT_RESULT_OPTIONS: Array<["all" | AuditResult, string]> = [
  ["all", t("全部")],
  ["success", t("成功")],
  ["failed", t("失败")],
  ["denied", t("拒绝")],
  ["pending", t("处理中")],
];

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
  return new Intl.DateTimeFormat(getLocale(), {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
    timeZone: "Asia/Shanghai",
  }).format(date);
}

function resultOf(value: string): AuditResult {
  if (value === "success" || value === "denied" || value === "pending") return value;
  return "failed";
}

function ResultBadge({ result }: { result: AuditResult }) {
  if (result === "success") return <StatusBadge tone="success">{t("成功")}</StatusBadge>;
  if (result === "denied") return <StatusBadge tone="warning">{t("拒绝")}</StatusBadge>;
  if (result === "pending") return <StatusBadge tone="info">{t("处理中")}</StatusBadge>;
  return <StatusBadge tone="danger">{t("失败")}</StatusBadge>;
}

function sourceLabel(entry?: string) {
  switch (entry) {
    case "password":
      return t("账号密码");
    case "oidc":
      return "OIDC";
    case "token":
      return t("访问令牌");
    case "demo":
      return t("演示");
    default:
      return entry || "—";
  }
}


export function AuditPage({ tick = 0 }: { tick?: number }) {
  const [range, setRange] = useUrlParam<RangeKey>("range", "7", AUDIT_RANGES);
  const [query, setQuery] = useUrlParam<string>("q", "");
  const [action, setAction] = useUrlParam<string>("action", "all");
  const [result, setResult] = useUrlParam<"all" | AuditResult>("result", "all", AUDIT_RESULTS);
  const [pageParam, setPageParam] = useUrlParam<string>("apage", "1");
  const [sizeParam, setSizeParam] = useUrlParam<string>("asize", String(DEFAULT_PAGE_SIZE));
  const page = Math.max(1, Math.floor(Number(pageParam)) || 1);
  const pageSize = Math.min(200, Math.max(1, Math.floor(Number(sizeParam)) || DEFAULT_PAGE_SIZE));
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

  const { data, error, loading, retry } = useLoad<ApiAuditResponse>(
    `audit:${tick}:${params.toString()}`,
    (signal) => api<ApiAuditResponse>(`/api/audit?${params.toString()}`, { signal }),
  );

  const actionLabels = useMemo(
    () => new Map((data?.actions ?? []).map((item) => [item.code, item.label])),
    [data?.actions],
  );
  const actionOptions: SearchSelectOption[] = (data?.actions ?? []).map((item) => ({ value: item.code, label: item.label }));
  const actionLabel = action === "all" ? t("全部操作类型") : actionLabels.get(action) || action;
  const rangeLabel = (AUDIT_RANGE_OPTIONS.find(([key]) => key === range) ?? AUDIT_RANGE_OPTIONS[1])[1];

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
    { key: "all" as const, label: t("范围内记录"), value: allCount, hint: t("时间、类型与搜索条件内") },
    { key: "success" as const, label: t("成功"), value: counts?.success ?? allRows.filter((row) => row.result === "success").length, hint: t("已完成的操作") },
    { key: "failed" as const, label: t("失败"), value: counts?.failed ?? allRows.filter((row) => row.result === "failed").length, hint: t("未生效，已留痕") },
    { key: "denied" as const, label: t("拒绝"), value: counts?.denied ?? allRows.filter((row) => row.result === "denied").length, hint: t("越权或规则拒绝") },
  ];

  async function exportAudit() {
    setExportError("");
    try {
      const res = await fetch(`/api/audit/export?${filters.toString()}`, {
        credentials: "same-origin",
        headers: { "Accept-Language": getLocale() },
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error((body as { error?: string }).error || t("导出失败，请稍后重试。"));
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = t("操作日志-{date}.csv", { date: new Date().toISOString().slice(0, 10) });
      link.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setExportError((err as Error).message || t("导出失败，请稍后重试。"));
    }
  }

  const cols: Col<AuditRow>[] = [
    {
      key: "action",
      label: t("操作"), width: "12.5%",
      
      cell: (row) => <span className="font-medium">{row.actionLabel}</span>,
    },
    {
      key: "target",
      label: t("操作内容"), width: "20.5%",
      
      cell: (row) => (
        <div>
          <div>{row.target}</div>
          <div className="text-caption text-muted-foreground">
            {row.reason ? t("原因：{reason}", { reason: row.reason }) : t("未填写原因")}
          </div>
        </div>
      ),
    },
    { key: "actor", label: t("操作人"), width: "15.6%",  cell: (row) => row.actor },
    { key: "source", label: t("操作入口"), width: "10.5%",  cell: (row) => row.source },
    { key: "ip", label: t("IP 地址"), width: "10.8%",  cell: (row) => <span className="font-mono text-caption">{row.ip}</span> },
    // 各列宽度合计 100%；18% 放得下完整时间「2026/12/07 09:15:10」。
    { key: "at", label: t("操作时间"), width: "18%", sort: (row) => row.at, cell: (row) => <span className="whitespace-nowrap">{formatTime(row.at)}</span> },
    { key: "result", label: t("结果"), width: "12.1%",  cell: (row) => <ResultBadge result={row.result} /> },
  ];

  if (!data && loading) return <Skeleton cards={0} />;
  if (!data && error) {
    return <ErrorState message={error} onRetry={retry} />;
  }

  return (
    <div className="space-y-4">
      {error ? <Note tone="danger">{t("刷新失败：{error}", { error })}</Note> : null}
      {exportError ? <Note tone="danger">{exportError}</Note> : null}
      <LoadingBar active={loading} />

      <KpiStrip cols={4}>
        {summary.map((item) => (
          <Kpi
            key={item.key}
            label={item.label}
            value={fmtNum(item.value)}
            hint={item.hint}
            onClick={() => {
              setResult(item.key);
              setPage(1);
            }}
            active={result === item.key}
          />
        ))}
      </KpiStrip>
      <TableCard
        title={<Heading>{t("操作日志")}</Heading>}
        extra={<span className="text-caption text-muted-foreground">{t("共 {n} 条", { n: fmtNum(data?.total ?? 0) })}</span>}
        toolbar={
          <SearchBox
            value={query}
            onChange={(value) => {
              setQuery(value);
              setPage(1);
            }}
            placeholder={t("搜索操作人 / 对象 / 请求编号")}
          >
              <SearchSelect
                ariaLabel={t("操作类型")}
                value={action}
                valueLabel={actionLabel}
                searchPlaceholder={t("搜索操作类型")}
                emptyText={t("没有匹配的操作类型")}
                pinnedOptions={[{ value: "all", label: t("全部操作类型") }]}
                options={actionOptions}
                onChange={(value) => {
                  setAction(value);
                  setPage(1);
                }}
              />
              <div className="flex items-center gap-2">
                <span className="text-caption text-muted-foreground">{t("结果")}</span>
                <Seg<"all" | AuditResult>
                  value={result}
                  options={AUDIT_RESULT_OPTIONS}
                  onChange={(value) => {
                    setResult(value);
                    setPage(1);
                  }}
                />
              </div>
              {/* 时间范围只有 4 个固定选项，用普通下拉（不带搜索框），并放在筛选组最后。 */}
              <SearchSelect
                ariaLabel={t("时间范围")}
                value={range}
                valueLabel={rangeLabel}
                valueIcon={<Calendar className="size-3.5 text-muted-foreground" />}
                options={AUDIT_RANGE_OPTIONS.map(([value, label]) => ({ value, label }))}
                onChange={(value) => {
                  setRange(value as RangeKey);
                  setPage(1);
                }}
              />
          </SearchBox>
        }
      >
        <PagedTable
          rows={rows}
          cols={cols}
          rowKey={(row) => row.id}
          rowActions={(row) => [{ label: t("复制记录编号"), value: row.id }]}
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
                <div className="text-muted-foreground">{t("真实操作人")}</div>
                <div className="mt-0.5 font-medium">{row.actor}</div>
              </div>
              <div>
                <div className="text-muted-foreground">{t("操作入口")}</div>
                <div className="mt-0.5">{row.source}</div>
              </div>
              <div>
                <div className="text-muted-foreground">{t("请求编号")}</div>
                <div className="mt-0.5 font-mono">{row.requestId}</div>
              </div>
              <div>
                <div className="text-muted-foreground">{t("结果")}</div>
                <div className="mt-0.5">
                  <ResultBadge result={row.result} />
                </div>
              </div>
              <div className="sm:col-span-2 lg:col-span-4">
                <div className="text-muted-foreground">{t("操作内容与结果")}</div>
                <div className="mt-0.5">
                  {t("{target}。{detail}", { target: row.target, detail: row.detail || t("未提供额外详情") })}
                </div>
              </div>
            </div>
          )}
        />
      </TableCard>
    </div>
  );
}
