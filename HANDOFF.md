# Motion 开发交接 · 2026-12-25

**下次从用户手动验收接手。** 分支为 `master`，最后功能提交是 `f1ff189`。规划中的剪辑交付各项均已交付并经真实成片验证：静态预览、按需 MP4 预览、转场切点、外部图片输入、详情页暂停重播、环境安装引导、时长策略（MCP 与桌面均可用）、透明格式矩阵（WebM 拍平检测与警示、MOV ProRes 保真）。素材 Agent 的 studio 重构已完成（首批 157 个 v1 包三件套齐全，`motion-gen` 已退出、19428 端口空闲），studio 与 Go 侧的 git 界线已对齐（`7481dc1`、`448fdc7`），v1 素材包的时长策略声明已交付（`0b47fee`、`d577364`）。**规格差距六批已全部交付**（计划见 [.trae/documents/motion-spec-gap-roadmap.md](.trae/documents/motion-spec-gap-roadmap.md)）：收藏、开机自启与退出确认、环境检测增强（doctor/试渲染/WebView2 前置）、素材根目录直接索引、桌面元数据编辑写回、语义检索预留与 motionaccept 批量验收 CLI（`1a2b9f1`、`764f269`、`5b5877b`、`02c8be0`、`04e3e7c`、`f1ff189`）。`bin/motion-candidate.exe` 是 10:42 构建（不含今日全部提交，验收通过后需重建）。

## 现场与版本

| 对象 | 交接状态 |
| --- | --- |
| 正式服务 | 素材 Agent 的 `motion-gen`（`http://127.0.0.1:19428/mcp`）**已退出**，19428 端口空闲，桌面候选版可直接验收。开发期间未动其服务与数据；本会话仅短暂在临时目录起过隔离实例，已停止并清理。 |
| 共享工作区 | 素材 Agent 的 studio 重构**已完成**：`studio/packs/` 共 157 个 v1 包三件套齐全（最后一批 9:33–9:37 落盘），`.canary-round19.txt` 与 `.acl-recovery` 残留已清理。git 界线已对齐（`7481dc1`）：构建必需文件留库，`/studio/packs/`、catalog、local-fonts 被 ignore；素材 Agent 后续生产只动 git 外资产，无需再 `git commit --only`。注意：工作区 `.gitignore` 有一行他人未提交的 `/*.exe`。 |
| 桌面候选版 | `bin/motion-candidate.exe`（2026-12-25 10:42 构建）包含截至 `dada9c7` 的全部功能。 |
| 隔离环境 | `.verify/workspace-dev/` 及其冒烟脚本**已不存在**（本轮确认）。临时验证改用 `$env:TEMP` 下的隔离目录（motionpack 真实链路、独立数据目录），用完即清。 |

## 已交付功能

