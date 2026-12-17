# HXNI 电气无忧 小程序（简称「电气无忧」）

原生微信小程序（扫一扫出库、网页扫码登录确认、隐患登记与整改跟进、台账查看、检修作业、工作管理、水印相机），使用 TDesign Mini Program 组件库（^1.18.0）。启动后通过 `wx.login` 无感登录；未注册用户只有在提交姓名与组织架构后才会创建 OpenID 与姓名映射（组织架构在绑定页用级联选择器从组织树选择，未指定时落默认组织），管理端不支持手工新增。首页「扫一扫」是所有扫码类操作的统一入口：扫物资小程序码按权限进入出库或物资详情，扫网页登录小程序码进入登录确认页。

## 权限位与功能可见性

功能入口与写操作只看账号的权限位（`utils/features.js`，登录会话返回的 `permissions`）：入口按对应模块的 `:read` 位显示，写操作（出库、隐患登记 / 整改）按 `:write` 位显示；二级库 Pro（`warehouse:*`）与二级库 Lite（`lite:*`）是两套独立权限。检修作业按「自己 / 全部 × 只读 / 可编辑」四档权限：`repair:read` 显示「报修」入口、`repair:create` 可登记报修、`repair:write` 可编辑 / 撤销 / 验收自己的报修、`repair:read_all` 显示「接单」与「统计」入口、`repair:write_all` 可接单 / 完成检修；小程序**直接复用网页端同款接口**（`/repairs*`、`/organizations`、`/files/images`），小程序与网页端共用同一枚登录令牌（`access_token`），按用户权限位鉴权，不维护第二套接口。**同时持有两套权限时，首页「二级库 Pro」与「二级库 Lite」两个入口都展示**：两个入口打开同一个库存页，用 `source=pro` / `source=lite` 决定数据源（`resolveInventorySource`），页面标题分别是「二级库 Pro」/「二级库 Lite」；没带 `source` 的旧分享链接按权限兜底（有 Pro 用 Pro）。**出入库记录**（`packages/warehouse` 的 records 页）是 Pro 能力，入口在 Pro 库存页顶部操作条（个人信息页不再提供）；**扫码入库**入口在二级库管理（`packages/warehouse` 的 stock-materials 页，持 `warehouse:write` 可见），不在库存页重复放；Pro 列表卡左上角显示该物资的**首次入库时间**（`first_inbound_at`，最早一笔入库流水、排除冲销来源，无入库流水时不显示）。首页「扫一扫」例外，它是物资码与网页登录码的统一入口，所有已登录用户都展示。权限位只做前端入口拦截，后端数据接口按同一权限位鉴权。

## 本地运行

1. 在本目录执行 `npm install`。
2. 复制 `config/index.example.js` 为 `config/index.js`，把 `apiBaseUrl` 改成实际后端域名（形如 `https://<域名>`，不要带 `/api/v1`）。该文件已被 `.gitignore` 忽略，真实域名不要提交到仓库。
3. 使用微信开发者工具导入本目录。
4. 将 `project.config.json` 的 `appid` 替换为正式小程序 AppID。
5. 在微信开发者工具中执行“工具 → 构建 npm”。
6. 在小程序后台把 `config/index.js` 里的域名配置为 request 与 uploadFile 合法域名。

提交前执行 `npm run check`（静态结构检查，含官方主题令牌、接线与接口域名配置校验）与 `npm test`（页面逻辑冒烟测试，用最小 wx 桩加载页面，不需要开发者工具）。

## 分包与目录结构

页面按功能分组拆成独立分包（目录风格与御坂学习中转小程序一致：`packages/<组>/pages/<页面>/<页面>`），
主包只保留启动与扫码直达页，加上完整的 TDesign 组件库（约 1.5MB，**不做组件裁剪**——
按 `usingComponents` 裁剪会漏掉组件 JS 的 import 依赖，`t-picker` 曾因此真机加载失败）。
上传前 `scripts/upload.js` 会用 `ci.packNpm` 构建完整组件库并校验主包 ≤ 2048KB（当前约 1.72MB，余量 ~320KB）。

