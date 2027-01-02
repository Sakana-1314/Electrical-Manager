# UI 设计规范

## 原则

| 原则 | 要求 |
| --- | --- |
| 信息优先 | 视觉层级服务于业务信息，不做无意义装饰与重复说明 |
| 页头克制 | 页面名在布局顶部的很矮导航条里；页头只保留页级操作与统计标签，不在页头重复解释页面名称 |
| 一致分组 | 筛选、数据、详情、编辑统一使用卡片容器 |
| 单一主色 | 交互主色用蓝色；绿色只表达成功语义 |
| 复用优先 | 相同交互必须复用公共组件或全局样式，不复制页面级实现 |

## 设计令牌

令牌维护在 `web/src/theme.ts`（Naive UI 组件覆盖，明暗两套调色板）与 `web/src/styles.css`
（全局样式与 CSS 变量）。**下表的色值是浅色档**；深色档在 `styles.css` 的 `[data-theme='dark']` 里逐项覆盖，
两套同名同义，页面只引用变量、不写死颜色。

调色板按 **Apple HIG 的语义色体系**组织（label / separator / systemBackground / 系统强调色），
不按“第几档蓝”命名。两条硬约束：

- **一个颜色只表达一个含义**：主色只表示交互，成功 / 警告 / 危险只表示状态，均不用于装饰。
- **语义色成对出现**：`--color-*` 是文字与图标用的语义色（在页面底、卡片底上都 ≥ 4.5:1），
  `--color-*-fill` / `--color-primary-solid` 是承载白色文字的实底色。深色档里同一个蓝无法同时满足
  「白字 4.5:1」与「自身作为 13px 文字 4.5:1」，所以必须分开取值，不要在实底上用强调色。
- **表单控件只有一个填充**：输入框 / 下拉 / 日期 / 数字输入统一取 `theme.ts` 的 `common.inputColor`
  （与 `--color-field-surface` 同值）。不要在页面或全局样式里只给 `.n-input` 或 `.n-base-selection`
  上底色——那会让同一个筛选区出现两种控件底色（`theme.spec.ts` 会拦下这种写法）。

| 用途 | 变量 | 浅色档 | 深色档 |
| --- | --- | --- | --- |
| 主色（强调色：文字 / 图标 / 图形填充） | `--color-primary` | `#0062ce` | `#409cff` |
| 主色悬停 / 按下 | `--color-primary-hover` / `--color-primary-pressed` | `#0071ec` / `#0055b4` | `#64b0ff` / `#3d8ce0` |
| 主色实底（承载白字） / 悬停 | `--color-primary-solid` / `--color-primary-solid-hover` | `#0062ce` / `#0055b4` | `#0b6fd8` / `#0a63c0` |
| 主色浅背景 / 悬停 | `--color-primary-soft` / `--color-primary-soft-hover` | `#e8f1fe` / `#dbeafe` | `#0f2a44` / `#143354` |
| 主色浅边框 | `--color-primary-border` | `#b9d6fb` | `#1e4d7f` |
| 浅底上的主色文字 | `--color-primary-strong-text` | `#0062ce` | `#64b0ff` |
| 焦点环 | `--color-focus-ring` | `rgb(0 113 236 / 35%)` | `rgb(64 156 255 / 45%)` |
| 成功 / 成功实底 | `--color-success` / `--color-success-fill` | `#1d7c34` | `#30d158` / `#1f7a35` |
| 警告 / 警告实底 | `--color-warning` / `--color-warning-fill` | `#b25000` | `#ff9f0a` / `#a35a00` |
| 危险 / 危险实底 | `--color-danger` / `--color-danger-fill` | `#d70015` | `#ff6961` / `#c9342f` |
| 强文本 | `--color-text-strong` | `#1c1c1e` | `#ffffff` |
| 正文 | `--color-text` | `#3c3c43` | `#c7c7cc` |
| 弱文本 | `--color-text-muted` | `#6e6e73` | `#a1a1a8` |
| 次级弱文本 / 占位文字 | `--color-text-subtle` / `--color-placeholder` | `#757579` / `#6e6e73` | `#8e8e93` |
| 页面背景 | `--color-bg` | `#f2f2f7` | `#000000` |
| 卡片背景 | `--color-surface` | `#ffffff` | `#1c1c1e` |
| 弱化背景 | `--color-surface-soft` | `#fafafc` | `#242426` |
| 中性底色 | `--color-surface-muted` | `#e5e5ea` | `#2c2c2e` |
| 边框 | `--color-border` | `#d1d1d6` | `#3a3a3c` |
| 弱边框 | `--color-border-subtle` | `#e5e5ea` | `#2c2c2e` |
| 表头背景 / 文字 | `--color-table-header` / `--color-table-header-text` | `#f4f4f7` / `#3c3c43` | `#242426` / `#d1d1d6` |
| 行悬停 | `--color-table-row-hover` | `#f5f5f8` | `#2a2a2d` |
| 局部面板底色 / 悬停 | `--color-panel` / `--color-panel-hover` | `#f2f2f7` / `#e8e8ed` | `#1c1c1e` / `#2c2c2e` |
| 表单控件底色（输入 / 下拉 / 日期 / 数字输入共用） | `--color-field-surface` | `rgb(255 255 255 / 92%)` | `rgb(255 255 255 / 8%)` |
| 半透明表面底 | `--color-surface-translucent` | `rgb(255 255 255 / 86%)` | `rgb(28 28 30 / 86%)` |
| 悬浮磨砂玻璃底 / 描边 | `--color-glass-surface` / `--color-glass-border` | `rgb(250 250 252 / 78%)` / `rgb(0 0 0 / 8%)` | `rgb(28 28 30 / 78%)` / `rgb(255 255 255 / 12%)` |
| 悬浮控件阴影 | `--shadow-floating` | `0 8px 22px` + `0 1px 2px` + 顶部内高光 | 同结构，透明度更高 |
| 页面底色顶光 | `--page-glow` | 中性黑 3% 顶光 | 白色 4% 顶光 |
| 流水详情 Hero 底 | `--color-hero` | 白 → `#f7f7fa` | `#1c1c1e` → `#2c2c2e` |
| 加载遮罩底 / 卡片 | `--color-mask-surface` / `--color-overlay-surface` | `rgb(242 242 247 / 58%)` / `#ffffff` | `rgb(0 0 0 / 58%)` / `#2c2c2e` |
| 菜单材质底 / 描边 | `--color-menu-surface` / `--color-menu-border` | `rgb(255 255 255 / 84%)` / `rgb(0 0 0 / 10%)` | `rgb(44 44 46 / 82%)` / `rgb(255 255 255 / 12%)` |
| 菜单悬停底 / 选中底 / 选中文字 | `--color-menu-hover` / `--color-menu-selected` / `--color-menu-selected-text` | `rgb(0 0 0 / 6%)` / `rgb(0 113 236 / 10%)` / `#0062ce` | `rgb(255 255 255 / 9%)` / `rgb(64 156 255 / 24%)` / `#ffffff` |
| 菜单选中悬停底 | `--color-menu-selected-hover` | `rgb(0 113 236 / 16%)` | `rgb(64 156 255 / 32%)` |
| 菜单分隔线 / 投影 / 模糊 | `--color-menu-separator` / `--shadow-menu` / `--blur-menu` | `rgb(60 60 67 / 15%)` / 双层柔和投影 / `30px` | `rgb(84 84 88 / 55%)` / 更深投影 / `30px` |
| 登录页品牌面板底色 / 强调色 | `--login-brand-bg` / `--login-brand-accent` | `#000000` / `#409cff` | `#0b0b0d` / `#409cff`（比页面底高一档，保住左右分栏） |
| 登录页品牌面板边框 / 浅表面 | `--login-brand-border` / `--login-brand-surface` | `rgb(255 255 255 / 12%)` / `rgb(255 255 255 / 6%)` | 同左 |
| 登录页品牌面板次级文字 / 弱文字 | `--login-brand-muted` / `--login-brand-faint` | `rgb(235 235 245 / 62%)` / `rgb(235 235 245 / 38%)` | 同左 |
| 登录页品牌面板网格 / 极光光晕 | `--login-brand-grid` / `--login-brand-aurora-a` / `--login-brand-aurora-b` | 白 6% / 蓝 18% / 靛 16% | 白 6% / 蓝 24% / 靛 20% |
| 登录页品牌面板等宽字体 | `--login-brand-mono` | `ui-monospace, SFMono-Regular, Menlo, Consolas, monospace` | 同左 |

| 项 | 值 |
| --- | --- |
| 输入框 / 选择器 / 按钮圆角 | `9px` |
| 卡片圆角 | `14px` |
| 悬浮控件圆角 / 磨砂模糊 | 圆角矩形取克制的 `--radius-floating`（`8px`）；回顶圆钮为圆形、批量条为胶囊。所有底部悬浮控件（分页器 / 批量条 / 回顶圆钮）统一磨砂玻璃：`background: var(--color-glass-surface)` + `border: 1px solid var(--color-glass-border)` + `backdrop-filter: blur(var(--blur-floating)) saturate(140%)`（`--blur-floating: 18px`，附 `-webkit-backdrop-filter`）；投影统一 `--shadow-floating`（明确阴影 + 顶部玻璃高光，用于区分悬浮边界） |
| 卡片阴影 | `--shadow-card`；仅可交互统计卡片悬停用 `--shadow-card-hover` |
| 页面内容区内边距 | 四周统一 `--page-gap`（`8px`）；顶、左右、底与卡片之间的间距全部取同一值，不再上大下小或左右偏宽 |
| 页面一级区块间距 | `--page-gap`（`8px`，与内容区四周外边距一致）；统计卡片栅格间距 `--list-card-gap`（`18px`） |
| 卡片内边距 | 筛选 / 说明卡片 `--list-card-content-padding`（`14px 18px 18px`）；含表格的 `data-card` 内容区为 `0`，表格直接贴卡片边（见「数据表格」） |
| 表单栅格列间距 / 卡片栅格间距 | `20px` / `18px` |
| 字号档位 | 顶部导航条标题 `13px`（移动端 `15px`）；卡片 / 区块标题 `--list-card-title-size`（16px）；列表正文与表格 `--list-body-size` / `--list-table-font-size`（13px）；辅助说明 `--list-caption-size`（12px）。页面与列表页不再写死字号 |
| 控件尺寸 | 所有输入框 / 下拉 / 日期 / 数字输入统一 `--control-height`（34px）与 `--control-font-size`（13px）——列表页、筛选区、弹窗、登录页不再按 `size` 分档；文本域高度随内容。宽度用 `--control-width`（栅格内 100%）、`--control-width-short`（150px）、`--control-width-medium`（220px）、`--control-width-unit`（160px）；筛选操作按钮最小宽度 `--list-action-button-min-width`（88px）。多选下拉的已选值标签统一 `--control-tag-height`（20px）/ `--control-tag-font-size`（11px）/ `--control-tag-padding-x`（6px）/ `--control-tag-gap`（4px），不再用 Naive 默认的 24px / 14px 把 34px 控件撑满 |
| 控件字号 | 输入框 / 下拉 / 日期 / 数字输入的**文字与占位文字**、按钮、分页、表单标签统一走 `theme.ts` 的 `fontSizeMedium`（`13px`）；表格正文字号统一 `--list-table-font-size`（13px，由 `styles.css` 的 `.page .n-data-table-th/td` 覆盖），页面里的描述列表保持 `14px`（标签按小一档渲染，无需覆盖）——数据展示不跟着控件一起缩小。**弹窗内是统一口径**：描述列表、表格、提示都引用 `--dialog-body-size`（13px），不与表单标签分叉（见「弹窗统一排版」）。次要说明文字（`.muted`，如开关说明、表格里的型号副行）为 `--list-body-size`（13px）；详情弹窗标题右侧的更新时间用更小一档的 `.card-header-time`（`12px`） |

绿色仅用于完成、启用、正常等成功语义，不得表示普通主操作；页面底、卡片底、表头底与弱化底色都用**中性灰**，
不用蓝色系底色（蓝色只表示交互）。侧栏、抽屉等需要与白卡片和浅灰页面底拉开层次的区域用
`--color-surface-muted`。所有文字色在浅色 / 深色两档的页面底、卡片底、表头底上都已按 4.5:1 核算
（13px 正文所属档位），新加颜色必须同样核算后再进表。

## 界面外观（明 / 暗）

| 项 | 要求 |
| --- | --- |
| 档位 | 三档：`auto`（自动，跟随系统，默认）、`light`（浅色）、`dark`（深色）；档位存浏览器本地 `theme.mode`，不落库、不产生请求 |
| 入口 | 侧栏（移动端抽屉）左下角用户下拉里的「外观」二级菜单：鼠标悬浮父项「外观」，向右浮现自动 / 浅色 / 深色三档（下拉向上展开，子菜单空间不足时自动翻转），当前档勾选 |
| 解析 | `auto` 时用 `prefers-color-scheme` 实时判断；用户显式选择后固定该档，覆盖系统设置，刷新与换页都保持 |
| 落地 | 解析结果写到 `<html data-theme="light|dark">` 与 `color-scheme`；`styles.css` 的颜色令牌按该属性整套切换；Naive UI 组件由 `n-config-provider` 同时切到 `darkTheme` + 深色调色板覆盖 |
| 首屏 | `index.html` 在入口脚本前用同一规则预置 `data-theme`，避免刷新时先浅后深的闪烁；app 启动后再由 store 校正 |
| 不设快捷按钮 | 用户菜单之外不放独立的明暗切换图标，外观只从「外观」二级菜单切换（避免同一功能两个入口） |
| 新增样式 | 只引用上文令牌，不写死颜色；确需新颜色时先在设计令牌表里加一组浅 / 深值，再引用变量 |

