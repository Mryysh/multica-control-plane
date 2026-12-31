// 价目：费用按 Multica 官方价优先估算，未收录的型号使用本页价目补充。
import { useEffect, useMemo, useRef, useState } from "react";
import { getJSON, sendJSON } from "../lib/api";
import { t } from "../i18n";
import { fmtNum, fmtPct, fmtRate, fmtTime, fmtUnitPrice } from "../lib/format";
import type { Price, PriceAlias, PriceHit, PriceIgnore, UnmappedModel, UsageReport } from "../lib/types";
import { useLoad } from "../lib/useLoad";
import { useUrlParam } from "../lib/url-state";
import { Collapsible, StatusPill, Sub } from "../components/blocks";
import { Button, btnClass } from "../components/button";
import { Heading } from "../components/field";
import { PagedTable, type Col } from "../components/table";
import { Note } from "../components/note";
import { Card, EmptyState, LoadingBar, SearchBox, Seg, Skeleton, ErrorState } from "../components/ui";

const emptyPriceForm = { key: "", input: "", output: "", cache_read: "", cache_write: "", is_free: false };
// 四段单价：输入、输出必填，缓存读取与缓存写入可留空（按 0 算）。
const PRICE_FIELDS = [
  ["input", t("输入"), true],
  ["output", t("输出"), true],
  ["cache_read", t("缓存读取"), false],
  ["cache_write", t("缓存写入"), false],
] as const;

export type PriceForm = typeof emptyPriceForm;
type PriceFilter = "all" | "free";
const PRICE_FILTERS: readonly PriceFilter[] = ["all", "free"];
type PriceFieldKey = "key" | "input" | "output" | "cache_read" | "cache_write";

// invalidPriceField 返回第一个不合法的字段：必填为空，或单价不是不小于 0 的有限数。
// key 是模型名而不是数字，只查非空——早期版本把它一起做了数值校验，
// 于是任何 key 都被判成 NaN，正常保存被这条提示拦住。
// 勾了「免费」时四段单价被清空并禁用，只查 key。
export function invalidPriceField(form: PriceForm): readonly [PriceFieldKey, string, boolean] | undefined {
  if (!form.key.trim()) return ["key", "key", true];
  if (form.is_free) return undefined;
  for (const [k, label, required] of PRICE_FIELDS) {
    const raw = form[k].trim();
    if (!raw) {
      if (required) return [k, label, required];
      continue;
    }
    const n = Number(raw);
    if (!Number.isFinite(n) || n < 0) return [k, label, required];
  }
  return undefined;
}

function skipReasonText(reason: string) {
  switch (reason) {
    case "key_invalid":
      return t("名称为空、超长或含控制字符");
    case "value_invalid":
      return t("单价为负数或超出上限");
    case "free_not_zero":
      return t("标了免费却填了非 0 单价");
    default:
      return reason;
  }
}

function hitHow(how: string) {
  switch (how) {
    case "bare":
      return t("名称一致");
    case "gateway":
      return t("忽略网关前缀");
    case "compact":
      return t("忽略连字符");
    case "fuzzy_prefix":
      return t("名称前缀匹配");
    case "fuzzy_suffix":
      return t("名称后缀匹配");
    case "alias":
      return t("已绑定别名");
    default:
      return how;
  }
}

function hitSource(source: string) {
  switch (source) {
    case "builtin":
      return t("官方价");
    case "overlay":
      return t("模型价目");
    default:
      return source;
  }
}

// priceSourceText 是价目行自己的来源（model_price.source），与 hitSource 的用量侧来源不是一回事。
export function priceSourceText(source?: string) {
  switch (source) {
    case "manual":
      return t("人工维护");
    case "openrouter":
      return t("批量导入");
    default:
      return source || t("人工维护");
  }
}

// 四段单价都是 0：可能是免费，也可能是还没填价；界面上不加标记，只给未确认的 0 价行「标为免费」动作。
function isZeroPrice(x: Price) {
  return !x.input && !x.output && !x.cache_read && !x.cache_write;
}

// 候选理由：机器给的理由翻成一句话。
function suggestWhy(why: string) {
  switch (why) {
    case "contains":
      return t("名称包含");
    case "similar":
      return t("名称相近");
    default:
      return why;
  }
}

// 名字以 free 结尾的型号给「标为免费」动作：仍然要人点，不自动推断。
export function looksFree(key: string) {
  return /(^|[-/:_])free$/i.test(key);
}

export type UnmappedGroups = {
  actionable: UnmappedModel[];
  gateway: UnmappedModel[];
  unreported: UnmappedModel[];
  ignored: UnmappedModel[];
};

// splitUnmapped 把未映射用量按性质分组：
// - ignored：管理员已标记「不计价」，不计入未维护价格提醒；
// - actionable：普通型号，可以选价目绑定、补价或确认免费；
// - gateway：网关路由分组，需业务确认实际路由到哪个模型；
// - unreported：客户端上报的模型名为 unknown 或 auto，无法自动判断对应模型。
// 不加分类时三个 unknown 和一个待补价型号混在一张「待处理」清单里，分不清哪些值得处理。
export function splitUnmapped(rows: UnmappedModel[]): UnmappedGroups {
  const actionable: UnmappedModel[] = [];
  const gateway: UnmappedModel[] = [];
  const unreported: UnmappedModel[] = [];
  const ignored: UnmappedModel[] = [];
  for (const row of rows) {
    if (row.ignored) ignored.push(row);
    else if (row.kind === "gateway") gateway.push(row);
    else if (row.kind === "unreported") unreported.push(row);
    else actionable.push(row);
  }
  return { actionable, gateway, unreported, ignored };
}

