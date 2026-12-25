# Motion 动效素材包 v1

每个清单编号交付一个可编辑、可离线渲染的 HyperFrames 源码目录。横屏、竖屏和风格变体共用一个模板 ID。制作从[首批清单](CATALOG.md)认领，字段由 [JSON Schema](motion.schema.json) 定义，可以复制[数字滚动参考包](examples/data.counter/)起步。

## 给制作 Agent 的任务单

~~~text
请制作 Motion 素材清单中的 T01「整行遮罩揭示」，模板 ID 为 text.line-mask。
先读 studio/AUTHORING.md、studio/motion.schema.json 和 studio/examples/data.counter/。
画面要求：标题整行从裁切遮罩中揭示，横竖屏均保留安全边距。文案与主题色可改。
只在 studio/packs/text.line-mask/ 内交付本项源码、本地资源和参数定义。
按本文命令校验并试渲染横、竖屏各一次，其中一次替换默认参数。
通过本机 HTTP MCP 调用 register_motion，提交目录绝对路径。
回复交付目录、注册状态、版本、可调参数，以及两次试渲染结果。
~~~

派发其他条目时替换编号、名称、ID 和画面要求。多个 Agent 可并行写各自目录。公共模板注册表、清单状态和桌面代码由集成人员统一维护。

## 文件结构

~~~text
studio/packs/text.line-mask/
  motion.json       元数据、默认参数、剪辑提示
  index.html        默认响应式入口，同时适配横竖屏
  motion.js         此款的动效逻辑
  landscape.html    可选，横屏专用布局
  portrait.html     可选，竖屏专用布局
  assets/           可选，本地图片、样式、字体等运行资源
  presets/          可选，随包风格预设，每个 JSON 是一组参数覆盖值
  preview/          可选，landscape/ 和 portrait/ 下分别存 cover.webp 和 sheet.webp
~~~

目录用稳定的英文 ID 命名。素材使用 UTF-8 文本和相对路径，所有运行资源可随包复制。图片输入用 PNG、JPEG 或 WebP，样图放在 `assets/`。通过 `./assets/...` 引用包内图片和附加脚本。制作阶段使用无声动画。GSAP 由打包工具从项目依赖复制。若需要指定字体，将可分发的字体和样式随包交付，或采用系统字体栈。

## 编号和元数据

| 清单分类 | 编号前缀 | 模板 ID 前缀 |
| --- | --- | --- |
| 文字 | T | text. |
| 数据 | D | data. |
| 标注 | A | annotation. |
| 转场 | TR | transition. |
| 背景 | BG | background. |
| UI | U | ui. |
| 包装 | P | packaging. |
| 图形 | G | shape. |

`schemaVersion` 为整数 1，`engine` 为 `hyperframes`。`catalogId` 取清单编号，`id` 与目录名相同。`name` 采用清单名称，`description` 用中文描述动作过程和使用场景，`tags` 填可检索的关键词。`duration` 为默认秒数，范围为大于 0 至 600。`transparent` 表示设计中保留透明区域，`loop` 表示默认时长下可无缝循环。

转场另填 `cut`，以总时长的比例表示可安全切换底层镜头的起点、推荐切点和终点。例如 `{"from":0.43,"at":0.5,"to":0.57}` 在 2 秒转场中对应 0.86 至 1.14 秒，推荐在 1 秒处切换。实际画面须与声明区间一致。

### 时长策略声明

可选的 `durationPolicy` 对象声明该包支持的时长调整方式与约束：

~~~json
"durationPolicy": {
  "default": "scale",
  "allowed": ["scale", "fixed", "hold"],
  "range": [1, 30],
  "phases": [0.2, 0.6, 0.2]
}
~~~