### 登录页

| 项 | 要求 |
| --- | --- |
| 布局 | 桌面端左右分栏：左侧深色科技风品牌区（固定深色，不随外观档位切换），右侧表单卡片跟随明暗主题；窄屏（≤980px）隐藏左侧品牌区，由右侧顶部精简品牌头替代 |
| 左侧品牌区 | 深色底 + 细网格底纹（径向遮罩）+ 两片缓慢漂移的极光光晕 + 品牌行 + 等宽 eyebrow / 标语 + 三条能力点（`NIcon` 图标）+ 底部自动轮播的 AI 终端卡片（`LoginTerminal.vue`，逐字打字与 Thinking 动效，`prefers-reduced-motion` 时停用）+ 页脚；颜色一律引用 `--login-brand-*` 令牌 |
| 右侧表单区 | 卡片含等宽 badge + 标题 + 页签（默认「小程序扫码」，手机端为「小程序授权」，另一页签「账号密码」）；扫码 / 小程序授权面板统一用 title + description + 单一主操作展示准备 / 可用 / 过期 / 不可用状态，不再按加载 / 过期 / 各类失败各写一套分散文案；扫码页签通过 SSE 长连接接收 `confirmed` / `expired` 事件（服务端 15 秒心跳防 CDN 超时，前端断线自动重连），二维码图片白底保持可扫描；油猴脚本授权模式沿用同一卡片 |
| 动效 | 装饰动画仅限左侧品牌区的进度入场、极光漂移与终端打字；`prefers-reduced-motion` 时全部停用 |

小程序端**不提供手动档位**，直接使用 TDesign 官方主题文件 `miniprogram/theme.wxss`，靠 `prefers-color-scheme` 自动跟随设备深色模式：

| 项 | 要求 |
| --- | --- |
| 跟随方式 | `app.json` 保持 `darkmode: true` + `themeLocation: theme.json`；`theme.wxss` 的 `@media (prefers-color-scheme: light/dark)` 自动切换 `--td-*`。不写 storage、不提供「外观」入口、不注入 `themeClass` |
| 样式令牌 | `app.wxss` 第一行 `@import "theme.wxss";`；页面与组件只引用 `--app-*` 语义别名，别名全部指向官方 `--td-*`（如 `--app-bg: var(--td-bg-color-page)`、`--app-brand: var(--td-brand-color)`），因此颜色自动跟随系统 |
| 原生外观 | `theme.json` 的窗口底色与官方主题页面底色一致（浅色 `#f3f3f3` / 深色 `#181818`），状态栏与下拉区域由 `darkmode` 自动切换；导航栏由 `app-navbar` 内的 `t-navbar` 渲染 |
| 新增样式 | 页面与组件样式只引用 `--app-*` / `--td-*` 变量，不写颜色字面量，也不在页面里用 `@media (prefers-color-scheme)`；新增语义时先在 `app.wxss` 的 `page, .page` 别名块里映射到官方 `--td-*`（`npm run check` 在 `miniprogram/` 下校验） |
| 深色背景 | 深色档**页面与卡片容器用灰色系**，不要泛蓝；但**头图 / 详情摘要卡仍是品牌蓝**，且明暗各一组渐变：浅色 `#0052d9 → #366ef4`，深色深藏蓝 `#103d88 → #054bbe`。头图内叠加两片缓慢漂移的柔光与一道斜向流光（`prefers-reduced-motion` 时停用）。主按钮、悬浮圆钮、图标、文字继续使用主题蓝，不把界面做成黑白 |

## 小程序页面约定

小程序与网页端共用同一套语义与文案（`utils/i18n.js` 的 `zh-CN` / `id-ID` 键集合必须一致），
交互控件按移动端实现：列表页统一「搜索 + 筛选面板 + 结果计数 + 状态面板」，登记与详情统一「卡片分组 + 底部主按钮」。

| 项 | 要求 |
| --- | --- |
| 导航栏 | 全站 `app.json` 设 `navigationStyle: custom`，每个页面首行引入共享 `components/app-navbar`（内部用 `t-navbar`）：`title` 取 `i18n` 文案；外观由官方主题自动跟随，不传主题类。标题默认靠左、紧挨返回箭头（`t-navbar` 的 `left` 插槽），只有首页传 `title-align="center"` 用居中标题。列表页不再另写顶部大标题，页面名只出现一次；非首页默认显示返回箭头，无历史可返回时回首页 |
| 列表页骨架 | 根节点 `class="page-shell"`；页面首行 `app-navbar`，内容自上而下依次为 `<filter-panel>`（搜索 + 筛选）、结果计数、列表卡片、状态面板 |
| 导入时间 | 二级库 Lite、华星总库存、物料编码库在列表顶部显示「导入时间：YYYY/MM/DD HH:mm（相对时间）」；数据取各页 `last-import` 接口，相对时间统一用 `utils/time.js` 的 `importTimeLabel`（超过 1 天保留小时，如「2天3时前」），非导入型页面不显示 |
| 列表卡片 | 统一 `24rpx` 内边距、`24rpx` 圆角、`2rpx` 边框、`0 10rpx 30rpx var(--app-shadow-color)` 阴影；卡片间距 `16rpx`。状态 tag 统一 `variant="light" size="small"`；非状态元信息（申购人、台账标签等）用 `theme="default"`，不抢状态色 |
| 头图 | 首页品牌头图、绑定页品牌面板、个人信息身份卡、各详情页摘要卡、出库结果与物资摘要卡统一用 `app.wxss` 的 `.detail-hero`：明暗各一组品牌蓝渐变（浅色 `#0052d9 → #366ef4`、深色 `#103d88 → #054bbe`）+ 左上柔光 + `28rpx` 圆角 + `30rpx` 留白 + 统一阴影；结构为「顶栏（日期 / 单号 + 状态标签）→ 标题 → 型号 / 说明 → 分割线 → 数据区」。头图内有**缓慢漂移的柔光 + 斜向流光**（`.detail-hero::before` / `::after`，只动 `transform` / `opacity`，`prefers-reduced-motion` 时停用）；首页只在这层底座上叠加轨道装饰与品牌文案。**头图内不做点击复制、不带虚线下划线**；虚线下划线只用于下方分组卡片里需要复制的标识类字段值（编码 / 单号 / 子项号 / 位号 / 合同号 / 船号 / 追溯号 / 电话 / 型号规格），其余字段用普通文本（保留 `user-select` 长按选中），占位符（单一 `-` / `\` 等）不渲染也不复制 |
| 详情页 | 列表卡片点击后 `navigateTo` 对应详情页（按 `id` 请求详情接口），**不再用详情弹窗**；详情页统一 `app-navbar` + 头图（`.detail-hero` 摘要卡）+ 分组卡片，页面内不重复页面标题；**头图内不放点击复制字段**；**字段为空时留空**，不写「未填写 / 暂无备注」之类占位；单一 `-`、`\`、`/`、`—` 等占位符也按空值清洗（图片、标签这类区块的空态提示不受此限） |
| 搜索 | `t-search`（`shape="round"`、`confirm-type="search"`），只做「综合搜索」（跨字段 OR）；收起态**不放字段选择器**，组合搜索统一在面板里做，避免两个入口语义重叠 |
| 搜索加载态 | 搜索 / 筛选 / 刷新触发重查时页面进入 `searching` 状态：结果计数与「已经到底了」暂时隐藏，列表顶部显示 `t-loading`（文案 `i18n.searching`），旧列表整体加 `.list-loading`（压暗 + `pointer-events: none`），避免用户把还没刷新的旧结果当成新的搜索结果；请求结束（含失败）后恢复。 |
| 关键词高亮 | 列表卡片的所有文本字段统一用内置 `rich-text` 渲染（`utils/richText.js` 生成 `nodes` HTML）：每个字段包一层带样式继承的 `<div style="...">`，命中的搜索词包一层红色 `<span>`（取 `--app-status-danger`，回落 `#c62828`）。关键词口径与后端一致：综合搜索词与分字段值都参与高亮、单个值按 `\|` / `｜` 拆分、不区分大小写；文本先转义 `< > & " '` 再拼 HTML。 |
| 分字段搜索 | 指**多个字段组合搜索**（AND）：面板顶部「分字段搜索」区把该页每个字段都列成一个输入框，填哪几个就同时满足哪几个，留空的字段不参与过滤，与网页端「每字段一个输入框」完全一致。**每个字段都显式可见**，不允许做成「先选一个字段、再添加条件」的形式（那一次只能一个字段，不是组合搜索）。字段之间是 AND，字段内部沿用后端的包含匹配；面板内不放辅助说明小字（tips） |
| 筛选面板 | 统一用共享组件 `components/filter-panel`：收起态**只有一行**「搜索 + 筛选按钮」，点开是底部弹层，维度再多也不占首屏。分区由页面按 `{ key, title, kind, options }` 组装，`kind` 取 `single`（单选胶囊）/ `multi`（多选下拉：触发框内文字回显已选值，展开为带勾选的选项列表，**不用 tag / 胶囊代替选中**）/ `range`（数值上下限）/ `dateRange`（日期区间）；**选项类分区首项固定为「全部」（`value: ''`）**，多选点「全部」清空已选。点选项只改草稿，点「确定」一次性发 `change`；点「重置」**清空全部条件并立即生效**（同时收起面板，角标归零）。**收起态不再回显已选条件**（重复信息）：生效条件个数只体现在筛选按钮的角标上（"有内容"才算，空数组 / 空区间算 0），具体条件在面板里看、在面板里改。操作区与上方输入框 / 选择器留白 ≥60rpx，面板底部留白 `calc(80rpx + env(safe-area-inset-bottom))`，操作区不画分割线 |
| 筛选项来源 | 固定枚举（库存状态、隐患状态 / 等级、仅逾期）在页面内置；自由文本（提报员工、子项号、类别、业务员、申购部门 / 申购人、隐患类型 / 责任单位、台账标签）来自对应 `filter-options` 接口。分享带来的值若已不在候选里必须补进选项，否则面板看不到「筛了什么」（`buildSection` 负责） |
| 选项加载失败 | **不弹打断式 toast**：列表本身是好的，弹「筛选选项加载失败」会让人以为整页坏了，而且弹完没有重试入口。做法是把 `optionsFailed` 传给面板，在弹层顶部显示一行「筛选项没加载出来 · 重新加载」（点整行触发 `retryoptions`，页面只重拉选项、不重新登录也不重查列表）。固定枚举分区不依赖接口，失败时照常可用 |
| 多选与区间 | 多选分区在请求里用 `\|` 连接（后端按「任一」匹配）；区间在请求里拆成 `from` / `to` 两个参数，空的那一端不发。日期区间用 `t-date-time-picker`（`mode="date"`、`auto-close`），不做手输；取消 / 点遮罩 / 确认都必须通过 `close` 事件复位可见状态，避免关闭后无法再次打开 |
| 项目筛选 | 项目只作为申购计划 / 申购记录的普通筛选项：网页端在 `PurchaseMaterialsView` / `PurchaseRequestsView` 筛选区提供 `n-select`（首项「全部项目」，默认全部），小程序在 `filter-panel` 的 `project` 分区提供单选（首项「全部项目」`value: 'all'`（列表请求默认传 `all`））；不提供全局项目切换条或顶部 `project-switcher`。物料编码库 / 价格 / 周期计划模板与仓库 / 隐患 / 台账 / 工作 / 智能体均为全局数据 |
| 主操作 | 列表页的登记/新增入口用 `t-fab` 悬浮圆钮，只在有写权限时渲染（见 `utils/features.js`）；二级库管理这类同时有「新建 + 扫码入库」的页面用顶部操作条，不再并排两个 `t-button` |
| 顶部操作条 | 列表页搜索下方的导航型操作（查看记录 / 新建 / 扫码入库）统一用 `.action-bar` + `.action-chip`（`app.wxss` 公共件）：图标方片 + 标题 + 右侧箭头，底色 / 边框 / 圆角 / 阴影与首页功能卡同一套；一个动作占满一行，两个动作各占一半；只在有对应写权限时渲染 |
| 状态面板 | 加载中用 `t-loading`，无数据用 `t-empty`；「本来为空」与「筛选后为空」用不同文案，避免误导（页面维护 `filtered` 标志） |
| 反馈 | 轻提示用 `Toast({ context: this, selector: '#页面-toast' })`，需要提示的页面在 WXML 里放一个对应 id 的 `t-toast`（纯静态提示页如「停用」「注册已关闭」除外） |
| 只读档位 | `query_only` / `disabled` 档位下不渲染写入口（FAB、上传、提交按钮），页面仍能完整展示数据 |