// 命中表是只读诊断表：不在这里发起任何写操作，要用就复制名字去价目表新增。
function hitCols(): Col<PriceHit>[] {
  return [
    { key: "usage_key", label: t("用量名称"), sort: (x) => x.usage_key, cell: (x) => <span className="font-mono">{x.usage_key}</span> },
    { key: "tokens", label: "Token", sort: (x) => x.tokens, cell: (x) => fmtNum(x.tokens) },
    { key: "how", label: t("匹配方式"), sort: (x) => x.how, cell: (x) => hitHow(x.how) },
    {
      key: "catalog_key",
      label: t("对应价目"),
      sort: (x) => x.catalog_key,
      cell: (x) => (
        <span className="flex items-center gap-1.5">
          <span className="font-mono">{x.catalog_key}</span>
          {x.free ? <StatusPill tone="ok">{t("免费")}</StatusPill> : null}
        </span>
      ),
    },
    { key: "source", label: t("来源"), sort: (x) => x.source, cell: (x) => hitSource(x.source) },
    { key: "input", label: t("输入"), sort: (x) => x.input, cell: (x) => fmtUnitPrice(x.input) },
    { key: "output", label: t("输出"), sort: (x) => x.output, cell: (x) => fmtUnitPrice(x.output) },
    { key: "cache_read", label: t("缓存读取"), cell: (x) => fmtUnitPrice(x.cache_read) },
    { key: "cache_write", label: t("缓存写入"), cell: (x) => fmtUnitPrice(x.cache_write) },
  ];
}

// 选价目：默认只列相近的候选（机器按名称相似度给的），搜了才列匹配的。
function PricePicker({
  items,
  candidates,
  onPick,
  onClose,
}: {
  items: Price[];
  candidates: { price_key: string; why: string }[];
  onPick: (key: string) => void;
  onClose: () => void;
}) {
  const [s, setS] = useState("");
  const needle = s.trim().toLowerCase();
  const found = needle ? items.filter((x) => x.key.toLowerCase().includes(needle)).slice(0, 12) : [];
  return (
    <div className="mt-2 w-full rounded-md border border-surface-border p-2">
      <div className="flex items-center gap-2">
        {/* 复用统一搜索框，避免第三个「像搜索框但样式不同」的自绘输入。 */}
        <SearchBox value={s} onChange={setS} placeholder={t("搜索模型名称")} />
        <Button variant="outline" size="md" onClick={onClose}>
          {t("关闭")}
        </Button>
      </div>
      <div className="mt-1.5 flex flex-wrap gap-1">
        {needle ? (
          found.length ? (
            found.map((x) => (
              <button
                key={x.key}
                type="button"
                className="h-6 rounded-md border border-surface-border px-2 font-mono text-caption hover:bg-muted"
                onClick={() => onPick(x.key)}
              >
                {x.key}
              </button>
            ))
          ) : (
            <span className="text-caption text-muted-foreground">{t("没有匹配的价目行")}</span>
          )
        ) : candidates.length ? (
          candidates.map((c) => (
            <button
              key={c.price_key}
              type="button"
              title={suggestWhy(c.why)}
              className="h-6 rounded-md border border-surface-border px-2 font-mono text-caption hover:bg-muted"
              onClick={() => onPick(c.price_key)}
            >
              {c.price_key}
            </button>
          ))
        ) : (
          <span className="text-caption text-muted-foreground">{t("暂无相近价目，可搜索或直接补价。")}</span>
        )}
      </div>
    </div>
  );
}

// 四段单价的输入框：价目表行内编辑、待处理行内补价共用。
function PriceInputs({
  form,
  onChange,
}: {
  form: PriceForm;
  onChange: (next: PriceForm) => void;
}) {
  return (
    <>
      {PRICE_FIELDS.map(([f, label]) => (
        <input
          key={f}
          value={form[f]}
          placeholder={label}
          type="number"
          min={0}
          step="any"
          disabled={form.is_free}
          className="h-6 w-24 rounded-md border border-surface-border bg-card px-2 text-caption disabled:opacity-50"
          onChange={(e) => onChange({ ...form, [f]: e.target.value })}
        />
      ))}
      <label className="flex items-center gap-1 text-caption" title={t("免费模型单价为 0")}>
        <input
          type="checkbox"
          checked={form.is_free}
          className="size-3.5 accent-foreground"
          onChange={(e) =>
            onChange(
              e.target.checked
                ? { ...form, is_free: true, input: "", output: "", cache_read: "", cache_write: "" }
                : { ...form, is_free: false },
            )
          }
        />
        {t("免费")}
      </label>
    </>
  );
}