| 事项 | 提交 |
| --- | --- |
| 按需 MP4 预览 `preview_motion_video`：异步任务、同键复用缓存、并发去重、失败重提、512 MiB LRU 清理（只删 `cache/previews-v1` 下 mp4） | `07cd355` |
| 修复静态图编码丢帧：混合 RGB/RGBA PNG 令 ffmpeg 丢帧且输出 0 字节，改为固定 rgba rawvideo 流 | `4625712`、`609dcf2` |
| 转场推荐切点：内置转场在 library.go 声明，v1 包读取 `cut`；任务提交/查询按实际时长帧率返回 `cut`（帧号、秒数、含首尾帧的遮挡区间、无安全帧提示）；改过源码的工作副本不带切点 | `c91b7c1` |
| 外部图片输入：`image` 顶层参数（内置）与 `params` 绝对路径图片（v1 包）提交校验，渲染前复制进源码副本 `inputs/` 并改写为相对引用，快照自包含 | `a34b978` |
| 详情页暂停/播放/重播：内置与 v1 包预览页均由本机服务输出并注入 postMessage 控制器，详情页按钮控制 `window.__timelines.motion` | `ebdce02` |
| 运行设置安装引导：缺依赖时列出官方链接、可复制安装命令与环境变量提示，应用不自动安装 | `1510396` |
| 时长策略：`durationPolicy`（scale/fixed/loop/hold）与 `segments` 分段，入队校验（含分段求和）；内置样例在生成的页面里注入时间适配器按原生节奏/相位重排；四种策略均以真实 MP4 成片验证时长精确；非默认策略下转场不附带切点；桌面导出面板提供时长与策略选择，生成记录的来源含「预览」 | `fbc9154`、`c6d0e23` |
| 透明格式实测与警示：MOV ProRes 4444（yuva444p12le）真实保留透明；本机 Windows ffmpeg/libvpx-vp9 构建只写 ALPHA_MODE 标签不输出 alpha 数据，WebM 被拍平——渲染完成后抽样检测，透明丢失时任务详情附带改用 MOV 的警示；MP4 不透明无警示；4K/竖屏尺寸与时长精确 | `dada9c7` |
| studio git 界线对齐：恢复素材 Agent 暂存删除的 15 个构建必需文件，剥离 catalog/CATALOG.md 出库，ignore 收敛为素材产物（packs、catalog、local-fonts） | `7481dc1` |
| 内置切点与时间相位迁移：builtinCuts/builtinPhases 硬编码表迁入 templates.json 的 `cut`/`phases` 字段，模板数据自包含；phases 为编排元数据，注入页面参数时剔除 | `448fdc7` |
| v1 包时长策略声明：motion.json 可选 `durationPolicy` 对象（allowed 必填；default 可选；range 限定时长范围；allowed 含 hold 时 phases 必填），schema 与 AUTHORING 同步扩展；resolve 按声明校验（未声明包请求策略仍明确拒绝）；渲染页复用统一时长适配器（hold 重映射第一个顶层 tween 的约定已写入 AUTHORING）；search_motion/桌面 Template 暴露声明；页面参数剔除编排元数据 | `0b47fee` |
| 桌面导出面板对 v1 声明包显示策略下拉（按 allowed 过滤）与时长范围校验提示；wails 绑定随类型重新生成 | `d577364` |
| 收藏：SQLite favorites 表（按模板 ID 稳定标识，索引重建保留）、桌面星标与「只看收藏」过滤、search_motion `favorite` 结构化筛选 | `1a2b9f1` |
| 托盘体验：开机自启（HKCU Run 键，注册表为权威）+ 托盘退出确认（有运行/排队任务时三选：查看任务/仍要退出/取消，退出走既有恢复路径） | `764f269` |
| 环境检测增强：CLI 可用时调 `hyperframes doctor --json` 补充版本详情（5s 超时、不阻塞入队，ready() 改为直接探测）；设置页「短片试渲染」（1s 内置样例，origin=probe）；Windows 启动前 WebView2 注册表检测 + 原生消息框引导 | `5b5877b` |
| 素材根目录直接索引：运行设置页配置扫描根目录，一级子目录 pack.Load 校验后直接登记（不复制），指纹变化自动重载，注册库权威（同 ID 冲突注册优先、注册可接管扫描条目）；渲染/预览/封面按 packDirFor 分流，扫描包仅支持当前指纹版本 | `02c8be0` |
| 桌面元数据编辑写回：注册包名称/描述/分类/标签编辑，走版本发布路径（新指纹目录 + savePack），原版本保留历史；内置与扫描包明确拒绝；无变化不产生新版本 | `04e3e7c` |
| 语义检索预留：search_motion 新增 `semantic` 入参（当前退化为与 query 合并的多词 AND 匹配）；`cmd/motionaccept` 批量验收 CLI（headless 起服务 → 全模板×两画幅渲染 → ffprobe 校验尺寸时长 → 汇总退出码） | `f1ff189` |

## 下次任务

1. **用户手动验收桌面端（先重建候选版）。** 当前 exe 是 10:42 构建，需 `wails3 build` 重建以包含今日全部提交。重点：收藏星标与过滤、托盘退出确认、设置页试渲染/自启/扫描目录、素材元数据编辑、时长策略节奏观感、详情页暂停重播、切点与图片输入、安装引导。
2. **首批 157 个 v1 包尚未声明 durationPolicy**：素材 Agent 后续批次可按新规范声明；存量包如需策略支持由其作者补声明。
3. **批量组合验收**：跑 `go run ./cmd/motionaccept -root <数据目录> -bin <重建后的 exe>`（需 19428 端口空闲）覆盖全部模板×两画幅；规格 320 组合验收由它承载。

完整设计与验收项见[本地动效素材管理器与 HTTP MCP](<.agents/specs/本地动效素材管理器与 HTTP MCP.md>)。规格差距六批计划见[规格差距路线图](.trae/documents/motion-spec-gap-roadmap.md)。本机开发约定见[项目规范](.agents/rules/development.md)和 [Wails 3 技能](.agents/skills/wails3/SKILL.md)。常用命令、字体配置和 MCP 参数示例见 [README](README.md)。

## 本轮验证过的命令

```powershell
go test -count=1 . ./studio ./cmd/motionaccept  # 全部通过
npm run build --prefix frontend                 # vue-tsc + vite 通过（每批后 wails3 generate bindings -ts）
go vet ./cmd/motionaccept                       # 通过
# motionpack 真实链路：注入 durationPolicy 声明的参考包打包通过；-duration 31 被拒「duration 应在 [1,30] 秒内」
```

注意：`.verify/workspace-dev/` 隔离环境与冒烟脚本已不存在。真实成片的策略观感验收留给桌面端（用户已确认不走 headless 验证）。工作区另有他人未提交改动（`.gitignore` 的 `/*.exe`、`build/darwin/icons.icns`、`build/windows/icon.ico`），非本会话所改，未带入提交。