### 小程序首页

| 项 | 要求 |
| --- | --- |
| 入口顺序 | 页面首行 `app-navbar`（标题「首页」，不显示返回箭头）；内容自上而下：品牌头图（品牌名、车间说明、用户徽章）、`功能入口` 标签、功能卡片网格（首项是整行扫一扫，其后两列：华星总库存 → 二级库 Pro → 二级库 Lite → 二级库管理 → 申购计划 → 申购记录 → 物料编码库 → 台账查看 → 隐患管理 → 水印相机；水印相机是现场工具，固定在末尾） |
| 水印相机 | 首页功能列表**末尾**的功能卡，**不按权限隐藏**（所有已登录用户都能用）。页面顶部一行是「先拍后写 / 先写后拍」模式切换 + 右侧「水印设置」入口；取景框 4:3、内嵌变焦档位与实时水印叠加，取景下方是手电筒 / 快门 / 翻转。水印固定四行：时间 → 日期 星期 → 地点 → 文案，某行关闭或为空时整行不占位；Canvas 成品与实时叠加层共用同一份文本，字号行距以照片宽度的 1% 为单位。设置页（`pages/watermark-setting`）维护**置顶常用词**（图钉置顶、置顶排在拍摄页最前）与**启用的水印项目**（时间 / 日期 / 星期 / 地点 / 文案，至少保留一项），设置只存本机 storage；**项目开关只在设置页提供**，拍摄页只写地点与文案（输入卡 26rpx 字号、文案框按内容长高，上限约四行），不再重复一套开关 |
| 品牌头图 | 复用 `app.wxss` 的 `.detail-hero` 品牌蓝底座（与详情页摘要卡、绑定页品牌面板、个人信息身份卡同一套），之上叠加轨道装饰；标题下常驻一行车间说明；用户徽章用玻璃底放在头图右上角，点击打开个人信息页；**头图内不放操作卡，也不放点击复制字段** |
| 扫一扫 | 功能入口网格的**第一项、整行占满**，整块可点（`bind:tap="startScan"`），**不嵌套「开始扫码」按钮**；**配色与功能卡一致**（浅色渐层底 + 品牌软底图标方片 + 标题 / 说明），右侧只留一个**不带圈的箭头**。**所有已登录用户都展示**：扫一扫是物资码与网页登录码的统一入口，不按权限隐藏；说明随权限变化——有出库写权限提示进入出库确认，只有二级库 Pro 读权限提示查看详情，都没有时提示识别物资或网页登录二维码 |
| 功能入口 | 两列等宽紧凑卡：图标与标题同一行（图标落在标题基线上），说明在下方；**所有入口平级**，同一套版式与配色，只按用户读权限位决定显隐；入口按权限位过滤，等登录态返回后一次性渲染（`featureReady`），避免先全显再收起；入口数为奇数时最后一张**靠左排列**，不居中。说明控制在**一行**（约 12 个汉字以内），换行会把同排卡片撑高、破坏两列对齐 |
| 智能体入口 | 固定在**左下角**的圆形按钮（`t-icon name="ai-1"`，`bind:tap="openAgent"`），与列表页「返回顶部」FAB 同一位置与尺寸；点击进入分包智能体独立页；页面底部预留 FAB 高度，避免滚到底时压住最后一行入口。右上角系统菜单分享继续由 `onShareAppMessage` 提供 |



## 页面结构

### 顶部导航条与页级操作行

页面名只由布局顶部一条很矮的导航条展示（桌面 40px、移动端 48px）：**导航条本体就是标签栏**，
当前页名由激活标签呈现，不再单独写一行页面标题，避免同一页面名出现两次。导航条固定在内容区上方
（`AppLayout` 的 `.app-main` 为纵向 flex 列，只有 `.app-content` 内的滚动容器滚动页面内容），
不随页面内容滚走；左侧在移动端额外放抽屉入口（菜单按钮），不放用户信息。桌面端导航条
左右内边距都取 `--page-gap`（`8px`，与内容区四周外边距一致），首个「⋯」入口贴近侧栏、右侧与卡片对齐。
**各视图不再渲染 `.page-title` 大标题**，内容区直接从筛选卡片 / 数据卡片开始。

```html
<!-- AppLayout：所有视口共用 -->
<n-layout-header bordered class="app-topbar" :class="{ 'is-mobile': isMobile }">
  <button v-if="isMobile" class="menu-toggle">菜单</button>
  <!-- 导航条本体就是标签栏（等宽标签，见「顶部标签页」），不再单独写页面名 -->
  <AppTabs />
</n-layout-header>

<!-- 视图：仅当页面还有页级操作或统计标签时保留一条紧凑行 -->
<div class="page-header">
  <div class="page-actions">
    <n-space>页面操作</n-space>
  </div>
</div>
```

| 场景 | 要求 |
| --- | --- |
| 列表页 | 不使用 `page-subtitle`；页级操作（导入 / 新建 / 批量）收进筛选卡片的 `.filter-actions`，导出由表格工具栏承载，不再占首页一行 |
| 顶部导航条 | **桌面端**固定在内容区上方，不随页面内容滚动；只有 `.app-content` 内部滚动容器滚动页面内容，导航条在滚动容器之外渲染。**手机端（≤768px）不做固定顶部**：关闭内容区内部滚动，`.app-main` 高度随内容增长，由外层 `.app-shell > .n-layout-scroll-container` 自然滚动，导航条与筛选卡片一起滚走 |
| 回到顶部 | 页面滚动容器或固定表格区内的表体 / 卡片列表向下滚动超过 `360px` 后出现圆形悬浮按钮（`BackToTopButton`，桌面 `42px` / 移动端 `40px`，`position: fixed`、`aria-label="回到顶部"`，磨砂玻璃圆钮）：**未选中行时单独居中悬浮在底部；选中行后并入批量操作悬浮条左侧**，圆钮与批量条都取 `--floating-dock-height` 高度，横向排成感叹号形状（独立圆钮由 `body:has(.data-table-bulk) .back-to-top { display: none }` 隐藏）。点击把当前滚动容器（桌面内容区 / 手机外层滚动 / 表体）平滑滚回顶部，`prefers-reduced-motion: reduce` 时即时滚动；平板宽度（769–1023px）存在悬浮分页器时整体抬高到分页条上方避让，手机端分页器已在文档流内无需抬高 |
| 详情弹窗 | 标题下可显示一行关键元数据（编号、状态、时间、型号），最多一行 |
| 标题右侧时间 | 详情弹窗的「最后更新时间」放 `#header-extra` 槽（标题右侧、关闭按钮左侧），用 `.card-header-time`（12px，比正文小一档、比标题 16px 明显轻），**只显示时间、不带「最后更新：」前缀**；不占页脚空间、不与页脚操作按钮抢位。到关闭按钮之间要留出间距：组件库只给关闭按钮 8px 左外边距，12px 的时间会贴上去，`.card-header-time` 再补 `margin-right: 8px`（合计 16px）。窄屏放不下时标题换行即可，不要 `nowrap`（会把标题挤出可视区） |
| 业务规则 | 放进对应卡片、表单提示或 `n-alert`，不写在页头 |
| 操作区容器 | 页级控件统一放进 `.page-actions`（不直接裸放），便于窄屏统一压缩；隐藏的 `file input` 直接放在 `.page` 根下即可（`display:none` 不占行） |
| 无内容的页头 | 没有 `.page-actions` / `.title-row` 的 `.page-header` 由全局样式隐藏，不占纵向间距；新页面优先不再写页头 |
| 移动端操作区 | 页级多个按钮必须排在同一行：`styles.css` 里统一把 `.page-actions` 内按钮字号压到 13px、内边距收窄，按钮组按内容宽度不压缩，超出时由操作区**横向滑动**承接，不换行、不把页面撑宽。滑动要能真正滑到每个按钮，靠两条互相配合的声明：`.page-actions` 的 `justify-content` 必须是 `flex-start`（写成 `flex-end` 会把溢出堆在左端，而横向滚动只能滚到右端，左端按钮永久不可达 —— 实测 320~480px 下「导出」「批量修改」被切在屏幕外），行内 `.n-space` 需 `width: max-content` 撑出可滚动区间（只设 `flex: none` 时会被压到容器宽度、`scrollWidth === clientWidth` 而滑不动）。由 `web/src/views/buttonRowScroll.spec.ts` 守住 |

### 页面标题与浏览器标题

| 项 | 要求 |
| --- | --- |
| 页面标题 | 由布局顶部导航条的**激活标签**呈现（取路由 `meta.title`）；不再单独写一行标题，视图内也不写 `.page-title`，避免同一页面名重复或缺失 |
| 浏览器标题 | 由路由 `meta.title` + `meta.parent` 拼成「上级 / 当前 - 电气无忧」；顶级条目（工作台、备忘录、二级库、华星总库存）不设 `meta.parent`，只展示当前页名，不挂「备件管理」这类根名称 |
| 上级取值 | 二级条目用所属菜单分组名（二级库 / 申购管理 / 隐患管理 / 台账管理 / 工作管理 / 管理控制台），操作页用所属列表页标题或所属入口标题；详情已改为列表页弹窗，因此不再为详情单独设 `meta.parent` |
| 详情弹窗 | 弹窗标题用短名（如「申购计划详情」），避免与列表页标题完全重复 |

### 侧栏导航

| 项 | 要求 |
| --- | --- |
| 宽度 | 展开 `180px`、折叠 `64px`（`AppLayout.vue` 的 `n-layout-sider`）；移动端用抽屉，宽 `250px` |
| 菜单字号 | `13px`（`theme.ts` 的 `Menu.fontSize` 覆盖，明暗同值），比正文小 1px；展开态图标由菜单 `iconSize`（20px）决定，不随字号变化 |
| 品牌行 | 侧栏顶部品牌行：字号 `15px`、Logo `30px`、左右内边距 `13px`，`180px` 下「电气无忧」仍完整显示并留有余量。**品牌名完整显示是侧栏宽度下限的判据**——再窄要么继续收品牌行，要么只能省略号兜底 |
| 一级项可见性 | 一级项（主 tab）按用户权限位过滤：有 `warehouse:read` 才显示二级库、`huaxing:read` 显示华星总库存、`purchase:read` 显示申购管理等；清单与顺序取 `utils/navigation.ts` 的 `NAV_FEATURES`，由 `layouts/mainMenu.ts` 拼装；无读权限的项**整个分组不渲染**，工作台 / 备忘录不设门禁；系统管理页面收口在 `/admin` 管理端（与业务端共用同一外壳，只换菜单），业务侧栏不再出现「系统管理」分组，`system:admin` 用户在用户菜单里看到「管理控制台」入口；进入管理端后同一位置显示「返回业务系统」，管理端侧栏不再重复放返回项。管理端与小程序端共用同一套权限，没有「功能显示 / 隐藏」配置；收起一个 tab 不等于放弃它的内部层级，分组内部子项不单独配置 |
| 折叠分组 | 左侧菜单的折叠分组是**手风琴**：同一时刻只展开一个分组，点开另一个时前一个自动收起；进入某个页面时自动展开它所在的分组。桌面侧栏与移动抽屉共用同一份展开状态，逻辑在 `layouts/menuAccordion.ts`（有单测） |
| 用户菜单位置 | 固定在侧栏**左下角**（`layouts/UserMenu.vue`）：品牌行与菜单不动，菜单区独占剩余高度并自行滚动，用户菜单不随菜单滚走；移动端抽屉底部同样固定该菜单 |
| 移动端入口 | 移动端没有侧栏，布局顶部导航条左侧固定一个抽屉入口（菜单按钮），其余宽度留给标签栏；桌面端不渲染该按钮 |

### 卡片与筛选区

