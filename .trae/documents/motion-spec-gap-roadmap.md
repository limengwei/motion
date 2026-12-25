# Motion 规格差距与后续开发计划

依据 [.agents/specs/本地动效素材管理器与 HTTP MCP.md](../../.agents/specs/本地动效素材管理器与%20HTTP%20MCP.md) 对照现状，规划剩余功能缺口。分支 `master`，基线提交 `90cfd38`。

## Summary

规格中剪辑交付主链（MCP 工具链、渲染队列、批量、恢复、回收站删除、预览体系、时长策略、透明矩阵、安装引导）已全部实现。剩余 6 组缺口按价值/成本排 6 批交付：收藏 → 托盘体验（开机自启 + 退出提示）→ 环境检测增强（doctor/试渲染/WebView2）→ 素材根目录直接索引 → 桌面元数据编辑写回 → 语义预留 + 批量验收工具。

## Current State Analysis

已验证实现（不重做）：

| 规格条目 | 证据 |
| --- | --- |
| 意外退出恢复：publishing 成品指纹核对补记 / running 中断重排 / attempts 上限 | [queue.go:346-387](../../queue.go) `recoverQueue` |
| 失败自动重试（共 3 次尝试） | [queue.go:452-454](../../queue.go) `finish` |
| 生成记录回收站删除（trash.Move + 指纹身份校验 + 失败保留提示） | [history.go:114-162](../../history.go) `deleteHistory` |
| 批量公共参数/整批校验/单项重试取消 | [queue.go:66-112](../../queue.go) `inherit`、mcp.go 工具注册 |
| 时长策略 + v1 包声明（本日交付） | `0b47fee`、`d577364` |
| 环境检测基础版（Environment + 安装引导） | [1510396](../../HANDOFF.md)、App.vue `installGuide` |

缺口（全部无代码痕迹，已 Grep 验证）：收藏、元数据编辑写回、根目录直接索引、语义预留、doctor --json、试渲染、WebView2 前置检测、开机自启、退出时任务提示。

关键现状锚点：
- 设置存储模式：单行表（[queue_settings.go:14-24](../../queue_settings.go) `queue_settings(id=1)`），新增设置沿用此模式
- 包持有：`s.packs map[string]installedPack`（[pack_library.go:109-114](../../pack_library.go)），仅注册复制来源
- MCP 搜索入参：[mcp.go:15-21](../../mcp.go) `SearchInput{Orientation,Query,Category,Tag,Transparent}`
- 托盘退出：[main.go:77](../../main.go) 菜单直接 `stop()`，无任务提示
- 桌面轮询刷新：App.vue `reloadLibrary`（4s 定时 + focus）

## Proposed Changes

### Batch 1 · 收藏（首批，独立小闭环）

| 文件 | 改动 |
| --- | --- |
| library.go | `openStudio` 建表 `favorites(template_id TEXT PRIMARY KEY, added_at TEXT NOT NULL)`；`Search` 结果并入收藏态；新增 `ToggleFavorite(id string) error`、`FavoriteIDs() map[string]bool`（wails service 方法） |
| mcp.go | `SearchInput` 加 `Favorite *bool json:"favorite,omitempty"`；`searchMCP` 过滤；`search_motion` 描述补「favorite 可筛选收藏」 |
| models（Template/SearchResult） | 加 `favorite bool json:"favorite"`（SearchResult 输出给 MCP；Template 给桌面） |
| App.vue | 网格卡片与详情页星标按钮（调 ToggleFavorite 后局部翻转）；工具栏「只看收藏」过滤开关（前端过滤 `item.favorite`） |
| 测试 | favorites 表建表幂等、Toggle/Search 过滤、MCP 入参过滤 |

决策：收藏按模板 ID 稳定标识（包更新审批换 revision 后收藏不丢，展示当前 active 版）；索引重建不影响（独立个人数据表，符合规格 L118）。

### Batch 2 · 托盘体验（开机自启 + 退出提示）