| 包 | 页面 |
| --- | --- |
| 主包 `pages/` | 首页、绑定、网页登录确认、个人信息、扫码出库、出库成功、注册关闭 |
| `packages/warehouse` | 二级库库存、物资详情、物资档案、物资表单、扫码入库、出入库记录 |
| `packages/procurement` | 申购计划 / 计划详情、申购记录 / 记录详情、物料编码 / 编码详情 |
| `packages/ledger` | 台账查看、台账详情 |
| `packages/hazard` | 隐患管理、隐患详情、隐患登记 |
| `packages/work` | 工作管理、任务详情、任务表单 |
| `packages/repair` | 检修作业：报修、接单、统计、报修详情、报修登记 / 编辑、完成检修 |
| `packages/tools` | 水印相机、水印设置 |

主包页面是**小程序码的固定落点**：物资码指向 `pages/outbound/outbound`、网页登录码指向
`pages/web-login/web-login`（`server/internal/service/miniprogram/wechat.go`），已打印的历史码
依赖这两个路径，所以它们不挪分包；分包页面的启动 / 回跳路径 `/packages/<组>/pages/...`
由 `pages/bind` 与 `utils/navigation.js` 统一放行。

## 静态资源（网页前端引用）

代码包里不放图片等静态资源：`assets/` 已删除，分享卡片图等统一放到网页前端
（仓库 `web/public/miniprogram/` 目录，随 EdgeOne 自动构建发布），小程序端通过
`utils/assets.js` 的 `shareLogoUrl()` 等拼接 `https://electrical.yangrucheng.top/miniprogram/<文件名>`
直接引用。新增静态资源时把文件放进 `web/public/miniprogram/` 并在 `utils/assets.js` 里加对应
取值函数；小程序后台需把 `electrical.yangrucheng.top` 加入 downloadFile 合法域名。

## 接口域名配置

仓库是公开的，接口域名不写入版本库：运行时的 `config/index.js` 由本地配置或 CI 生成，仓库只保留 `config/index.example.js` 模板。

- 本地开发：复制模板后只填域名（origin），`/api/v1` 前缀由 `config/api.js` 统一追加。
- CI 上传：工作流从 GitHub Secret `MINIPROGRAM_API_BASE_URL` 生成 `config/index.js`（结尾斜杠会被去掉），缺失时直接失败。
- `npm run check` 会校验 `apiBaseUrl` 是纯域名（不带路径），且 `config/api.js` 能正确追加 `/api/v1`。

## 深色模式（自动跟随设备）

小程序端不提供手动切换：`app.json` 保持 `darkmode: true` + `themeLocation: theme.json`，外观由 TDesign 官方主题文件 `theme.wxss` 的 `@media (prefers-color-scheme: light/dark)` 自动跟随设备。

| 层 | 位置 | 约定 |
| --- | --- | --- |
| 官方主题 | `theme.wxss` | TDesign 官方浅 / 深两套 `--td-*` 令牌，靠 `prefers-color-scheme` 自动切换；除深色档的品牌背景令牌外不要手改官方色值 |
| 深色背景 | `theme.wxss` 深色档 | **页面与卡片容器用灰色系**（品牌浅底 `--td-brand-color-1/2` 改灰）；**头图 / 详情摘要卡保持品牌蓝，但明暗各一组渐变**：浅色 `#0052d9 → #366ef4`，深色深藏蓝 `#103d88 → #054bbe`；头图内再叠加两片缓慢漂移的柔光与一道斜向流光（`prefers-reduced-motion` 时停用动画）。主按钮、悬浮圆钮、图标、文字继续用主题蓝，不把界面做成黑白 |
| 项目别名 | `app.wxss` | 第一行 `@import "theme.wxss";`；`page, .page` 把 `--app-*` 语义别名全部指向官方 `--td-*`（如 `--app-bg: var(--td-bg-color-page)`） |
| 原生外观 | `theme.json` | 窗口底色与官方页面底色一致（浅色 `#f3f3f3` / 深色 `#181818`），`darkmode` 自动切换状态栏与下拉区域 |
| 导航栏 | `components/app-navbar` | 内部用 `t-navbar`，底色 / 标题色引用 `--app-*`，自动跟随主题 |