| 项 | 要求 |
| --- | --- |
| 卡片 | 页面内容统一 `n-card`；数据表卡片加 `data-card`，不在单页重设圆角/阴影/边框。**筛选区使用紧凑 `filter-card`**：卡片内只有 `.filter-panel`（字段 + 底部操作行），不再有「筛选条件」标题；卡片内容内边距 `--list-filter-card-padding`（12px 16px 14px） |
| 筛选区固定 | **桌面端**含表格的列表页本身不滚动（见「数据表格 · 固定高度与内滚动」），`.filter-card` 始终位于内容区顶部、搜索框与查询 / 重置 / 批量 / 新建始终可用；同时保留 `position: sticky; top: 0; z-index: 20` 作为筛选区过高、外层滚动兜底时的吸附。**手机端（≤768px）改为 `position: static`**，筛选卡片随页面自然滚动，不占固定首屏 |
| 简单筛选 | `filter-bar`，控件间距 `--list-filter-bar-gap`（10px） |
| 多条件筛选 | 用栅格形式（`filter-grid`，列最小宽度由 `--list-filter-col-min-width` 统一控制，190px），**不显示「筛选条件」标题** |
| 筛选操作行 | 卡片底部只保留**一行** `.filter-actions`：左侧计数 / 折叠 / 列选择，右侧把页级操作（导出、导入、新建、批量）与重置 / 查询统一放进 `.filter-action-buttons`；页面名在顶部导航条，页头不再单独占一行。间距走 `--list-filter-actions-*`，按钮最小宽度 `--list-action-button-min-width`（88px） |
| 筛选计数 | 「已启用 N 项」放在 `.filter-actions` 左侧；用 `.filter-count`（12px / 18px 行高、`--list-filter-count-*`）而非 `n-tag`，与业务操作 / 重置 / 查询同一行，出现或消失都不改变行高 |
| 筛选控件 | 筛选格里的输入 / 下拉 / 日期 / 数字输入统一 `width: var(--control-width)`（栅格内 100%）、`--n-height: var(--control-height)`（34px）、`--n-font-size: var(--control-font-size)`（13px）；字段标签使用浮动标签（见「浮动标签」），不再占用独立标签行。标签字号 `--list-filter-label-size`（13px） |
| 筛选区说明 | **不放小字描述**：筛选口径、选项含义、数据条数都不在筛选区解释（重复说明只会挤占首屏）；需要提示“未选择”的含义时写进控件 `placeholder`，口径本身写进文档 |
| 筛选折叠 | **只在筛选项放不下一排（会换行）时才折叠**：折叠态保留第一排能放下的筛选项（手机端 ≤768px 至少保留 2 个常用条件），其余由 `.filter-actions` 左侧的 `FilterExpandButton`（文案“更多筛选 / 收起筛选”）展开；放得下一排时不隐藏任何筛选项、也不显示按钮。可见数量由 `FilterExpandButton` 按网格实际列数测量（`utils/filterCollapse.ts`，监听容器尺寸与子项变化），页面只给 `.filter-grid` 绑 `is-collapsed`（即 `!filterExpanded`）——页面不写折叠逻辑、不加断点规则。**约束**：`.filter-grid` 的直接子元素只能是筛选项（`label.filter-field`）；日期区间等宽控件用 `filter-field-wide`（跨两列） |
| 文本搜索 | 多关键词用半角 `|` 表示“或”（兼容全角 `｜`）；同一输入框内按 OR，不同控件之间按 AND；不在占位文字里重复该规则 |
| 下拉筛选 | 只列具体的筛选项，**不放“全部”选项**——清空选择即代表不限；控件加 `clearable` 并写 `placeholder` 说明该条件，让“未选择”可读、可撤销 |
| 按钮 | 主按钮为“查询”，重置为次按钮并与查询相邻；查询/重置不受筛选折叠影响，始终可见 |
| 高级设置 | 页面放开关（`n-switch`：小程序新用户绑定）与「默认用户权限」勾选矩阵（与用户编辑弹窗共用 `components/PermissionMatrix.vue`：按模块分卡、权限胶囊「查看 / 读写 / 导入 / 可管理」，支持模块级与全局全选）；Webhook 走服务端环境变量，图片加速已移除，**不在页面出现输入框或下拉框**。开关旁用一行文字说明当前状态，保存后整页刷新让权限目录立即生效 |
| 卡片高度 | 高级设置这类栅格页里，卡片高度随内容走：**不要用 `grid-row: span` 把卡片拉高去凑另一列**（卡片内会留一大片空白）；单张独占一行的卡片整行铺开，内容宽度受限，不要拉成超宽行 |

### 数据表格

| 项 | 要求 |
| --- | --- |
| 统一组件 | 管理列表优先使用 `web/src/components/data/DataTable.vue`：在 `PersistentDataTable` 之上统一多选、分页、表格内导出、工具栏 / 筛选 / 批量操作 / 空态插槽；`PersistentDataTable` 退为低层实现（列宽持久化与移动端卡片），页面不再直接手写分页、导出按钮与批量条 |
| 固定高度与内滚动 | **桌面端**含 `DataTable` 的列表页**占满内容区可用高度**（`.app-content .n-scrollbar-content` 与 `.page` 高度 `100%`，由滚动视口高度决定，不写死 `calc` 像素）：`filter-card` / `page-header` / 统计区保持自然高度，表格卡片 `flex: 1 1 0` 吃掉剩余高度并贯穿到 `.n-data-table`；DataTable 固定传 `flex-height`，**表头固定在顶部、表体在卡片内部纵向滚动**，页面本身不再随表格滚动。**分页器改为悬浮固定**（不占卡片高度），表格卡片也不为悬浮控件永久缩小——悬浮控件覆盖在表格上方，内容从浮层下方正常经过；底部留白加在**表体滚动内容**里（`--floating-scroll-clearance`：默认 `80px`，769–1023px 有分页器时 `128px`），滚到最底部时最后一行能完整露在悬浮控件上方。筛选区展开 / 收起、窗口缩放时表格高度自动重算；表格区保留最小高度 `180px`，筛选区过高超出视口时由外层滚动兜底。**手机端（≤768px）按设备特点取消固定高度与固定顶部**：`.page` 高度改回 `auto`、筛选卡片 `position: static`，由外层滚动容器自然滚动整页；`PersistentDataTable` 渲染的 `.mobile-table-cards` 不再内部滚动（`flex: none; overflow: visible`），在列表卡片底部保留 80px 页面留白，悬浮圆钮 / 批量条出现时最后内容仍可完整滚出 |
| 多选 | 管理列表默认显示首列融合的方形勾选框：序号按当前页连续编号（`pagination` 自动计算偏移，页面自绘分页时传 `row-number-offset="(page - 1) * pageSize"`），**小号序号（10px）直接嵌在方形勾选框内部**（24×24、4px 圆角；勾选态蓝底白字，悬停 / 聚焦高亮边框），不再把勾选框与序号并排成两列；表头是同一尺寸的方形全选勾选框（部分选中显示 indeterminate 横线），**整格可点**（不再只能点很小的方框），无写权限 / 不可选行只留序号。**按住 Shift 点击首尾两行**（从最近一次普通点击的行起算）会一次选中中间所有可勾选行，跳过不可选行；再次 Shift 点击已选尾行取消该区间。`v-model:selected-keys` 与 `#bulk-actions` 组合；勾选列与行点击详情共存（`createTableRowClickGuard` 已忽略 `data-row-click-ignore`）。公共分享、导出预览等只读表用 `selectable=false`（只显示行号）。选中后的「已选 N 项 / 取消选择」以底部居中**磨砂玻璃悬浮操作条**显示（固定定位、不占文档流），取消选择后直接消失，表格与分页不因勾选而移动 |
| 表格模式入口 | 左下角用户菜单「表格」二级菜单统一切换：**表格模式**（Excel 网格）、**紧凑列表**、**舒适列表**；全局偏好写入 `localStorage` 的 `table.mode.v1`，所有列表立即生效，不再按页面分别保存密度 / 视图 |
| 紧凑 / 舒适列表 | 紧凑列表使用 `--table-compact-*` 令牌（4px / 8px 内边距、12px 字号、30px 行高）；舒适列表使用默认间距。移动端卡片同步使用对应密度 |
| 表格模式 | 密集网格线、表头固定、`--table-grid-*` 令牌与表体滚动，牺牲装饰换显示效率；移动端仍保持卡片模式 |
| 导出位置 | 导出按钮由 `DataTable` 渲染在表格工具栏右侧（`ExportButton`），页面只提供 `exportOptions` 与 `@export`；有选中行时导出选中，否则导出当前筛选结果；表格工具栏统一承担导出 loading |
| 表头 | 浅灰蓝背景 + 中等字重；上下内边距 `--list-table-header-padding-y`（10px），比内容行 `--list-table-cell-padding-y`（8px）略高 |
| 表格尺寸 | 表头 / 内容行的字号、行高、内边距、字重全部走 `--list-table-*` 令牌（表头字号 `--list-table-header-font-size`、行高 `--list-table-header-line-height`，内容行 `--list-table-font-size` / `--list-table-line-height`）；`n-data-table` 与 `n-table` 同一套，页面不再单独写 `:deep(.n-data-table-th/td)` |
| 行悬停 | 淡蓝背景，不改文字颜色 |
| 分页 | 列表页分页器 `.page:has(.data-table) .pagination-bar` **桌面端悬浮固定在视口底部右侧**：**克制圆角的圆角矩形**（`border-radius: var(--radius-floating)` = `8px`，不用胶囊大圆角）、磨砂玻璃材质（`--color-glass-surface` / `--color-glass-border` + `backdrop-filter: blur(var(--blur-floating)) saturate(140%)` + `box-shadow: var(--shadow-floating)`）、高度与回顶圆钮 / 批量条统一取 `--floating-dock-height`（桌面 `42px`）；**四周内边距统一 `6px`**，内部页码按钮与每页条数选择器统一缩至 `28px`（28 + 6×2 + 边框 2 = 42px）；`bottom: var(--floating-dock-bottom)`、`z-index: 95`，不占表格卡片高度。平板（769–1023px）有分页器的页面把回顶圆钮 / 批量悬浮条抬高 `58px` 避让。**手机端（≤768px）分页器回到列表卡片底部文档流**（`position: static`、高度 `auto`、透明底且无模糊，顶部细分隔线），由 `ResponsivePagination` 渲染紧凑触屏分页条：`上一页` / `第 x / y 页 · 共 N 条` / `下一页`，隐藏密集页码与每页条数下拉，按钮高度取 `--floating-dock-height`（`40px`）；翻页后列表自动滚回数据卡片顶部。弹窗内分页在手机端同样使用该紧凑分页条，桌面端走原文档流 `.pagination-bar` |
| 移动端形态 | ≤768px 时 `PersistentDataTable` 不再渲染宽表，改用 `components/MobileTableCards.vue`：一条记录一张卡，第一列做标题、其余列「标签 + 值」、操作列放卡片底部；与桌面表格共用同一份 `columns` / `data` / `row-key` / `row-props`，页面零改动，桌面端列宽拖动与横向滚动不变（折叠规则见 `utils/mobileCards.ts`）。列头是渲染函数时，列定义须补 `mobileLabel` 纯文本标签，避免移动端把函数源码当字段名。**只留记录卡片一层**：手机端（`@media (max-width: 768px)` 下 `.data-card:has(.mobile-table-cards)`）外层 `data-card` 不再作为卡片存在——边框、阴影、圆角、底色全部去掉（透明）、内容区内边距归零，卡片留白交给 `.mobile-table-cards`（横向内边距为 0，卡片与筛选卡片等其它元素左右对齐）；每张记录卡片保留白底与 1px 边框 |
| 操作列 | 行点击进详情时，仍保留明确文字操作或可感知的鼠标状态 |
| 列宽 | 统一引用 `web/src/constants/table.ts`，见下表 |
| 字段选择 | 列多且用户只关心其中几列时，筛选操作行**左侧**放 `ColumnVisibilityPicker`（文案“已显示 N 个字段”；不要放进右侧 `.filter-action-buttons`，没有筛选卡片的页面放页头左侧 `.page-actions-start`，业务操作仍靠右）：列定义抽成 `availableColumns`（`key` + `label` + `column`），可见列用 `ref` 驱动 `computed` 过滤，`scroll-x` 用过滤后的列重算；默认全选、至少保留 1 列，勾选结果按 `storage-key="<模块>.<页面>.visible-columns.v<N>"` 存 localStorage，字段变动时递增 `v` 版本 |
| 压缩控制 | 每列同时设 `width` 与相同 `minWidth`；`scroll-x` 按实际列宽计算，超宽时横向滚动，不靠等比压缩牺牲名称/型号列 |
| 列宽调整 | 列表页统一用 `components/data/DataTable.vue`（内部调用 `PersistentDataTable`，`storage-key` 取 `模块/页面`）：有宽度的列自动可拖动，拖动结果按页面写入 localStorage，刷新 / 再次进入仍生效；页面不再手写 resize 逻辑 |
| 表格贴边 | **所有视口**下，含表格的数据卡片内容区 `padding: 0`，表格四边直接贴着卡片；屏幕留白（`.app-content` 左右 14px）保持不变。选择器必须带 `:has(.n-data-table)` 限定——`.data-card` 也被「关于」页、台账标签 / 隐患类型（树）复用，写宽了会误伤；分页条单独补回左右 / 下内边距（`--list-pagination-padding-*`）。内容区类名是 naive-ui 实际产出的 `.n-card-content`（单短横线），写成 BEM 的 `.n-card__content` 是空选择器。**`padding: 0` 必须配套 `overflow: hidden`**：归零后表头（灰底）与行背景直接顶到卡片四角，卡片默认 `overflow: visible` 不裁剪子元素，圆角会被方形背景「盖」成直角；不要写成 `overflow: auto`/`scroll`，那会给卡片再套一层滚动条（表格自己已有横向滚动）。由 `web/src/views/mobileTableCard.spec.ts` 守住 |
| 表格密度 | 单元格内边距 `--list-table-cell-padding-y/x`（8px / 12px）、字号 `--list-table-font-size`（13px）、行高 `--list-table-line-height`（1.5）、表头字重 `--list-table-header-weight`；页面不再单独写 `:deep(.n-data-table-th/td)` |
| 单元格双行 | 物资名 / 型号等双行内容用 `--list-cell-title-line-height`（1.4）、`--list-cell-gap`（2px）；副行用 `--list-caption-size`（12px），不要页面各写 11px / 1.25 |
| 普通表格 | `n-table` 必须放进 `table-scroll` 容器，并设符合字段数量的最小宽度 |

