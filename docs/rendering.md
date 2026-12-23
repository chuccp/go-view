# 渲染与 FrameScene

## 渲染流水线

```text
display frame
  → commit pending display state
  → layout if needed
  → update immutable SceneTree snapshot
  → publish FrameScene
  → renderer replay / encode / present
```

View 树只在 UI 线程访问。`FrameScene` 引用不可变 `SceneNode` 快照，可以交给
渲染线程；renderer 不读取 View 树或可变场景状态。

## FrameScene

`view.FrameScene` 包含：

- 逻辑尺寸和 DPI scale
- generation
- 结构帧/绘制帧类型
- partial 标志和 damage
- 根 SceneNode 快照

SceneNode 分成两层复用：

- 节点本地 draw commands。
- 子节点 composition。

布局或绘制变化使用 copy-on-write 生成新快照；干净节点在旧快照和新快照之间共享。
最新未消费的 scene 会替换旧 scene，避免 UI 被慢 renderer 阻塞。

## 平台实现

### Windows

```text
Win32 message loop
  → FrameScene
  → D3D11 persistent target
  → Direct2D replay
  → DXGI Present
```

- Windows 主窗口优先使用 D3D11 + Direct2D。
- 透明窗口使用 Direct2D DC Render Target 与 `UpdateLayeredWindow`。
- GDI 是 CPU fallback 和 transparent 以外场景的兼容路径。
- `GOUI_RENDERER=gpu` 强制 GPU；失败会报错，不静默伪装成功。
- `GOUI_RENDERER=cpu` 选择 GDI。

### macOS

```text
AppKit main thread
  → FrameScene
  → per-window SceneMailbox
  → Metal render goroutine
  → CAMetalLayer Present
```

- Metal 的 replay、纹理缓存、command encode 和 Present 不在 AppKit 主线程执行。
- `NSView` 和 `NSWindow` 操作仍在主线程。
- `CAMetalLayer` 的 geometry 必须在 NSView 挂载后持续同步，不能因尺寸相同跳过。
- CoreGraphics 路径使用 `NSGraphicsContext`，必须留在主线程。
- 透明窗口的单像素命中测试在 AppKit 主线程生成 alpha mask。

### Linux X11

当前使用软件 Canvas：

```text
X11 event loop → FrameScene → software Canvas → XImage
```

Linux 后端仍标注实验性。

## Canvas

`view.Canvas` 使用 DIP 坐标：

```go
type Canvas interface {
	Save()
	Restore()
	Translate(dx, dy float32)
	ClipRect(r Rect)
	DrawRect(r Rect, p Paint)
	DrawRoundRect(r Rect, radius float32, p Paint)
	DrawText(s string, x, y float32, p Paint)
	MeasureText(s string, p Paint) Size
	DrawImage(img *Image, r Rect, p Paint)
}
```

可选加速接口：

- `PathCanvas`
- `GradientCanvas`
- `PartialCanvas`
- `DirtyRectCanvas`
- `DirtyRegionCanvas`

不支持可选接口时，框架使用软件路径或完整绘制。

## Dirty Regions

View 失效会产生 damage：

```text
View bounds
  + elevation/shadow expansion
  → merge nearby regions
  → FrameScene partial/damage
```

Renderer 决定能否保留未更新区域。透明窗口通常重绘完整 alpha surface，避免旧像素
残留。

## Scene Cache

SceneTree 默认保留可复用 fragment，不再要求为每个稳定子树手工开启缓存。

```go
ctx.GetWindow().SetSceneCacheBudget(32 << 20)
stats := ctx.GetWindow().SceneCacheStats()
ctx.GetWindow().ClearSceneCaches()
```

缓存有预算和 LRU 淘汰。已经发布给 renderer 的旧 `FrameScene` 不会被清理，直到
renderer 完成消费。

## 文本

- Windows 使用 DirectWrite/Direct2D 和 CJK font fallback。
- macOS 使用 CoreText、CoreGraphics 和 Metal glyph cache。
- Headless 使用 pure Go OpenType/TrueType font rasterization。
- 缺字时可配置 fallback 字体。

Headless fallback：

```go
goview.NewHeadless(
	goview.WithFallbackFonts("/System/Library/Fonts/PingFang.ttc"),
)
```

## Path 与 SVG

```go
path := view.NewPath()
path.MoveTo(0, 0)
path.LineTo(80, 0)
path.LineTo(40, 60)
path.Close()
view.FillPath(canvas, path, view.Paint{Color: view.RGB(30, 120, 240)})
```

SVG：

```go
svg := view.MustParseSVG(data)
icon := view.NewIcon(ctx, svg)
```

Macro SVG 支持路径、矩形、圆、椭圆、组、线性渐变、`currentColor` 和常用
fill/stroke 样式。

## 性能诊断

```sh
GOUI_FRAME_STATS=1 go run .
```

macOS 额外：

```sh
GOUI_METAL_DEBUG=1 \
GOUI_RENDERER=gpu \
go test -run TestMacOSSceneSmoke .
```

Metal scene smoke：

```sh
GOUI_MACOS_SCENE_SMOKE=1 \
GOUI_RENDERER=gpu \
go test -run TestMacOSSceneSmoke -v .
```

基准：

```sh
BENCH_WARMUP=120 BENCH_FRAMES=600 \
go run ./benchmarks/goview-document
```

## Renderer 查询

```go
info := ctx.GetWindow().RendererInfo()
log.Printf("%s accelerated=%v", info.Backend, info.Accelerated)

frame := ctx.GetWindow().FrameTelemetry()
log.Printf("layout=%s record=%s replay=%s damage=%.2f%% jank=%v",
	frame.Layout, frame.Record, frame.Replay, frame.DamageRatio*100, frame.Jank)
```

不要把 renderer 名称用于业务分支；使用能力和接口判断。
