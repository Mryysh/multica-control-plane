# 设计规范

前端设计以 `frontend/src/styles/tokens.css` 与 `frontend/src/components/` 为准。修改界面前先阅读本文件。

## 原则

1. 单一来源：颜色、字号、圆角、间距、阴影仅使用 `tokens.css` 中的 token，禁止裸色值与任意字号。
2. 口径一致：指标名称、单位、精度、空值写法及图表语义与 Multica 官方界面一致。
3. 结构统一：各页面复用同一壳层、导航、表格、卡片、表单与弹窗。
4. 先分析后明细：页面按「页签 → 提示 → KPI → 分析区 → 主表 → 次级明细」组织。
5. 主操作唯一：每屏保留一个 `primary` 操作，其余使用 `outline` 或 `ghost`。
6. 边界一致：卡片使用底色与细描边，不使用阴影；卡内表格使用圆角边框容器与行线。

## 设计语言：静默信号（Quiet Signal）

面向只读治理与可观测场景的 Operate 模式：克制、证据先行，让数字与状态成为视觉焦点。以 Multica 的 token 与中文术语为根，方法来源只借规则、不照搬品牌外观：taste-skill（Dashboard 任务优先、数据图与反模板禁令）、awesome-design-md（表面阶梯、1px 发丝边界、单一强调色）、ui-ux-pro-max-skill（App Shell 与可访问性检查）、impeccable（Operate 模式、状态完整、反 AI slop）。

- **证据优先**：每个 KPI 与图表都要有口径、分母或时间范围；筛选、页签、下钻状态写入 URL；告警只在有真实异常时出现并直接跳到处理页。
- **静默表面，单一信号色**：壳层与卡片保持中性表面与发丝边界（`surface-border`，无卡片阴影）；品牌蓝只用于焦点环、侧栏激活条 / 激活图标、页签下划线与主图表序列；语义色只表达状态。主操作保持近黑实心，品牌蓝不做大面积填充。
- **精确排版**：系统字体栈保证中英混排一致；字重上限 600；数值、日期与比例使用 `tabular-nums`；`text-caption` / `text-micro` 仅用于元信息与表头，正文用 `text-label` / `text-body`。
- **克制动效**：只保留状态反馈（150–200ms），图表不做入场动画；`prefers-reduced-motion` 下直接到终态，加载条保留静态可见提示。
- **状态完整**：交互控件具备 default / hover / focus-visible / active / disabled；空态说明原因并给下一步动作，错误态给重试；状态同时用文字或图形表达，不只靠颜色。
- **组件签名**：`Seg` 是灰轨道上的浅色胶囊（激活态文字加粗、`ring-surface-border`，深色用 `surface-selected`）；`Tabs` 用品牌蓝下划线并支持 `←/→/Home/End`；KPI 走势用低对比微型柱状火花条（末柱强调），不画高饱和折线；告警条用带下划线的文字链，不用一排白按钮。

## 页面结构与交互

- 页签使用 `Tabs`；异常告警置于 KPI 前，口径说明 `Note` 置于 KPI 后，每页最多一条。
- 页面级 `KpiStrip` 为 3–5 格；标准控件高度 32px；分析卡位于主表之前，最多两张且总高不超过 520px。
- 主表卡包含标题、工具栏与 `PagedTable`；工具栏顺序为搜索 → 条件筛选 → 时间范围。
- 筛选项不超过 5 项时使用 `Seg`；选项较多时使用 `SearchSelect`（不超过 8 项使用普通下拉）；原生 `select` 仅用于弹窗表单。
- 跨页入口使用 `Button`；口径说明使用 `Note`；整页错误使用 `ErrorState`。

## 视觉规范

- 圆角：控件 6px、浮层 8px、表格容器 12px、卡片与弹窗 16px、胶囊使用全圆角。
- 字号仅使用 `text-micro` / `text-caption` / `text-label` / `text-body` / `text-title-sm` / `text-title` / `text-kpi`；标题与关键数值字重 600。
- 表格按分页完整展开，仅允许横向滚动；表头浅灰底、不吸顶、无斑马纹；数字列右对齐；空值显示 `-`。
- 排序通过表头点击切换，默认排序与箭头一致。
- 状态使用语义色并同时提供文字；浅色 `--warning` 仅用于填充与描边，文字使用 `--warning-strong`。
- 图表：有序量使用 `chart-1..5` 单色相阶梯，无序堆叠使用 `dv-cat-1..10`，「其他」使用 `dv-cat-other`。
- 摘要卡统一使用 `SummaryHero` → `SummaryBar` → `SummaryLegend` → `SummaryTiles`。
- 焦点：键盘焦点统一 2px 品牌蓝轮廓、偏移 2px；输入框沿用 `--ring`（指向品牌蓝）的 `focus:ring-2`。
- 状态色：浅色 `--success` 只用于图标与圆点，文字环比使用 `--success-strong`；危险实心按钮文字使用 `--destructive-foreground`。
- KPI 走势使用 `Spark` 微型柱状火花条；失败类指标用 `--chart-fail`。`Note` 的 warn 图标使用 `--warning-strong` 满足 3:1 图形对比。
- 卡片统一 `border-surface-border`；可点击行支持 `Enter` / `Space` 与 `aria-expanded`；`PagedTable` 支持传入带恢复动作的 `empty`。