- 页面与组件样式**只引用 `--app-*` / `--td-*` 变量，不写颜色字面量**（`npm run check` 会拦截），也不在页面里用 `@media (prefers-color-scheme)`。
- 顶部头图统一：首页品牌头图、绑定页品牌面板、个人信息身份卡、各详情页摘要卡与物资摘要卡共用 `app.wxss` 的 `.detail-hero` 底座（品牌蓝渐变 + 左上柔光 + `28rpx` 圆角 + 统一留白），首页只在这层之上叠加轨道装饰；头图内**不放点击复制字段**。明暗两档的渐变与柔光色在 `theme.wxss` 的 `--td-hero-glow-a` / `--td-hero-glow-b` / `--td-hero-sheen` 里分别配置，`.detail-hero::before`（两片柔光漂移，15s）与 `::after`（斜向流光扫过，9s）只动 `transform` / `opacity`。
- 不再有 `utils/theme.js`、`withTheme`、`themeClass`、外观选择器或本机档位 storage；系统切换深色时无需任何 JS。
- 全站 `navigationStyle: custom`，每个页面首行是 `<app-navbar title="{{i18n.xxx}}" />`；列表页不再写顶部大标题，详情统一走独立页面而不是弹窗（`npm run check` 会校验 app-navbar 接线）。

后端需要配置：

```env
APP_WECHAT_MINI_PROGRAM_APP_ID=第一个小程序AppID,第二个小程序AppID
APP_WECHAT_MINI_PROGRAM_APP_SECRET=第一个小程序AppSecret,第二个小程序AppSecret
```

AppID 和 AppSecret 按相同顺序使用英文逗号分隔，可继续追加任意数量。AppSecret 仅配置在
后端，不得写入小程序代码。

## 列表页筛选与分字段搜索

列表页统一用共享组件 `components/filter-panel`（搜索 + 筛选）：收起态只占一行「字段选择 + 搜索框 + 筛选按钮（带已选数量角标）」，
点开是底部弹层，分区平铺选项。筛选维度再多也不占首屏；生效条件个数只体现在筛选按钮的角标上，具体条件在弹层里看与改。

**分字段搜索**指**多个字段组合搜索**，与网页端「每个字段一个输入框」一致：

- 弹层顶部把该页每个字段都列成一个输入框，填哪几个就**同时满足**哪几个（AND），留空的不参与过滤。
- 收起态的搜索框只做「综合搜索」（跨字段 OR），不放字段选择器——组合搜索统一在弹层里做。

| 页面 | 搜索字段 | 筛选维度 |
| --- | --- | --- |
| 二级库 Pro / Lite（同一库存页） | 综合 / 名称 / 型号规格 | 库存状态、库存数量区间（Lite 数据源只有综合搜索） |
| 华星总库存 | 综合 / 名称 / 型号 / 货品编码 | 申购部门（多选）、申购人（多选）、首次入库日期区间 |
| 申购计划 | 综合 / 名称 / 型号规格 / 物料编码 | 紧急程度、类别、提报员工（当前用户置顶）、实际需求人、需求部门、子项号、计划日期区间 |
| 申购记录 | 综合 / 名称 / 型号 / 物料编码 / 追溯号 / 申购单号 / 用途 | 状态、类别、子项号、业务员、提报员工、实际需求人 |
| 隐患管理 | 综合 / 检查区域 | 整改状态、仅逾期、隐患等级、隐患类型、责任单位、整改员工、检查日期区间 |
| 工作管理 | 综合 | 标签（多选）、完成状态 |
| 检修作业 · 报修 / 接单 / 统计 | 综合 | 任务单状态、报修车间、报修日期区间 |
| 物料编码 | 综合 / 名称 / 型号规格 / 物料编码 | — |
| 台账查看 | 综合 | 标签（平铺 + 层级路径，选中父标签包含子标签） |

面板里点选项只改草稿，点「确定」一次性生效；点「重置」清空全部条件并立即生效（角标归零）。
多选在请求里用 `|` 连接（后端按「任一」匹配），区间拆成 `from` / `to` 两个参数。
选项来源：固定枚举在页面内置，自由文本来自各页的 `filter-options` 接口（分享带来的值若已不在候选里会补进选项）。

筛选项接口失败时**不弹提示**（列表本身是好的），面板顶部会出现一行「筛选项没加载出来 · 重新加载」，
点一下只重拉选项。固定枚举分区（状态、等级、仅逾期）不依赖接口，失败时照常可用。

## 组织架构级联选择

绑定页与个人信息页的字段统一叫「组织架构」（原「所属组织」）。绑定页用 `t-cascader` 按 `/organizations` 的 `parent_id` 拼成选项树（`{ label, value, children }`，叶子节点不带空的 `children`，否则级联组件会误判为还要继续展开），默认预选默认组织，选定末级组织后提交 `organization_id`；组织列表加载失败时仍允许留空提交，由后端落到默认组织。`t-picker` 只保留在个人信息页的项目切换。

## 分享带搜索 / 筛选