| 字段 | 说明 |
| --- | --- |
| `allowed` | 必填。渲染请求可用的策略集合：`scale` 等比拉伸（所有包的默认能力）、`fixed` 按原生节奏播放、`loop` 循环填充至请求时长、`hold` 按相位重排停留。 |
| `default` | 可选。请求方只传 `segments` 未指明策略时采用；须在 `allowed` 内。 |
| `range` | 可选。可请求的时长范围 `[最短, 最长]` 秒，须满足 0 < 最短 < 最长；缺省沿用全局上限 600。 |
| `phases` | `allowed` 含 `hold` 时必填。入场、停留、退场占原生时长的比例，各项均在 [0,1] 且和为 1。 |

未声明 `durationPolicy` 的包请求策略会被明确拒绝（仅调整时长仍可行，等同隐式 scale）。`fixed`、`loop` 与 `hold` 由系统在渲染页注入适配器实现，要求 `motion.js` 按上文约定注册 `window.__timelines.motion` 且时间线总长等于 `settings.duration`。注意 `hold` 适配器重映射时间线**第一个顶层 tween** 的进度曲线：多条错峰 tween 的编排请只声明 `scale`、`fixed` 或 `loop`，或将主动画收敛为单一驱动 tween 后再声明 `hold`。声明任何策略前，务必用 `render_motion` 实际渲染并核对时长与节奏。

## 参数与渲染入口

`parameters` 是以参数名为键的对象。每项填写 JSON Schema 的 `type`、中文 `title`、有效的 `default`，以及 `x-group`，取 `basic` 或 `advanced`。没有可调参数时填 `{}`。按语义补充 `minimum`、`maximum`、`enum`、`pattern` 或嵌套结构。数组用 `items`，对象用 `properties`、`required` 等键。完整可运行的参数示例见 [motion.json](examples/data.counter/motion.json)。

| 类型 | 作者需说清的约定 |
| --- | --- |
| 字幕、标题 | 文本提供可直接预览的默认值。对于定时字幕，词或句使用相对成片起点的秒数，例如 `{"text":"开始","start":0.2,"end":0.7}`，并说明缺省时间的分配方式。 |
| 数值、图表 | 标签、数值或序列使用结构化 JSON；在参数定义里写明单位、范围和数组元素结构。 |
| 标注、路径 | 说明坐标系；推荐归一化坐标，左上为 (0,0)，右下为 (1,1)。轨迹关键帧写明时间单位。 |
| UI 演示 | 为动作序列给出默认流程，列出支持的动作名、目标和时序。 |
| 图片、风格 | 图片参数存包内相对路径；颜色建议使用六位 HEX。预设仅覆盖配色、布局和动画等风格参数。 |

每个 HTML 入口均保留以下四个占位符。打包工具选择对应画幅的专用入口，缺省使用 `index.html`，在新的工作目录生成最终 HTML，并放入 GSAP、`motion.js` 和 `assets/`。

~~~html
<div id="scene" data-composition-id="motion" data-start="0"
     data-width="__W__" data-height="__H__" data-duration="__D__"></div>
<script src="./gsap.min.js"></script>
<script>const settings = __PARAMS__;</script>
<script src="./motion.js"></script>
~~~

`__PARAMS__` 放在 JavaScript **值**的位置，保留原样，不加引号。打包工具先读取各参数默认值，再覆盖本次传入的值，最后注入 `settings.duration`。文本写入 DOM 时使用 `textContent`。尺寸从根元素读取，布局同时覆盖 1920×1080、1080×1920 及对应的 4K 尺寸。格式、帧率、画幅与输出路径属于渲染任务。

`motion.js` 建立默认暂停的 GSAP 时间线并注册到 `window.__timelines.motion`。将时间线的总长设为 `settings.duration`。同一时间点应能重复定位到同一画面。用 `?poster=1` 定位代表帧，`?play=1` 为桌面预览循环播放。透明素材的页面和画布保留透明底色，棋盘格仅用于查看效果。

可随包提供 `preview/landscape/cover.webp`、`preview/landscape/sheet.webp` 以及 `portrait/` 下的同名文件。每张应能解码为静态 WebP，最大 12 MiB、16 兆像素。建议封面使用 640 × 360 或 360 × 640，拼图按时间先后从左到右排列为三列两行。入库后会自动补齐缺图。调整预设或参数时，系统从实际时间线重新取帧。