| 内容类型 | 列宽 |
| --- | --- |
| 单位、状态、数量等短字段 | `80–110px` |
| 日期、人员、编码等中等字段 | `112–176px` |
| 名称 | `220px` |
| 型号规格 | `240px` |
| 物资摘要（名称 + 型号） | `280px` |
| 用途、原因等长文本 | ≥ `200px`，并提供省略提示 |

### 横向树（`vue3-tree-org`，至多三级）

有父子层级、且层级要在页面上看得见的数据用该组件呈现为横向树：**父节点在左、子节点在同一水平带上向右展开**，父子连线由组件自带的 CSS 伪元素绘制，页面**不自绘 SVG 或边框**。目前两处使用：隐患类型（一行一个「大类 + 小类」组合）与台账标签（真父子层级，至多 3 层）。

| 项 | 要求 |
| --- | --- |
| 触发条件 | 数据确实是父子结构（两级起、至多三级）且层级要在页面上可见时使用；纵向缩进场景用 `n-tree`，不要用它 |
| 数据 | 传**新建对象**（如 `buildHazardTypeTree()` / `buildLedgerTagTree()` 的产物），不要把接口列表直接传入——组件会往节点写 `$` 前缀字段 |
| 共享类名 | 容器统一挂 `.org-tree-horizontal`（`web/src/styles.css` 的「横向树（vue3-tree-org）」段）：隐患类型页与台账标签页共用同一段样式，页面只再挂自己的层级 class（如 `.hazard-type-tree`、`.ledger-tag-tree`），不另写一套 |
| 必需属性 | `horizontal`、`collapsable`；同时关闭 `draggable` / `scalable` / `node-draggable` / `tool-bar`，并传 `:define-menus="[]"` 关掉右键菜单，避免出现「新增/删除节点」等与业务无关的入口 |
| 根节点 | 组件要求单个根对象。多个顶层分组时用一层无标签虚拟根承载，并在样式里隐藏该根（空标签节点带 `is-empty`） |
| 操作范围 | 看数据模型：隐患类型只有**叶子**是业务实体行，分组不提供整组改名/删除；台账标签每个节点都是实体（都可改名称 / 备注 / 上级标签），删除受「有子标签或被台账记录引用」保护 |
| 节点悬停浮层 | 节点上还有备注、图片这类一屏放不下的信息时，用 `n-popover`（`trigger="hover"`）承载：浮层只读，展示备注与图片缩略图；两者都没有的节点不弹浮层 |
| 层级上限 | 层级有上限时（台账标签至多 3 层），到第 3 层的节点不再提供「新增子标签」入口；前端隐藏只是体验，上限由服务端一并校验 |
| 层级不分主次 | 同一棵树里的节点样式一致（同字号、同字重、同内边距）：层级由连线与缩进表达，**不用字号 / 字重 / 卡片大小区分层级**；要补充的信息用数字计数（如台账标签的「3」表示 3 条台账使用该标签，含义放 tooltip）或中性小字，不用彩色标签堆在节点里 |
| 节点操作入口 | 节点上的操作（如台账标签的「新增子标签」）用图标按钮 + tooltip 说明，不用整词按钮；入口只在未达上限且有写权限时渲染，默认透明、悬停节点才显现，因此点击处理要忽略落在该按钮上的点击（`closest('.ledger-tag-node__add')`），否则点按钮会连带触发节点自身的编辑 |
| 样式 | 组件自带布局面向「可拖拽组织图」（外框白底、内容层绝对定位、内层 `height:100%`），放进卡片会高度塌陷且深色档露白底。`web/src/styles.css` 的「横向树（vue3-tree-org）」段已统一还原为文档流并映射 `--color-*` 令牌；新页面复用同一段（挂 `.org-tree-horizontal`），不要另写一套 |
| 溢出 | 容器设 `overflow: auto`；树比卡片宽时容器内横向滚动，页面整体不出现横向滚动条 |

| 空态 | 无数据用 `n-empty`；加载中用 `LoadingMask`（宿主 `position: relative`） |

### 工作台（`DashboardView.vue`）

工作台是「今天要处理什么」的入口，不是报表：每个数字都能点进对应列表，且列表已带好筛选条件。

| 项 | 要求 |
| --- | --- |
| 指标分组 | 按业务模块分卡片（二级库 / 申购 / 隐患 / 台账），每卡 2×2 指标格，右上角「进入」跳模块首页；分组与指标跟随模块读权限位：二级库 Pro 与二级库 Lite 是两个独立分组，按各自 `:read` 权限位显隐 |
| 指标直达 | 指标格整块是链接，带筛选直达列表页：低库存 → `/warehouse/stock?low_stock=true`；今日入库 / 出库 → `/warehouse/operations?operation_type=…`；逾期未整改 → `/hazards?overdue=true`；隐患三状态 → `/hazards?status=…`；台账总数 / 父台账 / 叶子台账 → `/ledger/table?node_scope=all|parent|leaf` 与标签数 → `/ledger/tags`。keepAlive 列表页已打开过时，URL 上的新筛选会被采纳并重新查询（见 `usePagedTable` 的 keepAlive 重新激活规则），不会被旧状态覆盖 |
| 颜色 | 数值为 0 时一律退回中性色，不用红 / 橙制造「有事」的错觉；有值时低库存、逾期、整改受阻用危险色，待整改、未编码用警告色，已整改用成功色，其余用主色 |
| 快捷操作 | 导航条下的一排主色浅底胶囊：办理入库 / 出库、新建申购计划、登记隐患。只对持有对应写权限位且模块可见的用户出现；新建类入口用 `?create=1` 打开目标页的新建弹窗，目标页消费后立即把该参数从 URL 去掉 |
| 失败与刷新 | 各块（概览、隐患统计、低库存、最近出入库）独立请求、独立失败：失败的块显示「—」并在顶部提示「重试」，不拖垮整页；工作台页级操作行显示「更新于 HH:mm」；页面重新可见且数据超过 2 分钟时静默刷新一次（不遮罩） |
| 加载态 | 指标用骨架屏占位，不用整页遮罩 |

### 列表页统一排版

所有列表页（筛选 + `data-card` 表格）共用一套设计令牌，数值只定义在 `styles.css` 的
`:root` 里（`--page-*` / `--list-*` / `--control-*`），页面与组件只引用变量，
**不写死字号 / 行高 / 间距 / 控件宽高**。

| 项 | 要求 |
| --- | --- |
| 页面骨架 | 页面纵向间距 `--page-gap`（8px，与 `.app-content` 四周外边距一致）；页面名由布局顶部 `.app-topbar` 展示（桌面 40px、移动端 48px；**桌面端**导航条固定在内容区上方、只有 `.app-content` 内部滚动，**手机端**整页交给外层滚动容器自然滚动、导航条与筛选一起滚走），视图不再写大标题；仍有页级操作 / 统计标签的页面用一条紧凑 `.page-header`（间距 `--page-header-gap`、内边距 `--page-header-padding`），空页头自动隐藏。桌面端含 `DataTable` 的列表页固定占满内容区可用高度（`height: 100%`），只有表格卡片内部滚动；手机端列表页高度 `auto` 随卡片自然增长，底部保留 80px 留白 |
| 卡片 | 卡片标题 `--list-card-title-size`（16px）与 `--list-card-title-line-height`（1.4）；说明类卡片内容内边距 `--list-card-content-padding`（`14px 18px 18px`）；含表格的 `data-card` 内容区 `padding: 0`，表格与分页条直接贴边。筛选区用紧凑 `filter-card`（卡片内容内边距 `--list-filter-card-padding` 12px 16px 14px），桌面端固定在内容区顶部，手机端随页面滚动 |
| 字号层级 | 列表正文 `--list-body-size`（13px）/ `--list-body-line-height`（1.5）；辅助说明 `--list-caption-size`（12px）/ `--list-caption-line-height`（1.5）；树节点 / 双行单元格强调文字 `--list-emphasis-size`（14px）；双行单元格标题行高 `--list-cell-title-line-height`（1.4）、行间距 `--list-cell-gap`（2px） |
| 筛选区 | 紧凑 `filter-card` + `.filter-panel` + 底部单行 `.filter-actions` / `.filter-action-buttons`；不再有「筛选条件」标题行，页面名在顶部导航条；计数、折叠、列选择与页级操作、重置 / 查询都在同一操作行。桌面端筛选卡固定在内容区顶部（sticky 兜底）、表格区占满剩余高度；手机端筛选卡在文档流中随页面滚动；页面不得再定义这些布局样式 |
| 表格 | 表头与内容行分开取令牌：表头 `--list-table-header-padding-y`（10px）/ `--list-table-header-font-size`（13px）/ `--list-table-header-line-height`（1.5），内容行 `--list-table-cell-padding-y/x`（8px / 12px）/ `--list-table-font-size`（13px）/ `--list-table-line-height`（1.5）；表头略高于内容行。`n-data-table` 与 `n-table` 全局统一，页面不再单独写单元格样式 |
| 分页 | 弹窗内分页条走 `--list-pagination-margin-top` / `--list-pagination-padding-top` 文档流样式；桌面端列表页分页器悬浮固定（底部右侧），手机端列表页分页器回到卡片底部文档流并使用 `ResponsivePagination` 紧凑触屏分页条（上一页 / 第 x / y 页 / 共 N 条 / 下一页） |
| 树 / 空态 | 横向树容器 `--list-tree-padding`，节点间距 / 最小宽度 / 内边距走 `--list-tree-node-*`，空态 `--list-empty-padding`；计数徽标 `--list-badge-*` |
| 控件 | 所有输入框 / 下拉 / 日期 / 数字输入统一 `--control-height`（34px）与 `--control-font-size`（13px），弹窗与登录页也不再分档；分页按钮与每页条数选择器小一档（`.n-pagination { --n-item-size: 28px !important; }`、`.n-pagination .n-base-selection { --n-height: 28px !important; }`）。宽度用 `--control-width`（栅格内 100%）、`--control-width-short`（150px）、`--control-width-medium`（220px）、`--control-width-unit`（160px）；筛选操作按钮最小宽度 `--list-action-button-min-width`（88px） |

### 浮动标签

所有输入框 / 下拉 / 多选 / 日期 / 数字输入 / 文本域统一使用浮动标签，**不再只用 placeholder 当标签**：

- 未输入且未聚焦：标签显示在控件框内，充当原位标签；**控件自带占位层始终隐藏（含聚焦态）**，避免标签与占位文字重复。
- 聚焦或有值时：标签缩小并压在控件上边框上，用与容器一致的底色把该处框线断开（标准 outlined 浮动标签）；标签不加粗，有值时用深色 `--floating-label-color`，当前聚焦时用主题色 `--floating-label-focus-color` 强调。标签层级必须高于 Naive 的框线层（`.n-input__state-border` 的 `z-index:1`，标签用 `z-index:3`），否则框线会压在文字上。控件自身的 placeholder 不再显示。
- 值判定：输入 / 日期 / 数字 / 文本域看原生 `input:placeholder-shown` / `textarea:placeholder-shown`；选择器（含多选）看 Naive 的 `.n-base-selection--selected`。多控件表单项（数量 + 单位）任一有值即浮起。
- 表单字段（`n-form-item` 的 top 标签）与筛选字段（`.filter-field`）共用同一套标签定位；所有控件统一按 `--control-height`（34px）计算框内垂直中心，弹窗 / 登录页 / 列表页不再分档。
- 非输入类表单项保持原标签行：开关、纯展示、复选框作为 label 的批量修改字段（`:has(label .n-checkbox)` 排除）。
- **栅格双列里的字段钉在行首**：同一行里第一个字段带 20px 下边距（`.n-card.n-modal .n-form-item`），栅格行高会被撑到「控件 + 下边距」；末列字段（`:last-child` 下边距为 0）若跟着拉伸，内部的 `1fr` 行会吃掉这段差额、把输入框往下推，看起来像标签还在旧版标签行（用户详情「显示名称」比「用户名」低 20px 的实测原因）。浮动字段因此显式 `align-self: start`，字段高度只由自身内容决定。
- 令牌：`--floating-label-size`（浮起字号 11px）、`--floating-label-line-height`（14px）、
  `--floating-label-color`（有值时 `--color-text-strong` 深色）、`--floating-label-focus-color`（聚焦时 `--color-primary` 主题色）、
  `--floating-label-weight`（`400`，不加粗）、`--floating-label-top`（`0`，标签中心压在框线上）、`--floating-label-bg`（断开框线的底色）、
  `--floating-label-padding-x`（浮起时左右留白 4px）、`--floating-label-inset-x`（12px）、
  `--floating-label-inside-size`（13px）、`--floating-label-inside-line-height`（20px）。
- 页面结构：用户详情表单改为 top 标签；附件筛选改为 `filter-grid` + `filter-field`；备忘录标题 / 正文包成
  `filter-field`（`标题` / `正文` 标签），不再只靠 placeholder。由 `web/src/views/floatingLabels.spec.ts` 守住接线。
