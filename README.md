<p align="center"><img src="build/appicon.png" width="96" height="96" alt="Motion 图标"></p>

# Motion

Motion 是面向个人视频剪辑的本地动效素材库。桌面端用于查找、预览和调参，内置的 HTTP MCP 服务让 AI Agent 可以获取可编辑的模板，或提交渲染任务，拿到可直接导入剪辑工程的视频。

## 开发进度

内置的 3 款开发样例为数字滚动、人物介绍条和双扇门转场。支持横竖屏预览、获取独立源码副本，以及单项和批量异步渲染。[首批制作清单](studio/CATALOG.md) 列出八类 160 款。开发阶段仅制作验证功能所需的样例，其余 157 款由素材制作 Agent 分批完成。

## 素材制作

给素材制作 Agent 派发任务时，从[制作清单](studio/CATALOG.md)选编号，再复制[素材包 v1 规范中的任务单](studio/AUTHORING.md)。其中包含目录格式、字段说明、可运行样例和独立试渲染命令。

制作 Agent 调用 `register_motion` 时传 `{"directory":"D:/workspace/go/src/motion/studio/packs/text.line-mask"}`。首次入库即可检索和渲染，桌面素材库自动刷新。新内容使用 `propose_motion_update` 提交到「更新审批」。剪辑 Agent 通过 `get_motion_manifest` 查看素材参数，渲染时将覆盖值放入 `params`。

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


## 本机渲染与 MCP

在启动 Motion 前准备 Node.js、Chrome、FFmpeg、FFprobe 和 HyperFrames CLI（已验证 0.10.69）。从仓库的 `bin/motion.exe` 启动时会自动识别项目根目录和 `.verify/` 中的本地 npm 安装。全局安装可运行 `npm install --global hyperframes@0.10.69`。使用其他位置时，可将 `MOTION_HYPERFRAMES_CLI` 指向该安装目录的 `hyperframes/bin/hyperframes.mjs`。可用 `HYPERFRAMES_BROWSER_PATH` 指定已有 Chrome 可执行文件。

桌面应用启动后，客户端通过 Streamable HTTP 连接 `http://127.0.0.1:19428/mcp`。也可用 `motion.exe -headless` 仅启动服务。

点击左下角的 MCP 状态打开服务详情。可复制本机地址、Codex 的 TOML 配置或 Claude Code 的 JSON 配置。工具列表通过 `tools/list` 读取，支持按工具名和描述搜索。点击「重新检测」可刷新列表。

| 工具 | 用途 |
| --- | --- |
| get_motion_authoring_spec | 获取制作规范、Schema 和参考元数据 |
| register_motion | 从本机绝对路径校验并复制 v1 素材包，返回模板 ID、版本和状态 |
| propose_motion_update | 为已有 ID 提交更新，由用户在桌面审批 |
| get_motion_manifest | 获取已入库 v1 素材的完整元数据和参数定义 |
| get_motion_presets | 按名称查询模板自带的风格预设及参数覆盖值 |
| search_motion | 按关键词、分类、标签或透明度查找素材，按指定画幅返回已就绪的封面和拼图路径 |
| preview_motion | 按需返回 WebP 图片，可选默认风格、内置预设或临时参数 |
| preview_motion_video | 按需生成或复用 MP4 动态预览，返回任务 ID 供 get_render_task 查询 |
| get_motion_source | 生成可编辑的本地工作副本，返回 directory 和 workspaceId |
| render_workspace | 保存工作副本当前内容并提交渲染，返回任务 ID |
| render_motion | 提交单项渲染，返回任务 ID |
| get_render_task | 根据任务 ID 获取状态、错误或成品绝对路径 |
| get_render_queue | 获取全局并发上限、已占用名额和排队任务数 |
| render_batch | 合并公共参数与单项覆盖值，整批校验通过后异步入队 |
| get_render_batch | 根据批次 ID 查询状态计数，按提交顺序返回任务和成品路径 |
| cancel_render_batch | 取消批次内排队和渲染中的任务 |
| cancel_render_task | 按任务 ID 取消排队或渲染中的任务 |
| retry_render_task | 手动重新提交失败任务 |

