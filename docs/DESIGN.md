# 设计规范

前端设计以 `frontend/src/styles/tokens.css` 与 `frontend/src/components/` 为准。修改界面前先阅读本文件。

## 原则

1. 单一来源：颜色、字号、圆角、间距、阴影仅使用 `tokens.css` 中的 token，禁止裸色值与任意字号。
2. 口径一致：指标名称、单位、精度、空值写法及图表语义与 Multica 官方界面一致。
3. 结构统一：各页面复用同一壳层、导航、表格、卡片、表单与弹窗。
4. 先分析后明细：页面按「页签 → 提示 → KPI → 分析区 → 主表 → 次级明细」组织。
5. 主操作唯一：每屏保留一个 `primary` 操作，其余使用 `outline` 或 `ghost`。
6. 边界一致：卡片使用底色与细描边，不使用阴影；卡内表格使用圆角边框容器与行线。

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
