# Motion 开发交接 · 2026-12-25

**下次从用户手动验收与剪辑交付补齐接手。** 分支为 `master`，最后功能提交是 `609dcf2`。静态预览实测与按需 MP4 预览均已完成并通过自动化验证，`bin/motion-candidate.exe` 已用最新代码重建，等待用户统一验收。

## 现场与版本

| 对象 | 交接状态 |
| --- | --- |
| 正式服务 | 其他 Agent 仍在通过本机 `http://127.0.0.1:19428/mcp` 制作素材（进程 `motion-gen`）。开发期间未动其服务与数据。 |
| 共享工作区 | **另一 Agent 正在并发重构仓库**：`studio/` 全目录已暂存删除，`.gitignore` 新增 `/studio`，`studio/packs/`、`studio/.acl-recovery/` 为其工作现场。本次开发全部改在 Go 侧，提交用 `git commit --only <文件>` 避开其暂存内容。恢复开发时同样按文件暂存。 |
| 桌面候选版 | `bin/motion-candidate.exe`（2026-12-25 09:33 构建）包含截至 `609dcf2` 的全部功能：静态预览、拼图、修复、MP4 预览。 |
| 隔离环境 | `.verify/workspace-dev/` 有独立构建、测试数据与脚本（`stills-smoke.py`、`preview-video-smoke.py` 可重复验收）。`candidate-src` 是 HEAD 全量归档加未跟踪的 `frontend/node_modules` 与 `studio/local-fonts`。 |

## 本轮完成

| 事项 | 提交 |
| --- | --- |
| 按需 MP4 预览 `preview_motion_video`：异步任务、同键复用缓存、并发去重、失败重提、512 MiB LRU 清理（只删 `cache/previews-v1` 下 mp4，不碰成品） | `07cd355` |
| 修复静态图编码丢帧：Chrome 会把全不透明帧存成 RGB PNG，混合序列令 ffmpeg 滤镜图重协商并丢弃 `select` 帧（退出码仍 0、输出 0 字节）；Go 的 png 编码器又会把不透明 NRGBA 降级回 RGB，故最终改为写入固定 rgba 的 rawvideo 流 | `4625712`、`609dcf2` |
| 静态预览实测：三款样例横竖共 6 组封面拼图、尺寸透明像素、MCP/HTTP 图像一致、参数变体、缓存 mtime 复用、全程无 MP4，全部断言通过 | — |
| MP4 预览 E2E：渲染入 `cache/previews-v1`、重复请求复用同文件、变体新建任务、无泄漏到输出目录 | — |

## 下次任务

1. **用户手动验收桌面端。** 用 `bin/motion-candidate.exe`（19428 端口会与素材 Agent 的 `motion-gen` 冲突：先停其一或错峰）。重点：网格封面/悬停、详情页、MP4 预览在桌面生成记录中的展示（origin `preview`）。
2. **补齐剪辑交付。** 按完整规划核对外部图片输入、时长策略、转场推荐切点与安全帧区间、详情页暂停与重播，以及环境缺项时的手动安装引导。
3. **素材继续由其他 Agent 生产**，注意其 studio 重构落地后与本仓库目录结构的对齐。

完整设计与验收项见[本地动效素材管理器与 HTTP MCP](<.agents/specs/本地动效素材管理器与 HTTP MCP.md>)。本机开发约定见[项目规范](.agents/rules/development.md)和 [Wails 3 技能](.agents/skills/wails3/SKILL.md)。常用命令、字体配置和 MCP 参数示例见 [README](README.md)。

## 本轮验证过的命令

```powershell
go test ./...          # 全部通过
python .verify/workspace-dev/stills-smoke.py         # 需沙箱外运行（Chrome/HyperFrames 子进程）
python .verify/workspace-dev/preview-video-smoke.py  # 需沙箱外运行
```

注意：沙箱内运行冒烟脚本会导致 HyperFrames/Chrome 子进程文件权限被拒、渲染中断。测试副本 `.verify/workspace-dev/mcp.go` 与最新实现仅差监听地址 `127.0.0.1:0`。