示例输入为 `{"id":"data.counter","value":9999,"format":"webm","orientation":"landscape"}`。任务记录与输出默认位于用户配置目录下的 Motion 文件夹，启动参数 `-data` 可指定目录。

### 转场推荐切点

转场模板按总时长比例声明完全遮挡区间与推荐切点（内置双扇门转场为 0.43–0.57，推荐 0.5；v1 素材包见 `get_motion_manifest` 返回的 `cut`）。渲染任务按实际时长和帧率换算，`get_render_task`、`get_render_batch` 及提交结果对转场任务附带 `cut` 字段：`atFrame`/`atSecond` 为推荐切换帧号（第 0 帧起算，秒数等于帧号除以帧率），`fromFrame`/`toFrame` 为连续完全遮挡的帧区间（含首尾帧），`covered` 为 false 表示该时长和帧率下没有完全遮挡帧，请勿依赖切点。修改过源码的工作副本渲染不带切点。

### 使用素材包内的风格预设

对于 v1 素材包，可以先调用 `get_motion_presets({"id":"<模板 ID>"})` 选择作者提供的预设，再在获取源码或提交渲染时传入 `preset` 名称。例如 `{"id":"<模板 ID>","preset":"warm","params":{"text":"年度增长"}}`。批量渲染可在 `defaults.preset` 指定公共预设，单项传 `"preset":""` 可恢复模板默认风格。桌面详情页支持切换预设和恢复默认参数。

### 修改源码后交回 MCP 渲染

1. 调用 `get_motion_source`，例如 `{"id":"data.counter","orientation":"portrait","duration":2}`。保存返回的 `workspaceId`，在 `directory` 下修改 HTML、脚本或本地资源。
2. 保存文件后调用 `render_workspace`，例如 `{"workspaceId":"<返回的 ID>","format":"mov","fps":30}`。可选的 `outputDir` 为本机已有可写目录的绝对路径。格式、帧率和输出目录默认沿用获取副本时的设置，画幅、内容和时长由编辑后的工程决定。
3. 使用返回的任务 ID 调用 `get_render_task`。每次提交都有独立快照；返回任务 ID 后继续编辑或移走副本，已提交的任务与重试仍使用原快照。旧版本导出的目录仍可独立渲染；通过 MCP 交回时，请先获取带 ID 的副本并复制所需编辑。

`render_batch` 示例使用一个公共输出格式，第二项单独指定竖屏。

~~~json
{
  "defaults": { "format": "mov", "fps": 30 },
  "tasks": [
    { "id": "data.counter", "value": 9999 },
    { "id": "transition.shutters", "orientation": "portrait" }
  ]
}
~~~

使用返回的批次 `id` 调用 `get_render_batch`。桌面和 MCP 任务按提交顺序获取渲染名额，默认同时运行 1 个任务。可在「运行设置 → 渲染队列」更改并发上限，保存后立即生效，重启后保留。调低上限时，正在渲染的任务继续执行，名额腾出后再启动下一项。

### 外部图片输入

渲染任务可传入本机绝对路径的 PNG、JPEG 或 WebP 图片，例如 `{"id":"packaging.lower-third","image":"D:/photos/avatar.png"}`；v1 素材包的图片参数通过 `params` 传入，如 `{"params":{"avatar":"D:/photos/avatar.png"}}`。提交时会校验路径存在，渲染前图片被复制进任务源码副本的 `inputs/` 目录并改写为相对引用，因此渲染期间原文件可被移动，工作副本快照也保持自包含。

### 透明格式

透明素材建议使用 MOV（ProRes 4444，带 alpha）导出，已实测保留真实透明通道。部分 Windows 的 ffmpeg/libvpx-vp9 构建无法输出 VP9 alpha 数据，WebM 会被拍平为不透明；此时任务详情会附带警示，建议改用 MOV。MP4 本身不含透明通道，适合全屏背景。4K 与竖屏输出尺寸和时长均按请求精确渲染。

### 时长策略