- **浮起后白底不能压进控件**：标签绝对定位后仍带着 Naive 的 `min-height`（26px），白底会比文字高出十几像素，
  浮到框线上时下沿压进控件内部、盖住输入值的首行（出库页「发生时间」实测压入 13px）。规则里必须显式
  `min-height: 0; height: auto;`，让底色只包住文字本身；`floatingLabels.spec.ts` 有对应守卫。

### 发版后旧代码块 404 的自愈

前端发版后带哈希的代码块会整体换名，停在旧页面的浏览器点菜单会去拉已不存在的 JS，表现为「点了没反应」。
`utils/staleChunk.ts` 接管这类失败：

- 只认代码块类错误（`Failed to fetch dynamically imported module` / `Importing a module script failed` /
  `Unable to preload CSS` 等），普通网络抖动与业务报错不刷新——否则用户会莫名丢掉正在填的内容。
- 命中后记住用户想去的那一页（`sessionStorage`，只接受站内绝对路径，`//host` 协议相对地址一并拒绝），
  整页刷新拿到新 `index.html` 与新哈希，挂载后自动跳到该页（`resumePendingRoute`）。
- 刷新带闸门：同一页面生命周期内只刷新一次，且两次自愈刷新至少间隔 15 秒（`RELOAD_GUARD_MS`）；
  被拦下时广播 `stale-chunk-blocked` 事件，界面提示手动刷新，避免代码块真坏掉时无限刷新。
- 接线在 `main.ts`（`installStaleChunkRecovery` 必须在首次导航前装上），由 `utils/staleChunk.spec.ts` 守住。

### 顶部标签页

顶部导航条本体就是标签栏（`layouts/AppTabs.vue` + `composables/useAppTabs.ts`），
不再有「标题条 + 标签条」两行；标签撑满整条高度（桌面 40px / 移动端 48px），上下不留白：

- **等宽**：每枚标签宽度完全一致，文字区固定 8 个中文字宽（`--app-tab-text-width: 8em`，`1em` 即标签字号 13px，
  合计 104px），再加固定装饰宽度（`--app-tab-decoration-width: 34px`：左内边距 12px + 关闭按钮 18px + 右内边距 4px）。
  标签 `flex: none`，标题过长一律省略号，**不允许内容把标签撑宽或收窄**。字号变了只改 `--app-tab-font-size`。
- **扁平紧凑**：不做胶囊边框，标签撑满导航条高度、纵向不留白（`height: 100%` + `padding: 0 …`）；
  标签之间留 `--app-tab-gap`（4px）横向间距，不连成一片色块。
- **激活态只用颜色区分，且贴着页面**：底色取页面背景 `--color-bg`（与下方内容区同色），文字用主题色
  `--color-primary` + 600 字重；形状是**上方两角圆、底部直角**（`border-radius: 8px 8px 0 0`），
  再用 `box-shadow: 0 1px 0 var(--color-bg)` 盖住导航条的下边框——激活标签与页面背景无缝连成一片，
  **不是四角圆角块、也不画下划线**。未激活标签 hover 给一层中性浅底，激活标签 hover 不变化。
- **一页一标签**：按路由名去重——详情（`?detail=`）、翻页、筛选都只更新当前标签记录的地址，不新增标签；
  上限 8 枚（`MAX_APP_TABS`，与 keep-alive 槽位同一个数），超出按打开顺序淘汰最早的。
- **切标签不重载**：标签页统一走 `<keep-alive :max="MAX_APP_TABS">`，切走只是停用、切回只是激活，
  不重新挂载、不重新请求数据；关闭标签或被淘汰时把该页的实例代号 +1，下次打开是干净的新实例。
  标签列表存 `sessionStorage`，整页刷新（含发版自愈刷新）后仍然保留。
- **哪些页不进标签**：`meta.public`（登录 / 分享 / 404）与 `meta.noTab`（入库 / 出库单据——有离开确认，
  进标签会在切标签时误弹「放弃未提交的单据」）；这类页在导航条末尾显示一枚不可关闭的当前页签，
  保证任何时候都能在导航条上看出自己在哪。退出登录时清空全部标签，避免换账号后还留着上一个账号的页面。
- 交互：点击切换、点「×」关闭（只剩一枚时不可关闭）、鼠标中键关闭；关闭当前标签落到右邻居、其次左邻居。
- **批量关闭**：首个标签前有「⋯」菜单——「关闭其他标签页」只保留当前激活的那一枚（当前页不是标签时关掉全部）；
  「关闭所有标签页」清空后回到落地页（当前页本身是标签页时；单据页上则留在原页），导航条不会空掉。
- 由 `web/src/layouts/appTabs.spec.ts`（样式与接线）与 `web/src/utils/appTabs.spec.ts`（纯逻辑）守住。

### 弹窗统一排版

所有 `preset="card"` 弹窗（表单 / 详情 / 批量 / 设置）共用一套设计令牌，数值只定义在
`styles.css` 的 `:root` 里（`--dialog-*`），组件与页面只引用变量、**不写死字号 / 行高 / 间距**。
表单弹窗与详情弹窗也同口径，不再按 `data-detail-modal` 分叉出两套行距；该标记只用于识别详情弹窗
（关闭接线与清单守卫），不再影响密度。

| 项 | 要求 |
| --- | --- |
| 字号层级 | 弹窗标题 `--dialog-title-size`（16px）；正文、表单标签、描述列表、表格、提示统一 `--dialog-body-size` / `--dialog-label-size`（13px）；辅助说明、更新时间、上传状态统一 `--dialog-caption-size`（12px）。不要再出现 11px / 14px / 15px 等弹窗内字号 |
| 行高 | 标题 `--dialog-title-line-height`（1.4）；正文 `--dialog-body-line-height`（1.6）；标签 `--dialog-label-line-height`（20px）；辅助说明 `--dialog-caption-line-height`（1.5）；展示型大数字用 `--dialog-metric-*` |
| 表单项与标签 | 输入 / 下拉 / 日期 / 文本域使用浮动标签（见「浮动标签」）：标签不占独立一行，未输入时在框内、聚焦或有值后缩到框线上并断开框线；表单项之间仍 `--dialog-field-gap`（20px，窄屏 16px，末行归零）。非输入项（开关 / 复选标签）保留原标签行，标签到控件 `--dialog-label-gap`（4px）。标签行不保留 Naive 默认的 24px 空态占位；反馈区 `min-height: 0`，校验报错出现时按内容自然撑开，报错仍然可见 |
| 旧版 n-grid 表单 | 工作 / 隐患 / 台账的新增编辑弹窗仍用 `n-grid :cols="2"`：每个字段是 `n-grid-item` 的唯一子元素，会命中 `.n-form-item:last-child` 丢掉下边距，必须显式 `:y-gap="20"` 补行距（否则字段与浮在框线上方的标签挤在一起、校验提示压到下一行）。新表单一律用 `.form-grid`（≤768px 自动单列） |
| 外框 | header `--dialog-header-padding`、content `--dialog-content-padding`、footer `--dialog-footer-padding`（桌面 `16px 22px 12px` / `14px 22px 18px` / `12px 22px 18px`）；嵌套卡片（如流水摘要块）用 `--dialog-block-radius` / `--dialog-block-padding` |
| 分组与区块 | 弹窗内区块标题统一挂全局类 `dialog-section-title`（13px / 600 / 下间距 8px）；辅助说明挂 `dialog-hint`（12px / 弱色）。`n-alert` 的下间距、`n-divider` 的上下间距、`n-collapse` 头部字号分别走 `--dialog-block-gap` / `--dialog-section-gap` / 正文令牌 |
| tabs | 弹窗内 tab 字号 `--dialog-tab-size`（13px）、标签间距 `--dialog-tab-gap`（桌面 32px / 窄屏 18px）、tab 与内容间距 `--dialog-tab-content-gap`（桌面 16px / 窄屏 12px）。详情字段分组的行距与普通弹窗相同，不再单独写一套。多 Tab 编辑弹窗（用户详情 / 申购计划 / 申购记录）用 `equal-height-tabs`：所有面板叠在同一网格行，按最高面板撑开高度，未激活面板加 `equal-height-tabs__pane--inactive` 保持占位但不可见、不可交互，切换 tab 时弹窗高度不跳动 |
| 页脚 | 按钮统一 `--dialog-footer-button-height`（28px）/ `--dialog-footer-button-size`（12px）/ `--dialog-footer-button-padding`，按钮组与左右分组间距 `--dialog-footer-gap`（8px）；≤360px 由令牌压到 26px / 11px。页脚结构统一用全局 `.modal-footer` / `.modal-footer-left` / `.modal-footer-right`，不要逐组件复制 |
| 内容区滚动 | 桌面用 `--dialog-body-max-height`（`min(70vh, 660px)`）与 `--dialog-scroll-gutter`（12px）；窄屏 / 矮视口由全局断点解除内层上限，只保留内容区一层滚动 |
| 宽度 | 仍按信息量用 `width: min(标准宽, calc(100vw - 24px/32px))` 取宽度，不强制所有弹窗同宽 |
| 参考实现 | 用户详情弹窗（`UsersView.vue`）是完整参考：top 标签 + 浮动标签、`size="small" :show-feedback="false"`（控件高度仍由全局 `--control-height` 覆盖）、双列 `.form-grid` + 弹窗内 tab；其余弹窗保持各自的 `label-placement`（top / left 均可），字号、行高、间距、控件高度必须引用同一套令牌 |

### 详情弹窗

**网页端不再有详情页**：物资档案、操作记录、申购计划、申购记录四类详情统一用弹窗承载
（`StockMaterialFormModal.vue`、`OperationDetailModal.vue`、`PurchaseRecordDetailModal.vue`，
以及 `PurchaseMaterialsView.vue` 里的计划详情弹窗）。申购记录详情弹窗由申购记录列表页与申购计划详情弹窗的
「查历史」共用：弹窗内点历史记录时**在当前页叠加打开它**，不跳转到申购记录页。
有写权限时弹窗内直接编辑，与列表的「新建」共用同一套表单；无写权限时字段禁用、页脚只留「取消」
（保存与页级操作都按写权限隐藏，`canWrite` 同时传给表单与图片/选择类子组件）。

| 项 | 要求 |
| --- | --- |
| 形态 | `n-modal preset="card"`，宽度与同类弹窗一致；移动端自动获得「移动端弹窗」一节的全局规则，页面不写断点 |
| 分组 | 字段多时优先按业务域拆成**弹窗内 tab**（管理端用户详情 3 个：基本信息 / 权限 / 安全与接入；申购计划 3 个：物资信息 / 申购信息 / 备注与附件；申购记录 4 个，多一个「采购进度」），用 `n-tabs type="line" size="small"` + `display-directive="show"`（切 tab 不丢输入，表单校验覆盖全部字段）。保存前先定位缺必填项的 tab 并自动切过去，报错不能留在隐藏 tab 里。tab 字号与间距走「弹窗统一排版」一节的 `--dialog-tab-*` 令牌。字段较少的弹窗用 `n-divider` 分节（“单据信息”“物资明细”），标题用业务名词，不用“基本信息 1” |
| 行距 | 与所有 `preset="card"` 弹窗同一套行距：标签到控件 `--dialog-label-gap`、表单项之间 `--dialog-field-gap`，空态不预留校验反馈区（报错出现时撑开）。`data-detail-modal` 只用于识别详情弹窗，不再切换密度 |
| 布局 | 两列用 `form-grid` |
| 页脚 | 左侧放页级操作（删除、转入申购记录、恢复为计划、反向冲销、在新页面打开）与只读摘要（最后更新时间、状态标签）；右侧放「取消 / 保存修改」，只保留一个主按钮 |
| 互转刷新 | 单条 / 批量的「申购计划 → 申购记录」与「申购记录 → 申购计划 / 再次申购」都从当前列表的弹窗发起，成功后**关闭弹窗并刷新当前列表**、另一端列表用 `markListStale` 在切换过去时刷新，不自动跳转到对端列表（不打断当前核对流程，也不自动打开对端详情弹窗） |
| 弹窗内查历史 | 申购计划详情弹窗的「查历史」只打开历史申购记录弹窗；点某条记录时在**上层叠加**申购记录详情弹窗（保存后按原条件重查历史列表），**不跳转到申购记录页**——跳页会停用当前计划弹窗，正在填写的计划与会话内的查询条件都会丢 |
| 字段保存 | 关联物资、选择单位等随整表保存，不为单个字段加独立保存或确认流程 |
| 破坏性操作 | 不得与主要保存按钮同视觉权重 |
| 遮罩关闭 | **点击弹窗外部即可关闭**。因此详情弹窗必须写 `:mask-closable="false"` + `:close-on-esc="false"`（组件库的这两个开关会直接改 `show`、绕过确认），再由 `@mask-click` / `@esc` / `@close` 统一调用 `useMaskCloseGuard`：无未保存修改时直接关，有修改时弹「放弃修改 / 继续编辑」二次确认。`@close` 的处理函数必须返回 `false`（否则组件库会抢先关闭，拦不住误触）。只读看详情时脏判定应为 `false`，点遮罩直接关 |
| 直达链接 | 打开时把 id 写进列表页 URL 的 `?detail=<id>`，刷新 / 收藏 / Ctrl+点击新标签都能直接回到该弹窗；关闭时清掉该参数。列表页需在 `usePagedTable` 的 `urlSync.preservedQueryKeys` 里声明 `'detail'`，否则翻页 / 筛选会把它冲掉 |
| keepAlive 隔离 | URL → 弹窗的 watcher 必须同时满足两点：①判 `route.name` 是不是自己这条路由（`keepAlive` 列表页跳走时只是被停用、watcher 仍会跑，否则会拿对方的 id 查自己的数据，并把对方刚写进的 `?detail=` 改写成自己的 id）；②判当前实例是否激活（`onActivated` / `onDeactivated`）：关闭 / 淘汰标签页后旧缓存键的实例仍留在 keep-alive 缓存里，不判断激活会跟着新实例再开一份弹窗（界面一次点出多个弹窗）。停用时收起本地弹窗状态（teleport 到 body 的弹窗不会自动隐藏），重新激活时按 URL 的 `?detail=` 恢复 |
| 详情路径 | 详情只通过列表页 `?detail=<id>` 弹窗打开，不另设 `/:id` 详情页路由 |
| 接线守卫 | 以上关闭接线由 `web/src/views/detailModalClose.spec.ts` 扫源码守住（含「详情弹窗清单与 `data-detail-modal` 标记一一对应」「必须禁用组件库自身的遮罩/ESC 关闭」「三条路径都转发 requestClose」「@close 返回 false」「不再引用已移除的详情路由」）；**新增详情弹窗必须同步接线并把文件加进该 spec 的清单**，否则漏接会静默失效。申购计划 ⇄ 申购记录的单条互转（按钮、接口入参、关闭弹窗 + 刷新列表、无写权限只读）由 `web/src/views/procurement/purchaseConvertFromDetailModal.spec.ts` 守住，keep-alive 旧缓存实例不重复弹窗由 `web/src/views/procurement/detailModalKeepAlive.spec.ts` 守住；申购类详情弹窗的字段分组 tab 与「缺必填项时自动切 tab」由 `web/src/views/procurement/detailModalTabs.spec.ts` 守住；「查历史」点开记录叠加详情弹窗、不跳申购记录页由 `web/src/views/procurement/purchasePlanHistoryRecord.spec.ts` 守住 |

