# 设计语言（Control Plane）

本文件是控制台前端的唯一设计规范；实现以 `frontend/src/styles/tokens.css` 与 `frontend/src/components/` 为准。改界面前先读这一页，改规则先改本文件。

## 原则

1. **单一来源**：颜色、字号、圆角、间距、阴影只来自 `tokens.css`；组件里不写裸色值（`#fff`、`oklch(...)`）。
2. **数据视图口径优先**：指标名称、单位、精度、空值写法与 Multica 官方一致；数据 / 统计页的图表形态以 Multica 为母版。
3. **同一套治理页面语言**：总览、统计、运行、治理、运行监控共用控制台壳层、排版、表格、按钮、卡片、表单与弹窗。
4. **先分析、后明细**：全站只有一条页面骨架，槽位可省略、顺序不可变。
5. **克制**：一屏只保留一个主操作（`primary`），其余用描边 / 幽灵 / 文字按钮；不加装饰性图标或阴影。
6. **边界只选一种**：卡片用底色差 + 极浅描边（无阴影）；表格在卡片内用圆角细边框容器承载、内部只用行线；卡片之间靠留白，不混用三种。

## 页面骨架（五槽）

1. **页签**（可选）：内容区首行，统一用 `components/tabs.tsx` 的 `Tabs`（如统计页的用量 / 错误）。
2. **告警条**（可选）：异常型告警放 KPI 前；口径说明类 `Note` 放 KPI 后，每页最多 1 条，同一口径不重复。
3. **KPI 带**（可选）：每页最多 1 条页面级 `KpiStrip`（3–5 格，统一用 `Kpi` / `KpiStrip`）。KPI 标签纯文字不挂图标；标准控件统一 32px 高（`h-8`，13px 字号）。
4. **分析区**（可选）：所有图表 / 分布 / 趋势都在主表之前；1 张卡或一行 ≤2 张卡，有主表时分析区总高目标 ≤520px。卡内可用 `Seg` 切换视图；禁止在分析卡内嵌 `PagedTable`。
5. **主表卡**（可选）：必须有标题；工具栏（`SearchBox` + 筛选 + 清空 / 主操作）固定在卡内标题下方；表格统一复用 `PagedTable`。主表之后只放次级明细，不再出现图表。

- 同一行的多张卡片必须等高：卡片行用网格默认拉伸，不加 `items-start` / `self-start`。
- 同一页多个时间口径必须显式标注；页头时间按钮统一「近 N 天」文案。
- 筛选顺序统一为「关键词搜索 → 条件筛选 → 时间范围（最后）」。
- 工具条默认把搜索框与筛选项放在同一行：筛选项作为 `SearchBox` 的 `children` 同排渲染，计数放在同行最右侧，`flex-wrap` 放不下时自动换行；搜索框在任何容器固定 `max-w-sm`，占位文案用「 / 」分隔。
- 互斥且选项 ≤5 项用 `Seg`；选项多或长列表用 `SearchSelect`（选项总数 ≤8 且未显式 `searchable` 时只做普通下拉，不显示搜索框），仍支持方向键 / 回车 / Esc；原生 `<select>` 只用于弹窗表单。
- 跳转入口要有按钮形状：跨页 / 查看明细统一用 `Button`。主操作 `primary` 为实心反相按钮，次操作 `outline` 为描边按钮，`ghost` 用于图标与低强调动作；卡片标题行、提示条、弹窗底部、分页栏用 `size="md"`（h-8），表格行内操作 `size="sm"`（h-6）。
- 口径说明用 `Note`，纯补充说明用 `text-caption text-muted-foreground`；成功 / 失败反馈用 `Note`，整页失败用 `ErrorState`。

## 尺度与颜色

