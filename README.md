<p align="center"><img src="build/appicon.png" width="96" height="96" alt="Motion 图标"></p>

# Motion

Motion 是面向个人视频剪辑的本地动效素材库。桌面端用于查找、预览和调参，计划内置的 HTTP MCP 服务让 AI Agent 可以获取可编辑的模板，或提交渲染任务，拿到可直接导入剪辑工程的视频。

## 开发进度

当前仓库包含 Wails 3 桌面骨架、Vue 3 前端、应用图标、HyperFrames 模板草稿和八类动效的选题清单。清单中的 160 个条目是制作目标。首批验证使用数字滚动、人物介绍条和覆盖式转场。

## 本地开发

开发环境使用 Go 1.26、Wails CLI 3.1、Node.js 22.19 或更高版本及 npm。Windows 桌面端需要 WebView2 Runtime。在仓库根目录运行以下命令。

~~~powershell
npm ci --prefix frontend
wails3 dev
~~~

使用 `wails3 build` 构建当前平台的应用。构建任务位于 `Taskfile.yml` 和 `build/`。

## 设计范围

- 素材包括文字、数据、标注、转场、背景、UI、包装和图形，每类规划 20 款，适配横屏和竖屏。
- 每款模板独立存放源码、元数据和资源。SQLite 用于检索、收藏和任务记录。
- 渲染引擎使用 HyperFrames，计划支持 WebM、MOV 和 MP4，默认 1080p、30 fps。
- MCP 仅监听本机，支持查询素材、获取源码和异步渲染。单次渲染参数仅对该任务生效。
- 设置页规划提供环境检测和手动安装引导。渲染依赖包括 HyperFrames CLI、兼容的 Chromium、FFmpeg 和 FFprobe。

## 项目目录

| 路径 | 用途 |
| --- | --- |
| `main.go` | 桌面应用入口 |
| `frontend/` | Vue 与 TypeScript 界面 |
| `studio/` | 动效清单与模板开发 |
| `build/appicon.png` | 1024 × 1024 应用图标源文件 |