> 历史：详情页曾用 `detail-toolbar`（返回入口）与 `detail-grid`（主信息 + 侧栏）两个全局类，
> 现已随详情页一并删除；不要在新代码里引用这两个类名。

### 移动端弹窗

`preset="card"` 弹窗在**窄屏或矮视口**（`(max-width: 768px), (max-height: 560px)`）由 `styles.css` 一段带标记的全局规则统一决定，**页面不写断点、不加局部样式**：

| 项 | 要求 |
| --- | --- |
| 四周留白 | 弹窗外框与视口之间留出余地：左右固定 `18px`，上下**最多 `72px`**（`padding: var(--dialog-pad-y) 18px`） |
| 上下留白自适应 | 上下留白取 `min(72px, (视口高 - 260px) / 2)`：默认为 72px，只在视口压到 404px 以下才收窄，保证弹窗始终有 260px 可用高度（否则页脚会被挤出卡片、按钮直接看不见） |
| 整窗限高 | 弹窗最高 `calc(var(--dialog-avail) - var(--dialog-pad-y) * 2)`（`--dialog-avail` 为 `100dvh`，`100vh` 作回退）——**与留白同源**，卡片 + 上下留白正好铺满视口，页脚不会跑到屏幕外 |
| 命中条件 | 必须同时匹配**宽与高**：手机横屏（如 844×390）宽度 > 768px，只按 `max-width` 判断会让整套规则失效、弹窗（416px）比视口（390px）还高 |
| 内部滑动 | 只保留**一层**滚动，由内容区（`.n-card-content`）承担；`n-scrollbar` 的行内 `max-height` 与隐患弹窗 `.modal-body` 的上限在这里让位；标题行与页脚 `flex: none` 保持自然高度（否则限高后页脚被压扁、按钮溢出卡片下沿），收缩量全部由内容区承担 |
| 底部按钮 | 底下一排按钮必须排成**一行**：按内容宽度不换行，并缩小尺寸与字号——≤768px 用 `--dialog-footer-button-height`（28px）/ `--dialog-footer-button-size`（12px），≤360px 由令牌再压到 26px 高 / 11px；极窄时由页脚横向滑动承接（与 `.page-actions` 同一约定） |
| 页脚间距 | 页脚内边距与按钮间距走 `--dialog-footer-padding` / `--dialog-footer-gap`：窄屏上边距为 `14px`，≤360px 只收窄左右（`14px 8px 8px`），**上边距必须保持同值**——写成 `0 8px 8px` 会把按钮上方的间距静默清零 |
| 宽度收缩 | 弹窗卡片 `min-width: 0`：部分弹窗写死了 `width: min(960px, 92vw)` / `calc(100vw - 32px)`，窄屏上可能比「视口减左右留白」还宽，flex 默认 `min-width: auto` 又拒绝收缩，会让左右留白一侧大一侧小 |
| 影响范围 | 只作用于 Naive 生成的 `.n-card.n-modal`；`.n-dialog`（确认弹窗）与 `n-image` 预览不匹配该作用域，确认弹窗的字号 / 内边距由 `theme.ts` 的 `Dialog` 覆盖与弹窗对齐 |
| 桌面端 | 不命中该断点时内容区滚动上限统一用 `--dialog-body-max-height`（`min(70vh, 660px)`），不再各弹窗分别写 `70vh / 65vh` |

弹窗底部按钮组仍用 `n-space` / `.modal-footer` 组织，无需为移动端改动模板；新增弹窗只要沿用 `preset="card"` 即可自动获得上述行为。改动这段规则时 `web/src/views/mobileDialog.spec.ts` 会守住上述接线（含「留白必须自适应」「必须同时匹配宽高」「页脚不得参与收缩」三条回归）。

### 移动端报修问卷（页面内表单）

检修作业的「报修」页在手机（`max-width: 768px`）上不再使用列表 + 弹窗，改为**问卷式表单 + 我的报修记录**；桌面保持管理列表。两套形态共用同一份表单逻辑（`composables/useRepairReportForm.ts`），避免字段与校验两处漂移。

| 项 | 要求 |
| --- | --- |
| 切换方式 | 只在页面入口用 `useMediaQuery('(max-width: 768px)')` 切换 `RepairMobileReport` / `RepairDesktopReport`，子组件内不再写断点 |
| 问卷结构 | 必填问题按序号排列：1 报修设备（必填）/ 2 故障现象（必填）/ 3 报修车间（必填）/ 4 报修时间（必填）；选填信息（报送部门、电话、子项、位号、风险源）收进折叠面板，现场照片独立一题 |
| 报修人 | 自动取当前登录用户，只读展示并标注「自动带出」，不提供输入框 |
| 记录列表 | 「我的报修记录」卡片：任务单号 + 状态标签、设备名称、故障描述（最多两行）、报修时间 / 车间、检修负责人或「等待接单」；整卡点击打开详情弹窗，本人待接单时卡片右下角出现「编辑报修」（回填到上方问卷并滚动到表单） |
| 分页与刷新 | 每页 10 条，超过一页显示简单分页；提交 / 编辑保存 / 验收 / 撤销后自动刷新记录 |
| 权限 | 无 `repair:create` 时不显示问卷；本人待接单的「编辑报修」按 `repair:write` 出现。两者都没有时只显示记录并提示联系管理员开通；记录仍遵循「只看自己」 |
| 复用 | 表单与桌面弹窗共用 `useRepairReportForm`；详情 / 验收 / 撤销复用 `RepairHandleModal`，不新增第二套处理逻辑 |

### 表单表面（弹窗）

一级编辑表单统一用 `components/FormSurface.vue`，**始终以居中弹窗打开**，宽度沿用各表单原来的尺寸；字号、间距沿用同一套 `--dialog-*` 排版令牌，不另起密度。

| 项 | 要求 |
| --- | --- |
| 弹窗宽度 | 沿用各表单原宽度（`min(宽度, calc(100vw - 24px))`），窄屏自动收缩 |
| 固定区 | header 与 footer 固定，只有内容区一层滚动；页脚按钮始终可见 |
| 窄屏 | 宽度不超过视口减左右留白，页脚按钮保持单行 |
| 关闭 | 遮罩 / ESC / × 分别 emit 给调用方；详情表单必须接 `useMaskCloseGuard`，有未保存修改先确认。ESC 一次只关最上层：图片预览 / 下拉面板等上层已处理本次 ESC 时，`FormSurface` 不再 emit `esc` |
| 修改计数 | 编辑态主按钮显示「保存修改（n 项）」，`n` 来自 `useFormDiff` 的 `changedCount`（按叶子字段值比较，数组按值）；新增态只显示「保存」。不因为 `n=0` 禁用保存（加载下来就缺必填项时仍要能点保存看到校验提示） |
| 二级弹窗 | 从弹窗里再打开的确认、选择器、历史记录、转入 / 再次申购等仍是**居中弹窗**，不套 FormSurface |
| 详情标记 | 四类详情（物资 / 流水 / 申购计划 / 申购记录）传 `detail`，由 FormSurface 输出 `data-detail-modal`，`detailModalClose.spec.ts` 守住关闭接线与清单 |

新增一级编辑表单时直接包 `<FormSurface>`，不要再手写 `<n-modal preset="card">`；小型确认框、单字段二次操作与选择器保持 `NModal` / `useDialog`。

### 菜单统一规范（下拉 / 选择器 / 右键 / 用户菜单）

所有浮出来的菜单是同一套设计：左下角用户菜单、表格行的操作 / 导出 / 批量下拉、标签页「⋯」、
筛选里的下拉与日期面板、应用内右键菜单，全部遵守下表。

| 项 | 要求 |
| --- | --- |
| 材质 | 半透明磨砂玻璃：`background: --color-menu-surface` + `backdrop-filter: blur(--blur-menu) saturate(180%)`（`30px`）+ `1px --color-menu-border` + `--shadow-menu`。不允许出现「只有半透明底、没有模糊」的面板 |
| 覆盖范围 | `.n-dropdown-menu`（下拉与子菜单）、`.n-base-select-menu`（选择器）、`.n-tree-select-menu`（树选择）、`.n-date-panel` / `.n-time-picker-panel`（日期 / 时间）；右键菜单由 `ContextMenu.vue` 取同一组令牌。材质只在 `styles.css` 的「菜单材质」一段定义，页面与组件不重复写 |
| 形状 | 面板 12px 圆角、5px 内边距；行高 30px、行内高亮 7px 圆角（与面板同心）、13px 字号、15px 图标 |
| 悬停 | 浅灰垫底 `--color-menu-hover`（浅色档黑 6% / 深色档白 9%），文字保持原色、不反白 |
| 选中 | 浅蓝底 `--color-menu-selected` + `--color-menu-selected-text`：浅色档是淡蓝底 + 主色文字，深色档是蓝色叠加 + 白字（深色面板上「浅蓝」用蓝调叠加表达，白字才够 4.5:1）；选中项再悬停用 `--color-menu-selected-hover` |
| 分隔线 | `1px --color-menu-separator`，与行内高亮同缩进 |
| 破坏性项 | 文字 `--color-danger`，悬停同样浅灰垫底；始终排在菜单最后 |
| 降级 | `prefers-reduced-transparency: reduce` 退化为 `--color-surface` 不透明底并去掉模糊；`prefers-contrast: more` 描边加深 |
| 守卫 | `theme.spec.ts` 校验下拉的悬停 / 选中 / 选中文字与 `--color-menu-*` 同值、材质选择器覆盖全部菜单面板、悬停与选中的文字对比度 ≥ 4.5:1 |

### 左下角用户菜单

| 项 | 要求 |
| --- | --- |
| 结构 | 固定在侧栏（移动端抽屉）左下角：展开态「用户图标 + 用户名 + 权限摘要」两行文字，用户名为主要信息，权限摘要用弱文本（系统管理 / 某模块读写 / 只读）；侧栏折叠时只留用户图标 |
| 头像 | 系统无头像能力，不做首字母头像；账号入口用组件库的用户图标 |
| 样式 | 默认轻量，仅悬停与键盘聚焦时用主色浅背景 + 弱边框；保留下拉的可交互状态与焦点样式 |
| 下拉内容 | 向上展开：先「外观」二级菜单（悬浮向右展开自动 / 浅色 / 深色，当前档勾选），随后「表格」二级菜单（表格模式 / 紧凑列表 / 舒适列表，全局生效）；不含项目切换（项目仅作为申购计划 / 记录列表筛选条件）；系统切换入口只留一项（业务端有系统管理权限时为「管理控制台」，管理端为「返回业务系统」）；分隔线之后是「用户设置」与「退出登录」（小程序 web-view 内不提供退出登录，改为「退出网页版」返回小程序首页） |
| 外观入口 | 外观只保留用户下拉里的一处入口，界面不再放独立的明暗切换图标；父项图标反映当前实际明暗（`auto` 档按解析结果） |
| 表格入口 | 表格模式只保留用户下拉里的一处入口，表格工具栏不再放密度 / 视图按钮；父项图标反映当前模式，子项当前档显示对勾 |
| 级联安全区 | 「外观 / 表格 / 线路」二级菜单按安全三角区保持展开：鼠标从父项斜向移入子菜单时，途中穿过父菜单里的其它项不会导致误切换或收起；三角区只做短暂过渡（停留上限约 400ms），停在其它项上超时、移出三角区或点击其它项后恢复正常切换（`composables/useDropdownSafeTriangle.ts`） |