export function PricesPage({
  tick,
  noCache = false,
  onChanged,
  days = 30,
}: {
  tick: number;
  noCache?: boolean;
  onChanged: () => void;
  days?: number;
}) {
  const [q, setQ] = useUrlParam<string>("q", "");
  // 从「需要关注」的未维护价格告警跳来时定位到未映射型号清单（等数据渲染出卡片后再滚动）。
  const [focus] = useUrlParam<string>("focus", "");
  // 窗口跟随页面：总览 / 用量的未维护价格提示是按当前窗口算的，价目页必须用同一个窗口，
  // 否则从提示点进来会看不到那几个型号。
  const { data, error, loading, retry } = useLoad(`prices:${tick}:${noCache}:${days}`, async (signal) => {
    const [p, a, g, u] = await Promise.all([
      getJSON<{ items: Price[] }>("/api/prices", { signal }),
      getJSON<{ items: PriceAlias[] }>("/api/prices/aliases", { signal }),
      getJSON<{ items: PriceIgnore[] }>("/api/prices/ignored", { signal }),
      getJSON<UsageReport>("/api/usage", { days, refresh: noCache, signal }),
    ]);
    return {
      items: p.items || [],
      aliases: a.items || [],
      ignoredRegistry: g.items || [],
      unmapped: u.unmapped_models || [],
      hits: u.price_hits || [],
      totalTokens: u.totals?.total_tokens || 0,
    };
  });
  useEffect(() => {
    if (focus !== "unmapped" || !data) return;
    document.getElementById("unmapped-models")?.scrollIntoView({ block: "start" });
  }, [focus, data]);
  const [msg, setMsg] = useState("");
  const [rowMsg, setRowMsg] = useState("");
  const [pendingMsg, setPendingMsg] = useState("");
  const [filter, setFilter] = useUrlParam<PriceFilter>("filter", "all", PRICE_FILTERS);
  // editing：价目表里正在编辑的一行（isNew 为真时是表体最上面的新增行）。
  const [editing, setEditing] = useState<{ isNew: boolean; form: PriceForm } | null>(null);
  // pendingEdit：待处理里正在补价的那一行，key 就是型号；就地填，不跳到别处。
  const [pendingEdit, setPendingEdit] = useState<PriceForm | null>(null);
  const [pickerFor, setPickerFor] = useState("");
  const [importOpen, setImportOpen] = useState(false);
  const [raw, setRaw] = useState("");
  const [fileName, setFileName] = useState("");
  const [skipped, setSkipped] = useState<{ key: string; reason: string }[]>([]);
  const fileRef = useRef<HTMLInputElement>(null);
  // 搜索只在前端过滤：以前每敲一个字都重拉价目并重算整窗用量。
  const needle = q.trim().toLowerCase();
  const all = data?.items || [];
  const freeCount = all.filter((x) => x.is_free).length;
  const items = useMemo(() => {
    const rows = filter === "free" ? (data?.items || []).filter((x) => x.is_free) : data?.items || [];
    return needle ? rows.filter((x) => x.key.toLowerCase().includes(needle)) : rows;
  }, [data, filter, needle]);
  // 批量「标为免费」只作用于当前列表里看得到的行：所见即所改，搜过之后不会误伤全部。
  const freeLooking = items.filter((x) => !x.is_free && isZeroPrice(x) && looksFree(x.key));
  const aliases = useMemo(() => {
    const rows = data?.aliases || [];
    return needle ? rows.filter((x) => x.usage_key.toLowerCase().includes(needle) || x.price_key.toLowerCase().includes(needle)) : rows;
  }, [data, needle]);
  const unmapped = useMemo(() => {
    const rows = data?.unmapped || [];
    return needle ? rows.filter((m) => m.key.toLowerCase().includes(needle)) : rows;
  }, [data, needle]);
  const hits = useMemo(() => {
    const rows = data?.hits || [];
    return needle ? rows.filter((h) => h.usage_key.toLowerCase().includes(needle) || h.catalog_key.toLowerCase().includes(needle)) : rows;
  }, [data, needle]);
  const unmappedGroups = useMemo(() => splitUnmapped(unmapped), [unmapped]);
  // 未维护价格提醒只看未忽略的用量；已标记「不计价」的单独归到「已忽略」区。
  const pendingCount = unmappedGroups.actionable.length + unmappedGroups.gateway.length + unmappedGroups.unreported.length;
  const pendingTokens = useMemo(
    () => [...unmappedGroups.actionable, ...unmappedGroups.gateway, ...unmappedGroups.unreported].reduce((n, m) => n + (m.tokens || 0), 0),
    [unmappedGroups],
  );
  const pendingShare = data && data.totalTokens > 0 ? pendingTokens / data.totalTokens : 0;
  // 同名官方价或价目行优先于别名（估算时先查精确命中），所以这种别名不会生效。
  const priceKeys = useMemo(() => new Set((data?.items || []).map((x) => x.key)), [data]);
  // 已忽略清单以服务端登记为准（窗口内没有用量的旧标记也能恢复），Token 量取当前窗口的未映射行；
  // 与价目行 / 别名冲突的旧标记不展示，补价、绑定别名或导入价目都会自动清掉它们。
  const ignoredRows = useMemo<UnmappedModel[]>(() => {
    const aliased = new Set((data?.aliases || []).map((x) => x.usage_key));
    const tokensByKey = new Map(unmapped.filter((m) => m.ignored).map((m) => [m.key, m.tokens || 0]));
    const rows: UnmappedModel[] = [];
    const seen = new Set<string>();
    const add = (key: string, tokens: number) => {
      if (!key || seen.has(key) || priceKeys.has(key) || aliased.has(key)) return;
      if (needle && !key.toLowerCase().includes(needle)) return;
      seen.add(key);
      rows.push({ key, tokens, ignored: true });
    };
    for (const g of data?.ignoredRegistry || []) add(g.usage_key, tokensByKey.get(g.usage_key) || 0);
    for (const m of unmapped) if (m.ignored) add(m.key, m.tokens || 0);
    rows.sort((a, b) => b.tokens - a.tokens || a.key.localeCompare(b.key));
    return rows;
  }, [data, unmapped, needle, priceKeys]);
  // 导入预览：先在本地比对 key，导入前告诉会新增几条、覆盖几条。
  const preview = useMemo(() => {
    if (!raw.trim() || !data) return null;
    try {
      const parsed = JSON.parse(raw.trim());
      const prices = Array.isArray(parsed) ? parsed : parsed.prices;
      if (!Array.isArray(prices) || !prices.length) return { error: t("文件中没有价目数据。") };
      const known = new Set((data.items || []).map((x) => x.key));
      let added = 0;
      let updated = 0;
      for (const p of prices) {
        if (known.has(String(p.key || ""))) updated++;
        else added++;
      }
      return { total: prices.length, added, updated };
    } catch {
      return { error: t("文件格式不正确。") };
    }
  }, [raw, data]);

  function startNew() {
    setEditing({ isNew: true, form: { ...emptyPriceForm } });
    setRowMsg("");
  }

  function startEdit(x: Price) {
    setEditing({
      isNew: false,
      form: {
        key: x.key,
        input: fmtRate(x.input),
        output: fmtRate(x.output),
        cache_read: fmtRate(x.cache_read),
        cache_write: fmtRate(x.cache_write),
        is_free: !!x.is_free,
      },
    });
    setRowMsg("");
  }

  function badMessage(form: PriceForm) {
    const bad = invalidPriceField(form);
    if (!bad) return "";
    const [field, label] = bad;
    const raw = form[field].trim();
    if (field === "key") return t("模型名称不能为空。");
    return raw
      ? t("请输入不小于 0 的{field}价格，当前为「{raw}」。", { field: label, raw })
      : t("请输入不小于 0 的{field}价格。", { field: label });
  }

  async function savePrice(form: PriceForm) {
    // 提交前先拦一道：Number("abc") 是 NaN，序列化成 null 后会被后端读成 0 价，
    // 界面上看不出任何异常，所以这里必须给出明确提示。
    const bad = badMessage(form);
    if (bad) return bad;
    const free = form.is_free;
    await sendJSON("/api/prices", "POST", {
      key: form.key.trim(),
      input: free ? 0 : Number(form.input || 0),
      output: free ? 0 : Number(form.output || 0),
      cache_read: free ? 0 : Number(form.cache_read || 0),
      cache_write: free ? 0 : Number(form.cache_write || 0),
      is_free: free,
    });
    return "";
  }

  async function save() {
    if (!editing) return;
    try {
      const bad = await savePrice(editing.form);
      if (bad) {
        setRowMsg(bad);
        return;
      }
      setEditing(null);
      onChanged();
    } catch (err) {
      setRowMsg((err as Error).message);
    }
  }

  async function savePending() {
    if (!pendingEdit) return;
    try {
      const bad = await savePrice(pendingEdit);
      if (bad) {
        setPendingMsg(bad);
        return;
      }
      setPendingEdit(null);
      setPendingMsg("");
      onChanged();
    } catch (err) {
      setPendingMsg((err as Error).message);
    }
  }

  async function bindAlias(usageKey: string, priceKey: string) {
    setMsg("");
    setPickerFor("");
    try {
      await sendJSON("/api/prices/aliases", "POST", { usage_key: usageKey, price_key: priceKey });
      onChanged();
    } catch (err) {
      setMsg((err as Error).message);
    }
  }

  async function markFree(keys: string[]) {
    setMsg("");
    try {
      for (const key of keys) {
        await sendJSON("/api/prices", "POST", { key, input: 0, output: 0, cache_read: 0, cache_write: 0, is_free: true });
      }
      onChanged();
    } catch (err) {
      setMsg((err as Error).message);
    }
  }

  // 标记不计价：不再计入未维护价格提醒，费用仍按 0 记；恢复处理则重新回到待处理。
  async function ignoreUsage(key: string) {
    setMsg("");
    try {
      await sendJSON("/api/prices/ignored", "POST", { usage_key: key });
      setPickerFor("");
      if (pendingEdit?.key === key) setPendingEdit(null);
      onChanged();
    } catch (err) {
      setMsg((err as Error).message);
    }
  }

  async function restoreIgnored(key: string) {
    setMsg("");
    try {
      await sendJSON("/api/prices/ignored?key=" + encodeURIComponent(key), "DELETE");
      onChanged();
    } catch (err) {
      setMsg((err as Error).message);
    }
  }

  const editingRow = (key: string) => (editing && !editing.isNew && editing.form.key === key ? editing : null);
  const priceCell = (x: Price, field: "input" | "output" | "cache_read" | "cache_write") => {
    const ed = editingRow(x.key);
    if (!ed) return fmtUnitPrice(x[field]);
    return (
      <input
        value={ed.form[field]}
        type="number"
        min={0}
        step="any"
        disabled={ed.form.is_free}
        className="h-6 w-20 rounded-md border border-surface-border bg-card px-2 text-caption disabled:opacity-50"
        onChange={(e) => setEditing({ ...ed, form: { ...ed.form, [field]: e.target.value } })}
      />
    );
  };

  const cols: Col<Price>[] = [
    {
      key: "key",
      label: t("模型名称"),
      sort: (x) => x.key,
      cell: (x) => {
        const ed = editingRow(x.key);
        if (ed) {
          return (
            <span className="flex items-center gap-2">
              <span className="font-mono">{x.key}</span>
              <label className="flex items-center gap-1 text-caption" title={t("免费模型单价为 0")}>
                <input
                  type="checkbox"
                  checked={ed.form.is_free}
                  className="size-3.5 accent-foreground"
                  onChange={(e) =>
                    setEditing({
                      ...ed,
                      form: e.target.checked
                        ? { ...ed.form, is_free: true, input: "", output: "", cache_read: "", cache_write: "" }
                        : { ...ed.form, is_free: false },
                    })
                  }
                />
                {t("免费")}
              </label>
            </span>
          );
        }
        return (
          <span className="flex items-center gap-1.5">
            <span className="font-mono">{x.key}</span>
            {x.is_free ? <StatusPill tone="ok">{t("免费")}</StatusPill> : null}
          </span>
        );
      },
    },
    { key: "input", label: t("输入"), sort: (x) => x.input, cell: (x) => priceCell(x, "input") },
    { key: "output", label: t("输出"), sort: (x) => x.output, cell: (x) => priceCell(x, "output") },
    { key: "cache_read", label: t("缓存读取"), sort: (x) => x.cache_read, cell: (x) => priceCell(x, "cache_read") },
    { key: "cache_write", label: t("缓存写入"), sort: (x) => x.cache_write, cell: (x) => priceCell(x, "cache_write") },
    { key: "source", label: t("来源"), cell: (x) => priceSourceText(x.source) },
    {
      key: "updated_at",
      label: t("更新"),
      sort: (x) => x.updated_at || "",
      cell: (x) => (
        <div>
          {fmtTime(x.updated_at)}
          {x.updated_by ? <Sub>{x.updated_by}</Sub> : null}
        </div>
      ),
    },
    {
      key: "op",
      label: t("操作"),
      cell: (x) => {
        const ed = editingRow(x.key);
        if (ed) {
          return (
            <span className="flex gap-2">
              <Button variant="primary" size="sm" onClick={save}>
                {t("保存")}
              </Button>
              <Button variant="outline" size="sm" onClick={() => setEditing(null)}>
                {t("action.cancel")}
              </Button>
            </span>
          );
        }
        return (
          <span className="flex gap-2">
            {!x.is_free && isZeroPrice(x) ? (
              <button
                type="button"
                className={btnClass("ghost", "sm", "text-muted-foreground hover:text-foreground")}
                title={t("标为免费")}
                onClick={() => markFree([x.key])}
              >
                {t("标为免费")}
              </button>
            ) : null}
            <button type="button" className={btnClass("ghost", "sm")} onClick={() => startEdit(x)}>
              {t("编辑")}
            </button>
            <button
              type="button"
              className={btnClass("ghost", "sm", "text-destructive hover:bg-destructive/10")}
              onClick={async () => {
                if (!confirm(t("删除价目「{key}」？删除后将按默认价目计算。", { key: x.key }))) return;
                try {
                  await sendJSON(`/api/prices?key=${encodeURIComponent(x.key)}`, "DELETE");
                  onChanged();
                } catch (err) {
                  setMsg((err as Error).message);
                }
              }}
            >
              {t("删除")}
            </button>
          </span>
        );
      },
    },
  ];
  const aliasCols: Col<PriceAlias>[] = [
    { key: "usage_key", label: t("用量名称"), sort: (x) => x.usage_key, cell: (x) => <span className="font-mono">{x.usage_key}</span> },
    {
      key: "price_key",
      label: t("对应价目"),
      sort: (x) => x.price_key,
      cell: (x) => (
        <button
          type="button"
          title={t("在价目表中筛选「{key}」", { key: x.price_key })}
          aria-label={t("在价目表中筛选 {key}", { key: x.price_key })}
          className="rounded-md px-1.5 py-0.5 text-left font-mono text-primary hover:bg-primary/10"
          onClick={() => {
            setQ(x.price_key);
            document.querySelector("main")?.scrollTo({ top: 0, behavior: "smooth" });
          }}
        >
          {x.price_key}
        </button>
      ),
    },
    { key: "note", label: t("备注"), cell: (x) => x.note || "—" },
    {
      key: "state",
      label: t("状态"),
      hint: t("已有同名价目时别名不生效"),
      cell: (x) =>
        priceKeys.has(x.usage_key) ? <StatusPill tone="warn">{t("已有同名价目")}</StatusPill> : <StatusPill tone="ok">{t("已绑定")}</StatusPill>,
    },
    {
      key: "op",
      label: t("操作"),
      cell: (x) => (
        <button
          type="button"
          className={btnClass("ghost", "sm", "text-destructive hover:bg-destructive/10")}
          onClick={async () => {
            if (!confirm(t("解除绑定「{key}」？解除后将按默认价目计算。", { key: x.usage_key }))) return;
            try {
              await sendJSON(`/api/prices/aliases?key=${encodeURIComponent(x.usage_key)}`, "DELETE");
              onChanged();
            } catch (err) {
              setMsg((err as Error).message);
            }
          }}
        >
          {t("解除")}
        </button>
      ),
    },
  ];
  if (error) return <ErrorState message={error} onRetry={retry} />;
  if (!data) return <Skeleton cards={2} />;
  const tokensOf = (rows: UnmappedModel[]) => rows.reduce((n, m) => n + (m.tokens || 0), 0);
  // 待处理里的一行：待补价型号、网关路由分组、模型名未上报共用同一套动作，都可以标记「不计价」。
  // 候选「采用」按钮只在机器给出候选时出现（模型名未上报 / 网关路由分组通常没有）。
  const renderUnmappedRow = (m: UnmappedModel) => {
    const top = m.candidates?.[0];
    const ed = pendingEdit && pendingEdit.key === m.key ? pendingEdit : null;
    if (ed) {
      return (
        <div key={m.key} className="rounded-md border border-surface-border px-2.5 py-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-mono text-label">{m.key}</span>
            <PriceInputs form={ed} onChange={setPendingEdit} />
            <span className="ml-auto flex gap-2">
              <Button variant="primary" size="sm" onClick={savePending}>
                {t("保存")}
              </Button>
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  setPendingEdit(null);
                  setPendingMsg("");
                }}
              >
                {t("action.cancel")}
              </Button>
            </span>
          </div>
          {pendingMsg ? <div className="mt-1"><Note tone="danger">{pendingMsg}</Note></div> : null}
        </div>
      );
    }
    return (
      <div key={m.key} className="flex flex-wrap items-center gap-2 rounded-md border border-surface-border px-2.5 py-2">
        <span className="font-mono text-label">{m.key}</span>
        <span className="text-caption text-muted-foreground">{fmtNum(m.tokens)} Token</span>
        <span className="ml-auto flex flex-wrap items-center gap-2">
          {top ? (
            <Button
              variant="primary"
              size="sm"
              title={t("按「{key}」计价（{why}）", { key: top.price_key, why: suggestWhy(top.why) })}
              onClick={() => bindAlias(m.key, top.price_key)}
            >
              {t("采用 {key}", { key: top.price_key })}
            </Button>
          ) : null}
          <Button variant="outline" size="sm" onClick={() => setPickerFor(pickerFor === m.key ? "" : m.key)}>
            {t("选价目")}
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              setPendingEdit({ ...emptyPriceForm, key: m.key });
              setPendingMsg("");
              setPickerFor("");
            }}
          >
            {t("补价")}
          </Button>
          {looksFree(m.key) ? (
            <Button variant="outline" size="sm" title={t("创建免费模型，单价为 0")} onClick={() => markFree([m.key])}>
              {t("标为免费")}
            </Button>
          ) : null}
          <Button
            variant="outline"
            size="sm"
            title={t("标记为不计价")}
            onClick={() => ignoreUsage(m.key)}
          >
            {t("不计价")}
          </Button>
        </span>
        {pickerFor === m.key ? (
          <PricePicker
            items={data.items}
            candidates={m.candidates || []}
            onPick={(k) => bindAlias(m.key, k)}
            onClose={() => setPickerFor("")}
          />
        ) : null}
      </div>
    );
  };
  return (
    <div className="space-y-4">
      <LoadingBar active={loading} />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SearchBox value={q} onChange={setQ} placeholder={t("搜索模型或价目")} />
        <span className="text-caption text-muted-foreground">{t("单位 USD / 百万 Token")}</span>
      </div>
      <Note>{t("费用按 Multica 官方价优先估算，未收录的型号可使用本页价目补充。")}</Note>
      {msg ? <Note tone="danger">{msg}</Note> : null}
      {pendingCount > 0 || ignoredRows.length > 0 ? (
        <div id="unmapped-models">
        <Card
          title={
            unmappedGroups.actionable.length > 0
              ? t("待补价：{n} 个型号尚未对应价目", { n: fmtNum(unmappedGroups.actionable.length) })
              : pendingCount > 0
                ? t("待处理：{n} 个用量尚未对应价目", { n: fmtNum(pendingCount) })
                : t("不计价：{n} 个用量已忽略", { n: fmtNum(ignoredRows.length) })
          }
          extra={
            <span className="text-caption text-muted-foreground">
              {t("近 {days} 天 · {summary}", {
                days,
                summary:
                  pendingCount > 0
                    ? t("{tokens} Token 未计入费用（{pct}）", { tokens: fmtNum(pendingTokens), pct: fmtPct(pendingShare) })
                    : t("已忽略 {n} 个用量", { n: fmtNum(ignoredRows.length) }),
              })}
            </span>
          }
        >
          {unmappedGroups.actionable.length > 0 ? (
            <section>
              <p className="text-caption text-muted-foreground">
                {t("待补价型号 · {n} 个 · {tokens} Token", { n: fmtNum(unmappedGroups.actionable.length), tokens: fmtNum(tokensOf(unmappedGroups.actionable)) })}
              </p>
              <Collapsible items={unmappedGroups.actionable}>
                {(shown) => <div className="mt-1.5 space-y-1.5">{shown.map(renderUnmappedRow)}</div>}
              </Collapsible>
            </section>
          ) : null}
          {unmappedGroups.gateway.length > 0 ? (
            <section className={unmappedGroups.actionable.length > 0 ? "mt-4 border-t border-border pt-3" : ""}>
              <p className="text-caption text-muted-foreground">
                {t("网关分组名称 · {n} 个 · {tokens} Token", { n: fmtNum(unmappedGroups.gateway.length), tokens: fmtNum(tokensOf(unmappedGroups.gateway)) })}
              </p>
              <p className="mt-1 text-caption text-muted-foreground">
                {t("这些名称是网关分组，不是具体模型；确认对应的实际模型后可绑定价目。")}
              </p>
              <Collapsible items={unmappedGroups.gateway}>
                {(shown) => <div className="mt-1.5 space-y-1.5">{shown.map(renderUnmappedRow)}</div>}
              </Collapsible>
            </section>
          ) : null}
          {unmappedGroups.unreported.length > 0 ? (
            <section
              className={
                unmappedGroups.actionable.length > 0 || unmappedGroups.gateway.length > 0
                  ? "mt-4 border-t border-border pt-3"
                  : ""
              }
            >
              <p className="text-caption text-muted-foreground">
                {t("未上报模型 · {n} 个 · {tokens} Token", { n: fmtNum(unmappedGroups.unreported.length), tokens: fmtNum(tokensOf(unmappedGroups.unreported)) })}
              </p>
              <p className="mt-1 text-caption text-muted-foreground">
                {t("客户端未上报模型名称，可更新对应工具，或手动选择价目。")}
              </p>
              <Collapsible items={unmappedGroups.unreported}>
                {(shown) => <div className="mt-1.5 space-y-1.5">{shown.map(renderUnmappedRow)}</div>}
              </Collapsible>
            </section>
          ) : null}
          {ignoredRows.length > 0 ? (
            <section className={pendingCount > 0 ? "mt-4 border-t border-border pt-3" : ""}>
              <p className="text-caption text-muted-foreground">
                {t("已忽略（不计价） · {n} 个 · {tokens} Token", { n: fmtNum(ignoredRows.length), tokens: fmtNum(tokensOf(ignoredRows)) })}
              </p>
              <p className="mt-1 text-caption text-muted-foreground">
                {t("不计入未维护价格提醒，费用按 0 计；需要时可恢复处理。")}
              </p>
              <Collapsible items={ignoredRows}>
                {(shown) => (
                  <div className="mt-1.5 space-y-1.5">
                    {shown.map((m) => (
                      <div
                        key={m.key}
                        className="flex flex-wrap items-center gap-2 rounded-md border border-surface-border px-2.5 py-2"
                      >
                        <span className="font-mono text-label">{m.key}</span>
                        <span className="text-caption text-muted-foreground">
                          {m.tokens > 0 ? fmtNum(m.tokens) + " Token" : t("近 {days} 天暂无用量", { days })}
                        </span>
                        <span className="ml-auto">
                          <Button
                            variant="outline"
                            size="sm"
                            title={t("恢复计价处理")}
                            onClick={() => restoreIgnored(m.key)}
                          >
                            {t("恢复处理")}
                          </Button>
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </Collapsible>
            </section>
          ) : null}
        </Card>
        </div>
      ) : null}
      <Card
        title={<Heading>{t("价目表")}</Heading>}
        extra={
          <span className="flex flex-wrap items-center gap-2">
            <Seg
              label={t("筛选")}
              value={filter}
              onChange={setFilter}
              options={
                [
                  ["all", t("全部 {n}", { n: fmtNum(all.length) })],
                  // 计数为 0 的筛选项不显示：选不出东西的筛选只是噪音。
                  ...(freeCount ? ([["free", t("免费 {n}", { n: fmtNum(freeCount) })]] as Array<[PriceFilter, string]>) : []),
                ] as Array<[PriceFilter, string]>
              }
            />
            {freeLooking.length ? (
              <Button
                variant="outline"
                size="md"
                title={t("将当前列表中 {n} 个免费候选标为免费", { n: freeLooking.length })}
                onClick={() => markFree(freeLooking.map((x) => x.key))}
              >
                {t("标记免费 {n} 条", { n: freeLooking.length })}
              </Button>
            ) : null}
            <Button variant="outline" size="md" onClick={() => setImportOpen(!importOpen)}>
              {t("导入价目")}
            </Button>
            <Button variant="primary" size="md" onClick={() => startNew()}>
              {t("新增价目")}
            </Button>
          </span>
        }
      >
        {importOpen ? (
          <div className="mb-3 rounded-md border border-surface-border p-3">
            <div className="mb-2 flex items-center justify-between gap-3">
              <span className="text-caption text-muted-foreground">
                {t("按模型名称覆盖已有记录，未提及的行保持不变；已标记免费的模型在导入价格为 0 时保留标记。")}
              </span>
              <Button variant="ghost" size="sm" onClick={() => setImportOpen(false)}>
                {t("关闭")}
              </Button>
            </div>
            <form
              className="space-y-2"
              onSubmit={async (e) => {
                e.preventDefault();
                setMsg("");
                setSkipped([]);
                try {
                  const parsed = JSON.parse(raw.trim());
                  const prices = Array.isArray(parsed) ? parsed : parsed.prices;
                  if (!Array.isArray(prices) || !prices.length) throw new Error(t("文件中没有价目数据。"));
                  const res = await sendJSON<{ imported: number; skipped?: { key: string; reason: string }[] }>(
                    "/api/prices/import",
                    "POST",
                    { prices },
                  );
                  setRaw("");
                  setFileName("");
                  // 被跳过的条目必须列出来：以前只回条数，管理员以为全量进去了。
                  setSkipped(res.skipped || []);
                  if (res.skipped?.length)
                    setMsg(t("已导入 {imported} 条，跳过 {skipped} 条，见下方明细。", { imported: res.imported, skipped: res.skipped.length }));
                  onChanged();
                } catch (err) {
                  setMsg((err as Error).message);
                }
              }}
            >
              <textarea value={raw} onChange={(e) => setRaw(e.target.value)} rows={4} className="w-full rounded-md border border-surface-border bg-card p-2 font-mono text-caption outline-none focus:ring-2 focus:ring-ring" placeholder='{"prices":[...]}' />
              {preview ? (
                <p className="text-caption text-muted-foreground">
                  {"error" in preview
                    ? t("预览失败：{error}", { error: preview.error ?? "" })
                    : t("将导入 {total} 条：新增 {added} 条，覆盖 {updated} 条。", {
                        total: fmtNum(preview.total),
                        added: fmtNum(preview.added),
                        updated: fmtNum(preview.updated),
                      })}
                </p>
              ) : null}
              <div className="flex flex-wrap items-center gap-2">
                <input
                  ref={fileRef}
                  type="file"
                  accept="application/json,.json"
                  className="hidden"
                  onChange={async (e) => {
                    const file = e.target.files?.[0];
                    e.target.value = "";
                    if (!file) return;
                    setMsg("");
                    setFileName(file.name);
                    setRaw(await file.text());
                  }}
                />
                <Button variant="outline" size="md" onClick={() => fileRef.current?.click()}>
                  {t("选择 JSON 文件")}
                </Button>
                <Button variant="primary" size="md" type="submit" disabled={!!preview && "error" in preview}>
                  {t("导入")}
                </Button>
                {fileName ? <span className="text-caption text-muted-foreground">{t("已读取 {name}", { name: fileName })}</span> : null}
              </div>
              {skipped.length ? (
                <Note tone="warn">
                  <p>{t("以下 {n} 条没有导入：", { n: skipped.length })}</p>
                  <Collapsible items={skipped}>
                    {(shown) => (
                      <ul className="mt-1.5 space-y-0.5">
                        {shown.map((s, i) => (
                          <li key={`${s.key}-${i}`} className="text-label">
                            <span className="font-mono">{s.key || t("（空名称）")}</span>
                            <span className="text-muted-foreground"> — {skipReasonText(s.reason)}</span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </Collapsible>
                </Note>
              ) : null}
            </form>
          </div>
        ) : null}
        {rowMsg ? <div className="mb-2"><Note tone="danger">{rowMsg}</Note></div> : null}
        <PagedTable
          rows={items}
          cols={cols}
          empty={
            <EmptyState
              title={
                needle
                  ? t("没有匹配「{q}」的价目", { q: q.trim() })
                  : filter === "free"
                    ? t("没有已确认免费的价目")
                    : t("还没有模型价目")
              }
              hint={
                needle
                  ? t("换个模型名称搜索，或清除搜索条件查看全部价目。")
                  : filter === "free"
                    ? t("切换到「全部」可查看完整价目表。")
                    : t("可点击右上角「新增价目」，或导入 JSON 价目文件。")
              }
              action={
                needle ? (
                  <Button variant="outline" size="md" onClick={() => setQ("")}>
                    {t("清除搜索")}
                  </Button>
                ) : filter === "free" ? (
                  <Button variant="outline" size="md" onClick={() => setFilter("all")}>
                    {t("查看全部")}
                  </Button>
                ) : (
                  <Button variant="outline" size="md" onClick={() => setImportOpen(true)}>
                    {t("导入价目")}
                  </Button>
                )
              }
            />
          }
          exportName={t("价目")}
          csvHeaders={[t("模型名称"), t("输入"), t("输出"), t("缓存读取"), t("缓存写入"), t("免费"), t("来源"), t("更新时间"), t("更新人")]}
          csv={(x) => [x.key, x.input, x.output, x.cache_read, x.cache_write, x.is_free ? t("是") : t("否"), priceSourceText(x.source), x.updated_at || "", x.updated_by || ""]}
          prepend={
            editing && editing.isNew ? (
              <tr className="border-b border-table-row-border bg-muted/20">
                <td className="px-4 py-3.5">
                  <input
                    value={editing.form.key}
                    placeholder={t("模型名称（与上报名称一致）")}
                    className="h-6 w-56 rounded-md border border-surface-border bg-card px-2 text-caption"
                    onChange={(e) => setEditing({ ...editing, form: { ...editing.form, key: e.target.value } })}
                  />
                </td>
                <td className="px-4 py-3.5" colSpan={4}>
                  <div className="flex flex-wrap items-center gap-2">
                    <PriceInputs form={editing.form} onChange={(form) => setEditing({ ...editing, form })} />
                  </div>
                </td>
                <td className="px-4 py-3.5" />
                <td className="px-4 py-3.5" />
                <td className="px-4 py-3.5">
                  <span className="flex gap-2">
                    <Button variant="primary" size="sm" onClick={save}>
                      {t("保存")}
                    </Button>
                    <Button variant="outline" size="sm" onClick={() => setEditing(null)}>
                      {t("action.cancel")}
                    </Button>
                  </span>
                </td>
              </tr>
            ) : null
          }
        />
      </Card>
      {aliases.length ? (
        <Card title={<Heading>{t("已绑定别名")}</Heading>}>
          <PagedTable
            rows={aliases}
            cols={aliasCols}
            rowKey={(x) => x.usage_key}
            exportName={t("别名映射")}
            csvHeaders={[t("用量名"), t("按哪条价目算"), t("备注"), t("状态")]}
            csv={(x) => [x.usage_key, x.price_key, x.note || "", priceKeys.has(x.usage_key) ? t("已有同名价目") : t("已绑定")]}
          />
        </Card>
      ) : null}
      <Card title={<Heading>{t("近 {days} 天自动匹配的型号", { days })}</Heading>}>
        {hits.length ? (
          <PagedTable
            rows={hits}
            cols={hitCols()}
            rowActions={(x) => [
              { label: t("复制用量名称"), value: x.usage_key },
              { label: t("复制对应价目"), value: x.catalog_key },
            ]}
            rowKey={(x) => x.usage_key}
            exportName={t("自动匹配的型号")}
            csvHeaders={[t("用量名称"), "Token", t("匹配方式"), t("对应价目"), t("来源"), t("输入"), t("输出"), t("缓存读取"), t("缓存写入"), t("免费")]}
            csv={(x) => [x.usage_key, x.tokens, hitHow(x.how), x.catalog_key, hitSource(x.source), x.input, x.output, x.cache_read, x.cache_write, x.free ? t("是") : t("否")]}
          />
        ) : (
          <p className="text-caption text-muted-foreground">
            {data.hits.length ? t("当前没有匹配记录。") : t("近 {days} 天没有自动匹配的型号。", { days })}
          </p>
        )}
      </Card>
    </div>
  );
}