## 组件

| 类别 | 组件 |
| --- | --- |
| 页壳与标题 | `App` 壳层、`page-props`、页面标题行 |
| 布局 | `Card`、`KpiStrip` / `Kpi`、`Note`、`ErrorState`、`EmptyState`、`LoadingBar`、`Skeleton`、`Tabs` |
| 控件 | `Button` / `btnClass`、`SearchBox`、`SearchSelect`、`Seg`、`Pager`、`ReportFilterControls` |
| 数据展示 | `PagedTable` / `Cell`、`StatusPill` / `StatusBadge`、`Sub`、`Collapsible`、`ShareBar`、`ToolbarRow` / `TableCard`、`FailureBreakdown` |
| 摘要卡 | `SummaryHero` / `SummaryBar` / `SummaryLegend` / `SummaryTiles` / `SummaryTile`、`MiniMetric`、`RuntimeAnalysisCard` |
| 浮层 | `Modal`（Radix Dialog）、`CommandPalette` |
| 表单 | `Field`、`Heading`、`form-*` 样式 |
| 图表 | `recharts` 与 `chart-style.ts` 常量 |

新增页面须复用已有组件；确需新组件时加入 `frontend/src/components/` 并更新本表。

## 页面模板

- 总览：页头 → KPI → 摘要卡（任务进度 / 运行时）→ 排行榜与明细表。
- 统计 / 列表：页签 → 页头筛选 → KPI → 分析卡 → 主表 → 次级明细。
- 运行监控：KPI → 实例 / 队列 / 数据新鲜度 → 失败运行分类表。
- 治理：模型价目与操作日志使用统一主表卡；写操作提供成功 / 失败反馈并写入审计。

## 路由与筛选

- 跨页跳转携带目标页的维度与筛选参数：工作区使用 `dim=workspace`；项目使用 `dim=project` 并带 `project_id`；成员使用 `dim=user`；离线运行时使用 `status=offline`；未映射价目使用 `focus=unmapped`。
- 视图状态写入 URL：客户端视图 `cview`，运行时版本视图 `rv_tab` / `rv_view` / `rv_win`。

## 国际化

- 支持简体中文（`zh-CN`，源语言）与 English（`en`）；默认跟随浏览器语言，可在账号菜单或登录页切换。
- 界面文案统一通过 `t("中文源文案")` 输出，动态内容使用 `{name}` 占位符；英文词典位于 `frontend/src/i18n/messages/en/*.ts`。
- 产品术语沿用上游中文：工作区、项目、任务、智能体、小队、运行时、成员、技能。
- 不翻译用户数据、模型 ID、产品名（Multica、Cursor、Claude Code 等）与协议 / 格式名（MCP、OIDC、CSV、URL、Token 等）。
- 日期与数字格式使用 `getLocale()`；前端请求携带 `Accept-Language`，后端在响应边界翻译生成的文案。
- 演示样例数据仅在 `DEMO_MODE` 下翻译；真实数据与用户输入保持原文。
- 新增文案或后端返回文案时同步补齐英文词典与映射，并运行 `npm run i18n:check`。

## 验收约束

- `make ci` 通过（ESLint、`tsc --noEmit`、Vitest、gofmt、go vet、go test、i18n check）。
- 界面改动提供演示数据截图（桌面与窄屏）。
- 禁止 Tailwind 调色板颜色、裸 hex 与任意字号；特殊数值须在本文件说明。
- 交互文案不暴露内部字段名或错误码；空态提供下一步操作。
- 状态与口径提示放在列头说明或 `Note` 中。
- 键盘可达：主流程可纯键盘操作，焦点环可见；页签支持方向键；可点行支持 Enter / Space。
- 界面验收覆盖浅色 / 深色、中文 / English、桌面 / 窄屏；动效需验证 `prefers-reduced-motion`。
- 新组件或 token 变更同步更新本文件与 `tokens.css` 注释。