| 文件 | 改动 |
| --- | --- |
| main.go | 托盘「退出」先查运行任务（新增 `s.RunningCount()`：`len(s.active)` + queued 计数，复用 [queue_settings.go:26-32](../../queue_settings.go) 查询）；>0 时 `Dialogs.MessageDialog` 三选：等待完成（跳转生成记录页并放弃退出）/ 仍要退出（stop，运行中任务走既有恢复路径）/ 取消；无任务直接退出 |
| autostart.go（新） | Windows：`golang.org/x/sys/windows/registry` 写 `HKCU\...\CurrentVersion\Run` 键 `Motion = <exe 路径>`；`AutostartEnabled() / SetAutostart(bool)`；exe 路径用 `os.Executable()` |
| settings | 单行表 `app_settings(id=1, autostart INTEGER NOT NULL DEFAULT 0)` 沿用 queue_settings 模式（注册表为权威，DB 值仅镜像供 UI 显示） |
| App.vue | 运行设置页「开机自启」开关（wails 调 SetAutostart） |
| 测试 | SetAutostart 注册表读写（测试用独立键名注入）、退出分支纯逻辑（RunningCount） |

决策：自启用注册表 Run 键（Wails3 无内置 autostart API）；非 Windows 平台编译存根返回「当前系统不支持」。

### Batch 3 · 环境检测增强（doctor / 试渲染 / WebView2）

| 文件 | 改动 |
| --- | --- |
| environment.go（或现有 Environment 所在文件） | CLI 可用时执行 `hyperframes doctor --json`（超时 10s），解析浏览器/ffmpeg/ffprobe 字段并入 `checks`；CLI 缺失时沿用现状 PATH 探测 |
| 桌面「试渲染」 | 运行设置页按钮：提交 1s 内置样例渲染任务（走现有队列，origin `probe`），显示状态与成品路径；复用 Submit 全链路（顺带验证队列健康） |
| main.go | Windows 下创建窗口前检测 WebView2：注册表 `HKLM\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9FC1F64}` 的 pvda 值；缺失时 `windows.MessageBoxW` 原生弹窗（无 WebView2 时 wails 对话框不可用）引导安装后退出 |
| 测试 | doctor JSON 解析（样本固定串）、WebView2 检测函数（注入注册表路径） |

决策：试渲染不新建渲染路径，用 origin 标记便于生成记录识别；doctor 结果只补充 checks 展示，不阻塞渲染入队（入队校验已有 CLI 存在检查 [queue.go:140](../../queue.go)）。

### Batch 4 · 素材根目录直接索引

| 文件 | 改动 |
| --- | --- |
| settings | `app_settings` 加列 `scan_root TEXT NOT NULL DEFAULT ''`；运行设置页目录选择（Dialogs.OpenFile CanChooseDirectories）+「立即扫描」按钮 |
| pack_library.go | `installedPack` 加 `source string`（`registered`/`scanned`）与 `origin string`（扫描源目录）；新增 `scanRoot(ctx)`：遍历根目录一级子目录，`pack.Load` 校验通过后直接登记（`s.packs`）并落 `scanned_packs(id, directory, fingerprint)` 表；目录指纹变化时重载 manifest；同 ID 与注册库冲突时注册库优先并记录跳过 |
| loadPacks/openStudio | 启动时先 loadPacks（注册库）再 scanRoot（扫描包），共用现有校验与 `s.packs` 容器；渲染走既有 `snapshotPack` 快照（扫描包同样快照隔离，spec L82「隔离每次任务」） |
| MCP/桌面 | 无需新工具：search/manifest/get_source 自动覆盖（resolve 的 `installed()` 已统一入口）；扫描包不参与更新审批（跟随磁盘内容，重载即生效） |
| 测试 | 扫描登记/去重（同 ID 注册优先）/指纹变化重载/移除目录后消失/坏目录跳过不中断 |

决策：扫描深度为一级子目录（包目录即根的直接子目录，与 packs/ 结构一致）；扫描包的更新不进审批流（spec 审批仅约束「写入库内」，扫描模式本就不写入）；删除扫描目录只影响索引不删任何文件。

### Batch 5 · 桌面元数据编辑写回