列表页转发给同事时，会把当前的搜索词、搜索字段与筛选值一起写进分享链接：对方点开分享卡片，**已注册就直接看到同一份筛选结果**；未注册则先绑定，绑定后由回跳参数自动落到同一份结果。覆盖申购计划、申购记录、隐患管理、检修作业（报修 / 接单 / 统计 / 详情）、二级库 Pro / Lite 库存页（分享链接带 `source`，回跳后仍是同一数据源）、华星总库存、物料编码与台账查看。

编解码集中在 `utils/share.js`（小程序 `onLoad` 的 query 不会自动解码，读取时统一解码）；分享值已不在筛选候选项里时会补进面板选项，固定枚举（库存状态、隐患状态 / 等级、仅逾期）则校验后再采用。

## 检修作业

首页「报修 / 接单 / 统计」三个入口对应网页端同一组页面，权限位与网页端一致：

- **报修**（`repair:read`，登记需 `repair:create`，编辑需 `repair:write`）：列表固定传 `mine=true`，只看自己提交的单（read_all 账号也一样），按报修时间倒序，可按状态 / 报修车间 / 报修日期筛选；报修登记与编辑复用 `/repairs`，报修单位默认当前用户所属组织（组织列表来自 `/organizations`），报修图片最多 9 张。
- **接单**（`repair:read_all`，接单 / 完成需 `repair:write_all`）：默认只看「待接单」、按报修时间正序（最早报修优先）；持 `repair:write_all` 可在卡片上直接接单，或在详情里填检修部门 / 车间 / 电话后接单；「维修中」的单据从详情进入「完成检修」页（处理办法必填、6 项安全确认、完工图片）。
- **统计**（`repair:read_all`）：顶部 5 个概览（待接单 / 维修中 / 待验收 / 本月报修 / 本月关闭），下方是全部任务单明细；点击前三个状态卡片会把列表筛到对应状态。
- **详情 / 验收 / 撤销**：报修人本人可在「待接单」时编辑或撤销自己的报修（撤销原因必填）；报修人（或 `repair:write_all`）在「待验收」填写验收结果后关闭工单；已关闭 / 已取消的历史单据保持只读。
- 交接与并发：所有状态流转都带 `version` 乐观锁，冲突时提示刷新后重试；日期时间提交带时区（后端按 UTC 落库、按上海时区统计自然月）。
- 复用网页端接口：小程序与网页端共用同一套接口与登录态令牌（`access` + `refresh`，`token_type` 均为 `Bearer`，权限只看用户权限位）；没有小程序专用业务接口。报修 / 完工 / 工作任务 / 隐患图片统一走 `POST /api/v1/files/images`（multipart 字段 `file`）。

## 水印相机

首页「水印相机」入口（所有已登录用户可用，不看权限位）：拍照后把时间 / 日期星期 / 地点 / 文案四行叠加到成品照片，存进相册。两种拍摄方式——**先拍后写**（定格一张再写文案，所见即所得）与**先写后拍**（文案定稿后实时叠在取景画面上）。

- 合成在离屏 `canvas`（`<canvas type="2d">`）里完成，字号与行距都以照片宽度的 1% 为单位，任何分辨率、横竖比例下相对排版一致；成品长边压到 1440px，避免整张原图解压进画布。
- 拍摄页顶部的「水印设置」进入 `packages/tools` 的水印设置页：**置顶常用词**（点右侧图钉置顶，置顶的词排在拍摄页最前）与**启用的水印项目**（时间 / 日期 / 星期 / 地点 / 文案，至少保留一项）。
- 水印项目的开关**只在设置页提供**，拍摄页不再重复一套开关；拍摄页只写地点与文案，输入卡按紧凑口径（26rpx 字号、文案框按内容长高、上限约四行）。
- 设置只存本机（`utils/watermark.js` 的 `watermarkSettings`，含常用词、置顶列表与开关），不落服务端；拍摄页进入与从设置页返回时重读。
- 「地图选点」用 `wx.chooseLocation`，属于地理位置接口：`app.json` 已声明 `requiredPrivateInfos: ["chooseLocation"]` 与 `permission.scope.userLocation.desc`（`npm run check` 会校验声明与调用一致）；小程序后台还需在「用户隐私保护指引」里声明位置信息用途，并按平台提示在「开发管理 → 接口设置」申请开通对应地理位置接口，否则真机调用会失败。

## 字段值点击复制