内置样例支持按任务覆盖时长节奏：`durationPolicy` 可选 `scale`（默认，等比伸缩）、`fixed`（保持原生节奏，动画结束后定格）、`loop`（原生节奏循环填充）和 `hold`（入场退场保持原生节奏，停留段伸缩至总时长）。`hold` 也可通过 `segments` 显式指定 `{"enter":0.5,"hold":3,"exit":1}` 三段时长，三段之和必须等于总时长，入队前校验。示例：`{"id":"transition.shutters","duration":4.5,"durationPolicy":"hold","format":"mp4"}`。批量任务可在 `defaults` 中统一指定。非默认策略会改变进度与时间的映射，转场任务此时不附带推荐切点。v1 素材包的时长策略声明待素材规范扩展后支持，当前对包请求策略会返回字段错误。

渲染失败后最多自动重试两次。应用重启时恢复未完成的队列。指定 `outputDir` 时请使用已有可写目录的绝对路径。

## 桌面预览与导出

启动应用、注册素材或批准更新后，后台为每款素材准备横竖两套静态图。素材包可自带封面和拼图，缺图由 HyperFrames 截取关键帧生成。网格默认加载封面，悬停播放 HTML。搜索可传 `orientation`（默认 `landscape`），结果中的 `coverPath` 和 `sheetPath` 为已就绪图片的本机绝对路径。首次生成期间仍可搜索素材。

Agent 可调用 `preview_motion({"id":"data.counter","orientation":"portrait","kind":"sheet"})`，直接读取 MCP 图片。选择 `cover` 返回单帧。传入 `preset` 或参数覆盖值可以查看本次剪辑的实际效果。相同版本、画幅和参数复用静态预览缓存。

需要动态画面时调用 `preview_motion_video({"id":"data.counter"})`，按需生成 1080p、30 fps 的 MP4 预览并返回任务 ID，用 `get_render_task` 获取成品路径。相同版本、画幅和参数直接复用缓存文件，任务与渲染队列共用并发额度。预览存放在数据目录的 `cache/previews-v1/`，超过 512 MiB 时从最旧文件开始清理，仅影响预览缓存，不涉及任何导出成品。

素材列表只加载可视区域内的卡片预览。横屏和竖屏分别优先显示对应的 WebP 封面，缺少封面或图片加载失败时显示素材预设的静态帧。悬停播放动效，移开后恢复封面。

单击卡片直接进入独立详情页。单击星标只切换收藏状态。返回素材库时保留筛选条件、滚动位置和刚查看的卡片。网格与详情页共用横竖屏和预览底色设置。深色、浅色和棋盘格仅用于预览。

左侧可播放、暂停、重播或拖动进度条检查画面。松开后恢复拖动前的播放状态。预览跟随导出时长与素材支持的时长策略。例如把 3 秒动效导出为 6 秒，拖到第 4 秒时，等比拉伸显示原素材第 2 秒，循环填充显示第二轮的第 1 秒。

右侧「素材参数」与「导出设置」可分别折叠。配置区独立滚动，底部固定「获取源码」和「渲染导出」。两项操作共用格式、时长、分辨率与帧率设置。支持 1080p 和 4K，帧率须为 1 至 240 的整数，默认 1080p、30 fps。

## 生成记录

桌面侧栏的「生成记录」按提交顺序从新到旧列出桌面和 MCP 任务。可查看来源、提交时间、状态、错误和输出路径，打开成品所在目录、取消排队或渲染中的任务，以及重试失败任务。

删除记录默认保留成品。勾选「同时将成品移入回收站」并确认后，Motion 会检查该路径下的文件是否仍与渲染时记录的标识一致。文件被替换或回收失败时，记录会保留。早期版本创建的记录缺少来源、时间和文件标识，仍可查看和单独移除记录。删除记录后，对应任务 ID 从查询结果中移除。

## 中文字体

本地构建可以使用阿里巴巴普惠体 3.0。将下载包内原版的 `AlibabaPuHuiTi-3-55-Regular.woff2` 和 `AlibabaPuHuiTi-3-75-SemiBold.woff2` 放入 `studio/local-fonts/` 后重新构建。界面与模板预览共用字体文件，独立源码副本携带自己的字体资源。字体缺省时使用系统字体。

字体二进制仅用于本地构建，Git 忽略该目录。若对外分发包含字体的应用或源码包，请查阅下载版本的授权条款。[阿里巴巴字体官网](https://www.alibabafonts.com/)