| 文件 | 改动 |
| --- | --- |
| library.go | 新增 `UpdateTemplateMeta(id string, name, description, category string, tags []string) error`：仅对 v1 注册包（内置样例与扫描包不支持，返回明确错误）；校验（名称/描述非空、分类八枚举、标签非空唯一）后改写 `versionDir` 下 motion.json 对应字段，重算目录指纹并同步 `s.packs` 与 DB 登记 |
| 版本语义 | 元数据变更重算 revision（内容哈希变化）；不触发审批（用户桌面直改是 spec L116 明确授权路径） |
| App.vue | 详情页「编辑信息」折叠区：名称/描述/分类下拉/标签输入（逗号分隔）；保存后刷新条目 |
| 测试 | 校验拒绝项、写回后 manifest 重载、revision 变化、GetManifest 反映新值 |

### Batch 6 · 语义预留 + 批量验收工具

| 文件 | 改动 |
| --- | --- |
| mcp.go | `SearchInput` 加 `Semantic string json:"semantic,omitempty"`；工具描述注明「预留：当前退化为与 query 相同的关键词匹配，语义检索待后续接入」（spec L21 首版只预留不部署） |
| cmd/motionaccept（新） | 批量验收 CLI：`motionaccept -root <数据目录> [-resolution 1080p]`，headless 起 Studio 遍历全部模板 × 两画幅提交渲染，校验输出尺寸/时长/存在性，输出汇总表；320 组合验收（spec L66）由它承载 |
| 测试 | 语义参数透传；motionaccept 的校验断言单元（不跑真渲染） |

决策：验收工具为 Go 命令（无 Python 依赖，复用 openStudio/stage/render 既有函数）；默认 1080p，`-resolution 4k` 支持 4K 重点项。

## Assumptions & Decisions

1. 六批顺序交付，每批独立提交（沿用「按改动分别提交」惯例）；Batch 1-3 无相互依赖，可按用户要求调整顺序。
2. 收藏/设置类个人数据全部入 SQLite（重建索引保留，spec L118）；注册表仅存自启权威值。
3. 直接索引与复制入库两种来源并存，注册库为权威（去重冲突时优先）；spec L33（直接索引）与 L120（统一复制入库）由此统一为双模式。
4. 元数据编辑仅开放给 v1 注册包；内置样例数据（templates.json）与扫描包只读（扫描包改磁盘文件即生效）。
5. 语义检索首版仅入参预留，行为=关键词匹配，不引入向量依赖。
6. 160 款补齐与逐款视觉验收是素材 Agent 范畴，本计划仅提供 motionaccept 工具承载组合级验收。
7. 每批交付前 `go test -count=1 . ./studio` + `npm run build --prefix frontend` 全绿；涉及桌面交互的批次由用户在桌面端验收。

## Verification steps

按批次：

1. **收藏**：单测（建表/开关/过滤）+ 桌面：星标后「只看收藏」过滤生效，MCP `search_motion {"favorite":true}` 只返回收藏项；删除重建索引（模拟：改 DB 索引表）收藏仍在。
2. **托盘**：注册表键写入/移除真实生效（reg query 核对）；任务运行中点退出出现三选提示，「等待完成」不退出；重启后 autostart 生效。
3. **环境**：卸载 PATH 中 hyperframes 时 checks 退化为现状；可用时 doctor 字段合并展示；试渲染产出 1s MP4 且生成记录 origin=probe；（可选）改名 WebView2 注册表键验证原生弹窗。
4. **索引**：临时目录放 2 个合法包 + 1 个坏包 → 扫描登记 2 个、跳过坏包；与已注册同 ID 的包不覆盖；改包内 motion.json 后重扫 manifest 更新；删目录后条目消失；渲染扫描包走快照不污染原目录。
5. **元数据**：改名称/标签后 motion.json 文件内容与 GetManifest 输出一致；revision 前后不同；内置样例请求编辑返回明确错误；非法分类被拒。
6. **语义/验收**：`search_motion {"semantic":"销量"}` 等价 query 行为；`motionaccept` 对内置 3 样例 ×2 画幅全绿，人为破坏一个包时报告失败项。
