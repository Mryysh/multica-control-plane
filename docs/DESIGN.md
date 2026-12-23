# 设计语言 v0（Control Plane）

本文件是控制台前端的唯一设计规范；实现以 `frontend/src/styles/tokens.css` 与 `frontend/src/components/` 为准。改界面前先读这一页，改规则先改 ADR/本文件。

## 原则

1. **单一来源**：颜色、字号、圆角、间距、阴影只来自 `tokens.css`；组件里不写裸色值（`#fff`、`oklch(...)`）。
2. **数据视图口径优先**：指标名称、单位、精度、空值写法与 Multica 官方一致；数据 / 统计页的图表形态以 Multica 为母版。
3. **治理页面同一语言**：Audit / Prices / 访问名单等自建页共用控制台壳层、排版、表格、按钮、卡片、表单与弹窗；不再按页各抄一个外部产品。
4. **克制**：一屏只保留一个主操作（`primary`），其余用描边/幽灵/文字按钮；不加装饰性图标或阴影。
5. **边界只选一种**：卡片用底色差 + 极浅描边（无阴影）；表格用行线；分区用留白，不混用。

## 尺度

- **字号**：使用 token class：`text-micro`(11) / `text-caption`(12) / `text-label`(13) / `text-body`(14) / `text-title-sm`(16) / `text-title`(20) / `text-kpi`(20)；不写任意值 `text-[Npx]`。
- **间距**：4px 基准（`1=4 / 2=8 / 3=12 / 4=16 / 6=24`）；页面内容区 `px-6 py-6`，卡片内边距 `p-5 ~ p-6`，并排卡片 `items-start`。
- **圆角**（按用途固定）：`rounded-md` 控件 / `rounded-lg` 浮层与提示条 / `rounded-2xl` 卡片 / `rounded-full` 胶囊。
- **高度**：按钮 `sm h-6` / `md h-7`；表格行不设固定高度，`Cell` 被裁自动悬停提示。

## 颜色角色

- 语义色：`success` / `warning` / `destructive` / `info`（状态必须色 + 文字双编码）；不得用语义色做装饰。
- 图表有序色阶：`chart-1..5`（单一蓝色相明度阶梯）；无序类别：`dv-cat-1..10`（色相区分，按序取用）；「其他」桶用 `dv-cat-other`。
- 文字只有两档可读色：`--foreground` 与 `--muted-foreground`；`--faint-foreground` 仅用于非文字符号。
- 禁止 Tailwind 固定调色板（`text-gray-500`、`bg-white` 等）与内联颜色。

## 组件清单（只保留一套）

| 类别 | 组件 |
| --- | --- |
| 页壳与标题 | `App` 壳层、`page-props`、页面标题行（标题 + 数据截至 + 时间范围 / 刷新） |
| 布局 | `Card`、`KpiStrip` / `Kpi`、`Note`、`ErrorState`、`EmptyState`、`LoadingBar`、`Skeleton` |
| 控件 | `Button` / `btnClass`、`SearchBox`、`Seg`、`Tabs`、`Pager`、`ReportFilterControls` |
| 数据展示 | `PagedTable` / `Cell`、`StatusPill` / `StatusBadge`、`Sub`、`Collapsible`、`ShareBar` |
| 浮层 | `Modal`（Radix Dialog：焦点陷阱、Esc、遮罩关闭）、`CommandPalette` |
| 表单 | `Field`、`Heading`、原生输入 + `form-*` 样式 |
| 图表 | `recharts` + `chart-style.ts` 常量（网格、轴、tooltip、柱圆角） |

规则：新增页面先找已有组件；不得在页面里重写按钮、表格、弹窗或 badge。确需新组件时放在 `frontend/src/components/` 并在本表登记。

## 三个页面模板

1. **Overview**（总览）：页面标题行（标题 + 数据截至 + 时间范围/自动刷新/刷新）→ `KpiStrip` 指标带 → 趋势图 / 构成图 → 排行榜或明细表。
2. **List / Table**（列表页：工作区、模块、成员、智能体、运行时、客户端、运行记录、价目、审计、运行监控）：页头工具条（搜索 / 筛选 / 导出）→ `Card` 内 `PagedTable`（表头浅灰、行线、数字右对齐、合计行）→ 分页。
3. **Detail / Form**（详情与轻量表单：详情弹窗、模型价目、访问名单）：左/上信息与表单 → 主次按钮；写操作必须有反馈（成功 / 失败提示条）与审计。

## 验收与约束

- `make ci` 必须通过：ESLint、`tsc --noEmit`、Vitest（含组件测试）。
- 每个页面标注所用模板（见 PR 模板）；新增页面需附带桌面与窄屏截图（demo 数据）。
- 禁止在页面出现 Tailwind 调色板颜色、裸 hex、任意字号；特殊数值必须写入本文件说明理由。
- 交互文案：不写实现细节（不暴露内部字段名、错误码）；空态给下一步，不写空泛「暂无数据」。
- 状态与口径提示放在列头 ⓘ 或 `Note` 提示条，不在页面堆说明文字。
