// 成员：人的产出列表，点开一行看这个人的任务。任务是 Multica 的 issue。
import { getLocale, t } from "../i18n";
import { getJSON } from "../lib/api";
import { fmtDate, fmtNum, sum } from "../lib/format";
import type { MemberRow } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { Pill, Sub } from "../components/blocks";
import { Heading } from "../components/field";
import { MemberDash } from "../components/member-board";
import { TableCard } from "../components/section";
import { PagedTable, type Col } from "../components/table";
import { SearchBox, Kpi, KpiStrip, LoadingBar, Skeleton, ErrorState } from "../components/ui";
import type { PageProps, SearchProps } from "./page-props";

const LIST_SEP = getLocale() === "en" ? ", " : "、";

export function MembersPage({ days, reload, noCache, query, onQuery }: PageProps & SearchProps) {
  const { data, error, loading, retry } = useLoad(`mb:${days}:${reload}:${noCache}`, (signal) =>
    getJSON<{ items: MemberRow[]; total: number; active: number; issue_created: number; issue_done: number; tasks: number; task_failed: number }>("/api/members", { days, signal }),
  );
  // 搜索词受控：从全局搜索跳过来时，直接按名称过滤。
  const q = query;
  const items = data?.items || [];
  const filtered = items.filter((m) => {
    const s = q.trim().toLowerCase();
    return !s || [m.name, m.chinese_name, m.oa_account, m.email, m.role, ...(m.workspace_names || [])].join(" ").toLowerCase().includes(s);
  });
  const cols: Col<MemberRow>[] = [
    {
      key: "name",
      label: t("成员"),
      width: "26.4%",
      cell: (m) => {
        const meta = [
          m.oa_account && !(m.name || "").toLowerCase().includes(m.oa_account.toLowerCase()) ? m.oa_account : "",
          m.email,
          fmtDate(m.created_at),
        ].filter(Boolean).join(" · ");
        return (
          <div className="min-w-0">
            {m.name}
            {/* 最长邮箱 + 日期会超出列宽（实测 214px / 200px），截断并在悬停时给完整内容。 */}
            <div title={meta}>
              <Sub className="truncate">{meta}</Sub>
            </div>
          </div>
        );
      },
    },
    {
      key: "role",
      label: t("角色"),
      width: "26.2%",
      cell: (m) => {
        const bits = [
          m.owner_seats ? (m.owner_seats > 1 ? t("所有者 ×{n}", { n: m.owner_seats }) : t("所有者")) : "",
          m.admin_seats ? (m.admin_seats > 1 ? t("管理员 ×{n}", { n: m.admin_seats }) : t("管理员")) : "",
          m.member_seats ? (m.member_seats > 1 ? t("成员 ×{n}", { n: m.member_seats }) : t("成员")) : "",
        ].filter(Boolean);
        return bits.length ? bits.join(" · ") : t("未加入");
      },
    },
    {
      key: "workspace_count",
      label: t("工作区"),
      width: "12%",
      sort: (m) => m.workspace_count,
      align: "right",
      cell: (m) => {
        const names = m.workspace_names || [];
        const shown = names.slice(0, 2).join(LIST_SEP) + (names.length > 2 ? ` +${names.length - 2}` : "");
        return (
          <div>
            {fmtNum(m.workspace_count)}
            {/* 工作区名可能很长（「AI应用工程化落地推进小组」），不截断会撑破这一列。
                完整名单在悬停提示里。 */}
            <div title={names.join(LIST_SEP)}>
              <Sub className="truncate">{shown}</Sub>
            </div>
          </div>
        );
      },
    },
    {
      key: "issue_created",
      label: t("创建任务"),
      width: "13%",
      sort: (m) => m.issue_created,
      align: "right",
      hint: t("含名下智能体创建的任务。"),
      cell: (m) => (
        <div>
          {fmtNum(m.issue_created)}
          {m.issue_done ? <Sub>{t("完成 {n}", { n: fmtNum(m.issue_done) })}</Sub> : null}
        </div>
      ),
    },
    {
      key: "task_count",
      label: t("智能体运行"),
      width: "13%",
      sort: (m) => m.task_count,
      align: "right",
      cell: (m) => (
        <div>
          {fmtNum(m.task_count)}
          {m.task_failed ? <Sub>{t("失败 {n}", { n: fmtNum(m.task_failed) })}</Sub> : null}
        </div>
      ),
    },
    { key: "active", label: t("活跃"), width: "9.4%",  cell: (m) => <Pill on={m.active} /> },
  ];
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton />;
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <KpiStrip>
        <Kpi label={t("成员")} value={fmtNum(data.total)} hint={t("{n} 人在时间范围内有任务或运行", { n: fmtNum(data.active) })} />
        <Kpi label={t("创建任务")} value={fmtNum(data.issue_created)} hint={t("完成 {n}", { n: fmtNum(data.issue_done) })} />
        <Kpi label={t("智能体运行")} value={fmtNum(data.tasks)} hint={data.task_failed ? t("失败 {n} 次", { n: fmtNum(data.task_failed) }) : t("名下智能体的执行")} />
      </KpiStrip>
      <TableCard
        title={<Heading>{t("成员列表")}</Heading>}
        toolbar={
          <SearchBox
            value={q}
            onChange={onQuery}
            placeholder={t("搜索用户 / 账号标识 / 邮箱 / 角色 / 工作区")}
            total={items.length}
            shown={filtered.length}
          />
        }
      >
        <PagedTable
          rows={filtered}
          cols={cols}
          rowKey={(m) => m.id}
          // 合计按搜索过滤后的结果算，不是全部成员、也不是当前页：
          // 合计与表格可见内容一致才不会互相矛盾。
          summary={{
            workspace_count: fmtNum(sum(filtered, (m) => m.workspace_count)),
            issue_created: fmtNum(sum(filtered, (m) => m.issue_created)),
            task_count: fmtNum(sum(filtered, (m) => m.task_count)),
          }}
          detail={(m) => <MemberDash id={m.id} days={days} />}
          rowActions={(m) => [{ label: t("复制用户 ID"), value: m.id }, { label: t("复制邮箱"), value: m.email }]}
          exportName={t("成员")}
          csv={(m) => [
            m.name,
            m.chinese_name || "",
            m.oa_account || "",
            m.email,
            [m.owner_seats ? t("所有者{n}", { n: m.owner_seats }) : "", m.admin_seats ? t("管理员{n}", { n: m.admin_seats }) : "", m.member_seats ? t("成员{n}", { n: m.member_seats }) : ""].filter(Boolean).join(" ") || t("未加入"),
            m.workspace_count,
            (m.workspace_names || []).join(" / "),
            m.issue_created,
            m.issue_done,
            m.task_count,
            m.task_failed,
            m.active ? t("活跃") : t("静默"),
          ]}
        />
      </TableCard>
    </div>
  );
}