## 校验和试渲染

风格预设使用 `presets/<名称>.json`。文件内容是参数覆盖对象，例如参考包的 [warm.json](examples/data.counter/presets/warm.json)。为自定义文案、数据、图片等内容字段标注 `"x-role":"content"`，以便入库时检查预设。在没有角色标注时，`text`、`title`、`subtitle`、`value`、`image`、`data` 按内容字段处理。预设可覆盖样式、布局和动画字段。桌面与 MCP 均按「模板默认值 → 风格预设 → 批次公共参数 → 单项参数」的顺序合并。

在 Motion 仓库根目录运行。开发环境首次执行 `npm ci --prefix frontend` 准备共享 GSAP。以下命令以仓库中的 D01 参考包为例，制作时替换为认领目录。

~~~powershell
$pack = 'studio/examples/data.counter'
$landscape = go run ./cmd/motionpack -orientation landscape $pack
if ($LASTEXITCODE -ne 0) { throw '横屏素材包校验失败' }
hyperframes render "$landscape" --format mov --fps 30 --output "$landscape/sample.mov"

$params = Join-Path $landscape 'check-params.json'
[IO.File]::WriteAllText($params, '{"text":"年度增长","value":2026,"color":"#fd9562"}')
$portrait = go run ./cmd/motionpack -orientation portrait -duration 2 -params "$params" $pack
if ($LASTEXITCODE -ne 0) { throw '竖屏素材包校验失败' }
hyperframes render "$portrait" --format mov --fps 30 --output "$portrait/sample.mov"
ffprobe -v error -show_entries stream=width,height,pix_fmt:format=duration -of json "$portrait/sample.mov"
~~~

`motionpack` 成功时输出独立工作目录。它校验编号格式、目录名与分类、元数据、参数默认值、所有预设、覆盖值、切点顺序及所选入口的占位符。例如 `go run ./cmd/motionpack -preset warm studio/examples/data.counter` 使用参考包的暖色预设；可追加 `-params` 覆盖个别字段，所有选项放在素材包目录之前。试 4K 时加 `-resolution 4k`。每次试渲染使用新的目录。仓库使用的 HyperFrames CLI 版本和本地安装方法见[运行说明](../README.md#本机渲染与-mcp)。

交付前查看两份成片的起始、中间和结束画面，确认动作可见、长文案边界、图层位置及参数变化。透明叠加素材用 MOV 或 WebM 检查透明边缘，转场在安全区间内实际切一次底层镜头，循环背景拼接两个周期检查接缝。封面和拼图可随包提供，预览视频按需生成。交付摘要写明实测项目与结果。

## 通过 MCP 提交

Motion 运行后连接 `http://127.0.0.1:19428/mcp`。制作 Agent 可调用 `get_motion_authoring_spec({})` 读取本规范、Schema 和参考元数据。制作与试渲染完成后调用 `register_motion`，传本机可读的素材包目录绝对路径。

~~~json
{"directory":"D:/workspace/go/src/motion/studio/packs/text.line-mask"}
~~~

返回的 `id` 是模板 ID，`revision` 标识该版内容。首次入库返回 `registered`，原样重试返回 `already_registered`。Motion 将完整目录复制到应用数据目录；后续使用库内副本。首次入库即可通过 `search_motion` 搜索，在桌面预览、调参，或调用 `get_motion_manifest` 获取完整参数定义。

相同 ID 的新内容通过 `propose_motion_update` 提交，参数同上。返回 `pending_review` 后由用户在桌面「更新审批」批准或拒绝。审批前仍使用原版，已排队的渲染任务继续使用入队时的版本。作者的工作目录可以继续修改。

剪辑 Agent 调用 `render_motion` 或 `get_motion_source` 时，模板自定义参数放入 `params`。例如 `{"id":"text.line-mask","orientation":"portrait","format":"mov","params":{"text":"年度回顾"}}`。任务参数只应用于该次渲染。交付报告请列出模板 ID、版本、注册状态和实际试渲染结果。