- **圆角五档**：控件 `rounded-md`（6px）/ 浮层与提示 `rounded-lg`（8px）/ 内侧表格容器 `rounded-xl`（12px）/ 卡片与 Modal `rounded-2xl`（16px）/ 胶囊 `rounded-full`；装饰小方块可用 `rounded-sm`。
- **字号**：只用 token class（`text-micro` / `text-caption` / `text-label` / `text-body` / `text-title-sm` / `text-title` / `text-kpi`）；不写任意值。关键数值与标题用 `font-semibold`（600）。
- **表格**：按分页条数完整展开，不做容器内纵向滚动（只允许横向 `overflow-x-auto`）；表头浅灰底、不吸顶、无斑马纹、只用 1px 行线；表头 13px / 500，单元格 14px / `px-4 py-3.5`；数字列右对齐；空值显示 `-`；表头口径说明用 `CircleHelp` 问号图标；行操作列必须有「操作」标题，菜单用 portal 挂到 body 并在视口内翻转。
- **排序**：不设「排序指标」选择器；表头点击切换升降序（`PagedTable` 的 `initialSort` / `onSortChange`），默认排序与箭头一致。
- **摘要卡**（总览任务进度 / 运行时）：统一 `SummaryHero`（双大号数字）→ `SummaryBar`（占比条）→ `SummaryLegend`（图例 + 口径）→ `SummaryTiles`（3 格或 4 格浅灰内嵌指标）。
- **语义色**：状态用 `success` / `warning-strong` / `destructive` / `info`（必须色 + 文字双编码）；浅色 `--warning` 只用于填充 / 描边 / 图标，文字用 `--warning-strong`。
- **图表色**：有序量用 `chart-1..5` 单一蓝色相明度阶梯；无序堆叠图（3–6 段）用 `dv-cat-1..10` 定性色板；「其他」用 `dv-cat-other`；不得用 alpha 制造更弱文字色。
- **部署类型**：`local` 本地 / `cloud` 云端（兼容 `cloud_service` 云服务）；总览与运行时摘要展示本地 / 云端 / 缓存命中三格，其中云端 = `cloud + cloud_service`。

## 组件清单（只保留一套）

| 类别 | 组件 |
| --- | --- |
| 页壳与标题 | `App` 壳层、`page-props`、页面标题行（标题 + 数据截至 + 时间范围 / 刷新） |
| 布局 | `Card`、`KpiStrip` / `Kpi`、`Note`、`ErrorState`、`EmptyState`、`LoadingBar`、`Skeleton`、`Tabs` |
| 控件 | `Button` / `btnClass`、`SearchBox`、`SearchSelect`、`Seg`、`Pager`、`ReportFilterControls` |
| 数据展示 | `PagedTable` / `Cell`、`StatusPill` / `StatusBadge`、`Sub`、`Collapsible`、`ShareBar`、`ToolbarRow` / `TableCard`、`FailureBreakdown` |
| 摘要与卡片 | `SummaryHero` / `SummaryBar` / `SummaryLegend` / `SummaryTiles` / `SummaryTile`、`MiniMetric`、`RuntimeAnalysisCard` |
| 浮层 | `Modal`（Radix Dialog：焦点陷阱、Esc、遮罩关闭）、`CommandPalette` |
| 表单 | `Field`、`Heading`、原生输入 + `form-*` 样式 |
| 图表 | `recharts` + `chart-style.ts` 常量（网格、轴、tooltip、柱圆角） |

规则：新增页面先找已有组件；不得在页面里重写按钮、表格、弹窗或 badge。确需新组件时放在 `frontend/src/components/` 并在本表登记。

## 页面模板

1. **总览**：页头 → KPI 带 → 并排摘要卡（任务进度 / 运行时，使用 `Summary*` 母版）→ 排行榜 / 明细表。
2. **统计分析 / 列表页**：页签（可选）→ 页头筛选（模块 / 归属 → 时间范围）→ KPI → 分析卡（分布 / 趋势，在表前）→ 主表卡（工具栏 + `PagedTable`）→ 次级明细。
3. **运行监控**：KPI → 实例 / 队列 / 数据新鲜度状态卡 → 失败运行分类表。
4. **治理页**：模型价目与操作日志使用统一主表卡与工具栏；写操作必须有成功 / 失败 `Note` 反馈与审计。

## 2026-12-24 同步要点（v0.13.1 一致性优化）

- 总览摘要卡统一母版；运行时摘要三格为本地 / 云端 / 缓存命中（云端 = cloud + cloud_service，兼容上游 `runtime_mode=cloud` 与历史 `cloud_service`）。
- 客户端页移除「活跃客户端 / 客户端安装」指标（按 `install_id` 去重，口径噪声大；接口字段保留，页面不再展示）。
- 版本分布迁至运行时页的「版本与运行分布」卡（守护进程版本 / 工具版本 / 运行时分布用 Seg 切换）；版本摘要用通用版本口径（最新版本 / 其他版本 / 自定义·未上报），不再做内部定制版本线优先。
- 用量页与总览排行榜取消排序指标选择器，改为表头点击升降序。
- 搜索与筛选合并到同一行；操作日志、客户端、智能体、运行时、统计、模块统一；操作日志默认分页与其他列表统一为 10 条/页。
- 表格按分页条数完整展开、圆角统一五档、操作列规范、问号口径图标、长表格菜单不溢出。
- 界面文案以直白为主：运行监控/运行记录等说明去行话（如「检测」替换「探测」、「排队」替换「滞留」、「最近上报」替换「运行时心跳」）。