详情 / 信息页下方分组卡片里的字段值统一用共享组件 `components/copy-text`：**虚线下划线 + 点击整段写入剪贴板**（TDesign Toast 提示「已复制」），**空值不渲染**。长按选择（`user-select`）保留，两种方式并存。新增详情字段时把值包成 `<copy-text value="{{...}}" />`，并在页面 `usingComponents` 里注册（`npm run check` 会校验组件文件存在）。

顶部头图（首页品牌头图、详情页摘要卡、个人信息身份卡、物资摘要卡）只做摘要展示，**不使用 `copy-text`、不带虚线下划线**；点击复制只出现在下方分组卡片的字段里。

## 当前项目（项目隔离）

业务数据按项目隔离，小程序始终处在某一个项目内：当前项目 id 存本机 storage（`currentProjectId`），每个申购请求（含物料编码查询）都带查询参数 `?project_id=`；仓库 / 隐患 / 台账等全局请求不带。首次业务请求前若本机尚未解析项目会先解析一次再带上 `?project_id=`；申购接口缺失该参数由后端返回 `PROJECT_REQUIRED`。切换入口在首页「个人信息」弹窗的「当前项目」一行：收起时显示项目名称，点击后弹出 `t-picker` 滚轮选择器（默认定位到当前项目，取消不改动、确认才切换）。项目被停用或删除时，请求会自动清掉失效项目、重新解析后再重试一次。

| 层 | 位置 | 约定 |
| --- | --- | --- |
| 项目状态 | `utils/project.js` | 当前项目 id 与项目对象缓存在本机 storage；项目列表一次会话只拉一次，拉取失败不阻塞业务（后端有默认项目兜底）；停用项目不展示、不能被选中 |
| 查询参数 | `utils/request.js` | 申购请求带 `?project_id=`（每次重试都重新读取）；收到 `PROJECT_DISABLED` / `PROJECT_NOT_FOUND` 时清掉本地项目、重新解析后重试一次 |
| 切换入口 | `pages/profile` 个人信息页 | 单行触发器打开 `t-picker` + `t-picker-item`：选项用组件约定的 `{ label, value }`（`value` 即项目 id），`value` 属性传 `[当前项目 id]` 以定位当前项；取消 / 确认按钮文案取自 `utils/i18n.js`（不沿用组件库的 zh_CN 词典）；确认后整页重启回首页（`wx.reLaunch`） |

## GitHub Actions 自动上传

推送 `miniprogram/` 下的改动到 `main` 分支后，工作流“自动上传微信小程序代码”会检查并上传开发版本，也可以在 GitHub Actions 页面手动运行。版本号统一使用北京时间日期，例如 `v2026.07.26`；上传备注（版本描述）使用触发本次构建的提交标题，例如 `feat: 小程序详情页字段支持长按选中复制 (#390)`，因此合并时的 PR 标题会直接显示在微信公众平台的开发版本里。

请在仓库的 `Settings → Secrets and variables → Actions` 中添加：

- `WECHAT_MINIPROGRAM_APPID`：正式小程序 AppID。
- `WECHAT_MINIPROGRAM_PRIVATE_KEY`：微信公众平台“小程序代码上传”中生成的上传私钥完整内容。
- `WECHAT_MINIPROGRAM_APPID_2`：可选，第二个小程序 AppID（与下一项成对配置时才会上传到第二个小程序）。
- `WECHAT_MINIPROGRAM_PRIVATE_KEY_2`：可选，第二个小程序的上传私钥完整内容。
- `MINIPROGRAM_API_BASE_URL`：后端接口域名，形如 `https://<域名>`（不要带 `/api/v1`，代码会追加）。工作流用它生成 `config/index.js`，不写进仓库。

工作流会先完成一次依赖安装、接口域名配置生成和代码检查，再依次上传到已配置的小程序。运行时，小程序
会通过 `wx.getAccountInfoSync()` 上报自身 AppID，后端据此选择对应 AppSecret；不要把 AppSecret
或上传私钥写入小程序代码。

如果微信公众平台启用了上传 IP 白名单，GitHub 托管运行器的动态出口 IP 可能导致上传失败。此时需要关闭上传 IP 白名单，或改用具有固定出口 IP 的自托管运行器。

## 小程序码内容

网页端通过微信 `getUnlimitedQRCode` 接口生成物资小程序码，`scene` 使用物资 UUID 的 32 位无连字符形式。扫码进入后会自动载入对应物资；小程序内扫码同样兼容该小程序码。
