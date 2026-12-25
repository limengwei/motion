# Motion 开发交接 · 2026-12-25

**下次从用户手动验收与时长策略接手。** 分支为 `master`，最后功能提交是 `1510396`。静态预览、按需 MP4 预览、转场切点、外部图片输入、详情页暂停重播、环境安装引导均已完成，`bin/motion-candidate.exe` 已用最新代码重建（10:03），等待用户统一验收。剪辑交付仅剩时长策略。

## 现场与版本

| 对象 | 交接状态 |
| --- | --- |
| 正式服务 | 其他 Agent 仍在通过本机 `http://127.0.0.1:19428/mcp` 制作素材（进程 `motion-gen`）。开发期间未动其服务与数据。 |
| 共享工作区 | **另一 Agent 正在并发重构仓库**：`studio/` 全目录已暂存删除，`.gitignore` 新增 `/studio`，`studio/packs/`、`studio/.acl-recovery/` 为其工作现场。本轮全部改在 Go 与前端侧（内置转场切点声明在 library.go 的 `builtinCuts`；内置预览页由本机服务 `/preview/<id>/builtin/...` 动态输出，均避开 studio 冲突区），提交用 `git commit --only <文件>` 避开其暂存内容。 |
| 桌面候选版 | `bin/motion-candidate.exe`（2026-12-25 10:03 构建）包含截至 `1510396` 的全部功能。 |
| 隔离环境 | `.verify/workspace-dev/` 有独立构建与验收脚本（`stills-smoke.py`、`preview-video-smoke.py`、`cut-image-smoke.py`，均需沙箱外运行）。`candidate-src` 是 HEAD 全量归档加未跟踪的 `frontend/node_modules` 与 `studio/local-fonts`。 |

## 已交付功能

| 事项 | 提交 |
| --- | --- |
| 按需 MP4 预览 `preview_motion_video`：异步任务、同键复用缓存、并发去重、失败重提、512 MiB LRU 清理（只删 `cache/previews-v1` 下 mp4） | `07cd355` |
| 修复静态图编码丢帧：混合 RGB/RGBA PNG 令 ffmpeg 丢帧且输出 0 字节，改为固定 rgba rawvideo 流 | `4625712`、`609dcf2` |
| 转场推荐切点：内置转场在 library.go 声明，v1 包读取 `cut`；任务提交/查询按实际时长帧率返回 `cut`（帧号、秒数、含首尾帧的遮挡区间、无安全帧提示）；改过源码的工作副本不带切点 | `c91b7c1` |
| 外部图片输入：`image` 顶层参数（内置）与 `params` 绝对路径图片（v1 包）提交校验，渲染前复制进源码副本 `inputs/` 并改写为相对引用，快照自包含 | `a34b978` |
| 详情页暂停/播放/重播：内置与 v1 包预览页均由本机服务输出并注入 postMessage 控制器，详情页按钮控制 `window.__timelines.motion` | `ebdce02` |
| 运行设置安装引导：缺依赖时列出官方链接、可复制安装命令与环境变量提示，应用不自动安装 | `1510396` |

## 下次任务

1. **用户手动验收桌面端。** 用 `bin/motion-candidate.exe`（19428 端口会与素材 Agent 的 `motion-gen` 冲突：先停其一或错峰）。重点：网格封面/悬停、详情页暂停重播、MP4 预览、切点与图片输入的实际成片、安装引导。
2. **时长策略（剪辑交付最后一项）：** motion.json 声明默认策略、可用策略和时长范围；支持等比变速、调整停留、循环填充、固定时长与分段；入队前校验。需扩展 motion.json 规范——studio 正被另一 Agent 重构，先协调再动 `motion.schema.json`/AUTHORING。
3. **素材继续由其他 Agent 生产**，其 studio 重构落地后需对齐目录结构（`builtinCuts` 等数据届时可随模板迁移）。

完整设计与验收项见[本地动效素材管理器与 HTTP MCP](<.agents/specs/本地动效素材管理器与 HTTP MCP.md>)。本机开发约定见[项目规范](.agents/rules/development.md)和 [Wails 3 技能](.agents/skills/wails3/SKILL.md)。常用命令、字体配置和 MCP 参数示例见 [README](README.md)。

## 本轮验证过的命令

```powershell
go test ./...                                  # 全部通过
python .verify/workspace-dev/stills-smoke.py         # 沙箱外
python .verify/workspace-dev/preview-video-smoke.py  # 沙箱外
python .verify/workspace-dev/cut-image-smoke.py      # 沙箱外
```

注意：沙箱内运行冒烟脚本会导致 HyperFrames/Chrome 子进程文件权限被拒、渲染中断。测试副本 `.verify/workspace-dev/mcp.go` 与最新实现仅差监听地址 `127.0.0.1:0`；构建隔离测试程序时先从仓库根同步源文件再在 `candidate-src` 下 `go build -overlay`。