## 2026-12-25 同步要点（跨页深链与图表图例）

- 跨页跳转显式带目标页维度与筛选：跳统计页时必须带目标分类 `dim` 与搜索词——工作区行 → `dim=workspace`、模块的「查看这个模块的用量」→ `dim=project` 且带 `project_id` 让整页 KPI / 趋势也按该模块过滤、总览排行榜行 → 当前排行榜分类（成员维度在统计页的值是 `user`）；告警跳转按目标页真实支持的参数走（离线运行时 → 运行时页 `status=offline`、模型没有维护价格 → 价目页 `focus=unmapped` 定位未映射清单，不能跳到没有该筛选的页面搜状态词）。
- 页内视图状态写入 URL：客户端分析视图 `cview`（默认 `daily` 不写入）、运行时版本视图 `rv_tab` / `rv_view` / `rv_win`；刷新、复制链接与后退保持当前视图。
- 图表图例：图下方纯色块图例（色块 + 名称）整行居中（`flex flex-wrap justify-center`），其下覆盖天数 / 口径说明同块 `text-center`；图上方与汇总指标同行的图例保持左对齐、指标右置；带数值的竖排 / 网格图例保持两端对齐（名称左、数值与百分比右）。色块 `size-2`、色块与文字间距 `gap-1.5`、多项间距 `gap-x-4`，折线系列用短线标记。
- 客户端版本构成占比：按端取用户数 Top 4 + 其他；各端最新版（版本明细表 `status = latest`）即使人数排不进前 4 也单独占段并顶替第 4 名，原第 4 名及之后并入中性灰「其他」，最多 5 段（4 色 + 灰）；图例在最新版版本号旁标「最新」，与版本明细表同一口径。

## 国际化（i18n）

- 支持简体中文（`zh-CN`，源语言）与 English（`en`）；首次访问按浏览器语言选择（`zh*` → 简体中文，其余 → English），用户在左下角账号菜单或登录页切换后写入 `localStorage` 并刷新当前页面。
- 所有界面文案（JSX 文本、按钮、表头、占位符、提示条、空态/错误、`aria-label` / `title` 等）统一通过 `t("中文源文案")` 输出；动态文案使用整句模板与 `{name}` 占位符，例如 `t("共 {n} 条", { n })`，不要把句子拆成碎片拼接。
- 英文翻译统一维护在 `frontend/src/i18n/messages/en/*.ts`，key 与中文源文案逐字符一致；`npm run i18n:check` 检查缺失 key、未包装中文和重复冲突，已接入 `make ci`。
- 不翻译用户数据与专有名词：工作区 / 智能体 / 成员 / 标签名称、模型 ID、产品与工具名（Multica、Cursor、Claude Code 等）、协议与格式名（MCP、OIDC、CSV、URL、Token 等）。
- 日期、时间与数字格式使用 `getLocale()`；测试默认语言为 `zh-CN`，英文用例可通过 `setLocale("en")` 验证。
- 前端请求统一携带 `Accept-Language`（当前界面语言）；后端在 `internal/i18n` 解析，默认 `zh-CN`。
- 后端文案在响应边界本地化：`internal/api/localize.go` 的 `withLocalization` 只对英文 `/api/*` 请求缓冲并翻译 JSON 字符串；进程内报表缓存继续保存中文原始数据，不因语言切换串语种。静态映射与动态规则维护在 `internal/api/i18n_en.go` 与 `internal/api/i18n_en_ui.go`，涵盖运行监控、审计、角色 / 状态标签、校验与鉴权错误等。
- 演示样例数据（`DEMO_MODE=1`）中的中文实体名与说明由 `demoEnglish` 单独翻译，仅 `s.Demo` 为真时生效，真实数据与用户输入不会被改写。
- 审计 CSV 导出与登录纯文本错误按 `Accept-Language` 输出英文；用户原始数据（工作区名、备注、审计原因等）保持原文。
- 当前范围：前端界面文案与后端生成的界面文案全部中英双语；新增后端文案时同步补映射，并在 `internal/api/i18n_test.go` 补测试。

## 验收与约束

- `make ci` 必须通过：ESLint、`tsc --noEmit`、Vitest（含组件测试）。
- 新增页面需附带桌面与窄屏截图（demo 数据）。
- 禁止在页面出现 Tailwind 调色板颜色、裸 hex、任意字号；特殊数值必须写入本文件说明理由。
- 交互文案：不写实现细节（不暴露内部字段名、错误码）；空态给下一步，不写空泛「暂无数据」。
- 状态与口径提示放在列头 ⓘ 或 `Note` 提示条，不在页面堆说明文字。