### 右键菜单

应用内右键统一弹出自定义菜单（Apple 上下文菜单语义），不各自实现、也不保留浏览器默认菜单。

| 项 | 要求 |
| --- | --- |
| 接管范围 | 只接管 `#app` 内的右键：空白、文本、卡片、表格单元格与移动端记录卡都弹自定义菜单；**输入框 / 文本域 / 可编辑区 / 链接 / 图片保留浏览器原生菜单**（粘贴、在新标签页打开、保存图片属于浏览器能力，抢过来反而丢功能） |
| 组成 | 全局一份：`components/ContextMenuHost.vue`（在 `App.vue` 内挂载并安装监听）、`components/ContextMenu.vue`（面板）、`composables/useContextMenu.ts`（状态、命令构造、全局接管） |
| 命令 | **只列当前上下文确实可用的命令，不可用直接不出现（不置灰）**：表格单元格给「复制单元格 / 复制整行」，移动端记录卡给「复制本条记录」，申购计划 / 申购记录列表行在可写且可调整时给「调整顺序」，有选中文字时给「复制」，页面级固定给「复制页面链接」，滚动超过阈值才出现「回到顶部」。命令必须同时能在页面主界面找到，右键不是唯一入口 |
| 分组与标签 | 最多三组，用分隔线分组；每项一个短动词标签 + 系统风格图标；菜单不显示标题，不重复显示快捷键 |
| 外观 | 同「菜单统一规范」：磨砂玻璃材质 + 12px 圆角 + 5px 内边距 + 30px 行高 + 13px 字号 + 15px 图标，全部取 `--color-menu-*` 令牌 |
| 选中态 | 悬停 / 键盘移动用浅灰垫底（`--color-menu-hover`）、文字保持原色；当前生效项（`checked`）用浅蓝底 + 主色文字（`--color-menu-selected` / `--color-menu-selected-text`）；破坏性命令文字用 `--color-danger`，悬停同样浅灰垫底，且始终排在最后 |
| 定位 | 以指针为锚点；贴近视口右 / 下边时自动翻转到指针左 / 上侧，四周至少留 8px；页面滚动、窗口缩放、窗口失焦都关闭菜单 |
| 键盘与语义 | `role="menu"` + `role="menuitem"` + `aria-activedescendant`；↑ ↓ / Home / End 移动、Enter / Space 执行、Esc 关闭并把焦点还给触发前元素、Tab 直接关闭（菜单不是焦点陷阱） |
| 可访问性 | `prefers-reduced-transparency: reduce` 时退化为 `--color-surface` 不透明底；`prefers-contrast: more` 时描边加深；`prefers-reduced-motion: reduce` 时不做缩放淡入 |
| 扩展 | 页面要加命令用 `registerContextMenuProvider`（返回项排在内置命令之前，同 key 覆盖内置项），不要在页面里另造一个右键菜单；新增命令仍然遵守上面的「只列可用项 / 最多三组 / 主界面有同样入口」 |

### 二级库信息分工

| 项 | 要求 |
| --- | --- |
| 库存查询 | 二级库菜单第一入口，集中展示当前库存、低库存状态与库存操作 |
| 物资档案 | 展示名称、型号规格、计量单位等档案信息，另有「当前库存」「安全库存」两列 |
| 状态设计 | 物资档案不设启用/停用状态及相应筛选、按钮、标签；操作列为编辑，未产生出入库记录的物资另给删除入口 |
| 筛选项 | 必须与当前用户权限一致，无权限的数据状态直接从选项中移除（后端同步校验） |

### 导出、导入与批量操作

| 项 | 要求 |
| --- | --- |
| 位置 | 默认由 `components/data/DataTable.vue` 渲染在表格工具栏右侧；表格没有工具栏时放页级 `.page-actions`。筛选卡片只承载筛选与查询/重置，不再单独放导出按钮 |
| 命名 | 统一叫“导出”，具体内容由按钮标题、下拉选项与操作反馈说明 |
| 交互 | 下拉菜单**悬浮即展开**（`NDropdown trigger="hover"`），不需要先点击按钮；即使只有一种方式也由同一按钮的下拉菜单承载（导出 / 导入 / 批量一致）；有选中行时优先导出选中 |
| 选项 | 明确区分“查询结果”“已选数据”与业务模板等范围；依赖勾选数据的选项在未选择时禁用 |
| 导入菜单 | 导入统一用「导入」下拉菜单（`secondary` 浅色按钮，悬浮展开，导入中禁用）：物料编码库提供物料表 / 价格表两种导入，华星总库存与二级库 Lite 提供「导入表格全量更新」 |
| 批量菜单 | 批量操作统一收进「批量（已选 N）」下拉菜单（如申购计划的批量修改 / 批量转为申购记录、申购记录的批量修改）；未选中时菜单项禁用，不再并排多个批量按钮 |
| 复用 | 导出用 `web/src/components/ExportButton.vue`，导出 / 导入 / 批量菜单共用 `web/src/components/ActionMenuButton.vue`；页面只提供选项与 `@select` 业务逻辑 |

## 图片附件

统一使用 `web/src/components/ImageUploader.vue`，不得在页面内新增原生文件选择器或另一套上传卡片。

| 项 | 要求 |
| --- | --- |
| 表单标签 | 统一写“图片附件” |
| 格式与数量 | JPG、PNG、WebP；单张 ≤ 10 MB；默认最多 9 张。**界面不写小字说明**：格式由文件选择框的 `accept="image/jpeg,image/png,image/webp"` 限定（选择器只列出这三种图片），超量与超大在选中后由 `validateImageSelection` / `validate` 拦截并提示 |
| 交互 | 点击选择与 `Ctrl+V` 粘贴；多选时最多 2 张同时上传，其余排队；**上传在途时添加入口照常可点**，可继续选图或粘贴（新文件进同一队列排队），不因已有在途请求而被挡住 |
| 上传反馈 | 每个文件一行独立状态与进度条（排队中 / 计算摘要 x% / 比对已有图片… / 上传中 x% / 失败可重试 / 可移除），慢网下不因单个文件失败中断其余。进度**最多显示到 99%**：请求体发完不代表服务端处理完，100% 只留给「该项从队列消失」的完成态 |
| 上传耗时 | 进度条下方同时显示「用时 x秒 / x分xx秒」，每秒刷新，让用户知道是慢还是在卡住。用时从**排到自己、真正开始处理**时起算，排队等待不计入；已失败项冻结显示本次耗时，重试后重新起算。数字用等宽（`font-variant-numeric: tabular-nums`）避免每秒抖动 |
| 保存联动 | 上传在途（含排队）时保存按钮必须禁用（`<n-button :disabled="…">`），避免 `image_ids` 漏掉还没传完的图；失败项是终态、不阻塞保存。同一表单有多个上传组件时各绑一个 `ref`，保存按钮按「任一为真即禁用」判断 |
| 免重复上传 | 超过 1 MB 的图片由组件自动先算摘要查重：命中且本地二次校验通过就直接复用，提示「已直接复用、免于重复上传」；查重失败静默降级为正常上传 |
| 删除确认 | 点删除按钮只弹二次确认弹窗（`useDialog`），确认后才调删除接口 |
| 组件职责 | 缩略图、删除按钮与二次确认、禁用态、上传队列与逐项进度由组件处理；不渲染格式 / 大小 / 数量的小字提示行 |
| 页面职责 | 用 `v-model:files` 绑定文件列表、`v-model:busy` 绑定保存禁用位，不自行拼预览地址或删除逻辑 |

```html
<n-form-item label="图片附件">
  <ImageUploader v-model:files="images" v-model:busy="imagesUploading" />
</n-form-item>
```

## 状态与反馈

| 语义 | 颜色 |
| --- | --- |
| 主操作 | 主题蓝色 |
| 成功 / 启用 / 已完成 | 绿色 |
| 风险提醒 / 低库存 | 黄色或橙色 |
| 删除 / 失败 / 不可逆 | 红色 |
| 普通统计标签 | 中性色或主题浅色，不滥用状态色 |

加载、成功、失败反馈优先用 Naive UI 的 message、notification、dialog 与 loading。

### 加载遮罩

| 场景 | 组件与要求 |
| --- | --- |
| 局部加载 | `web/src/components/LoadingMask.vue`：模糊遮挡 + 居中 loading（可带一行文案），不用整页遮罩 |
| 宿主元素 | 遮罩范围由宿主决定（`position: absolute`），宿主需有定位上下文；`.page`、`.n-card`、`.share-table-card`、`.settings-grid` 已提供 |
| 禁用 | 禁止页面内自造遮罩样式或恢复“整块变淡”的旧做法 |
| 整页阻塞 | 仅限导出等全局操作（`ExportLoadingOverlay`） |
| 防重复提交 | 确认弹窗统一用 `web/src/composables/useImportConfirm.ts`：确认后按钮立即转圈并禁用，同时禁用取消/遮罩/Esc 关闭 |

## 实现约束

| 项 | 位置 / 要求 |
| --- | --- |
| Naive UI 主题覆盖 | `web/src/theme.ts` |
| 跨页面布局与视觉类 | `web/src/styles.css` |
| 表格列宽令牌 | `web/src/constants/table.ts` |
| 单页样式 | `<style scoped>` 只保留该页独有的布局或交互样式 |
| 颜色 | 优先用 CSS 变量或主题令牌，避免新增硬编码色值 |
| 右键菜单 | 命令走 `composables/useContextMenu.ts`，扩展用 `registerContextMenuProvider`，不另造一套右键菜单 |
| 组件复用 | 新增重复 UI 前先查 `web/src/components` 是否已有可复用组件 |
| 图标 | `NIcon` + `@vicons/ionicons5`（如 `web/src/layouts/AppLayout.vue` 侧栏），不手写内联 SVG 或字符占位（唯一例外：筛选折叠箭头，`web/src/components/FilterExpandButton.vue` 的内联 SVG，Naive UI 无对应图标）；尺寸与居中交给组件库（`collapsed-icon-size` / `icon-size`），不用 margin/padding 手工微调 |
| 菜单图标 | **只给一级菜单项配图标**：侧栏折叠时只渲染一级图标，二级项图标永远不会出现，加了只是多余噪音；二级项靠缩进区分层级 |

## 变更检查清单

- [ ] 页面主色、按钮、菜单选中态一致
- [ ] 列表页标题下没有可删除的重复说明
- [ ] 卡片复用全局圆角、边框、阴影
- [ ] 筛选区使用紧凑 `filter-card`（无「筛选条件」标题）；页面名在顶部导航条，导入 / 新建 / 批量与重置 / 查询收在卡片底部同一操作行，导出在表格工具栏；表格卡片使用 `data-card`
- [ ] 表格卡片在所有视口下内边距归零、表格占满卡片，且没有误伤复用 `data-card` 的非表格页面
- [ ] 表头上下内边距 10px、内容行 8px，表头略高于内容行；表格字号 / 行高 / 内边距全部走 `--list-table-*`
- [ ] 输入框 / 下拉 / 多选 / 日期 / 文本域使用浮动标签（未输入在框内、聚焦或有值压在框线上并断开框线、占位文字始终不重复），没有只靠 placeholder 当标签的字段
- [ ] 列表页间距 / 行高 / 字号引用 `--page-*` / `--list-*` / `--control-*`，没有页面自写 `.filter-panel` / `.filter-actions` / `.filter-action-buttons` 布局或写死控件宽高
- [ ] 「已启用 N 项」放在筛选操作行左侧，使用 `.filter-count` 小字，出现 / 消失不改变行高
- [ ] 移动端页头/详情工具栏按钮排一排放不下时能横向滑动到每个按钮（不缩小、不换行）
- [ ] 状态色符合语义，未用于普通装饰
- [ ] 新增 / 改动颜色时先明确角色（强调色还是实底色），并跑 `npm run test` 的 `theme.spec.ts` 对比度守卫（实底白字、正文与弱文本、菜单选中项、表头都 ≥ 4.5:1）
- [ ] 图片附件复用 `ImageUploader`
- [ ] 移动端弹窗四周留白、内部单层滑动、底部按钮排成一行；矮视口（手机横屏）与窄屏都要能看见底部按钮（由 `styles.css` 断点规则统一提供，页面未加局部样式）
- [ ] 图标来自 `NIcon` + `@vicons/ionicons5`，折叠态菜单图标居中；二级菜单项没有多余图标
- [ ] 通过 `npm run build`、`npm run test`、`npm run lint`
