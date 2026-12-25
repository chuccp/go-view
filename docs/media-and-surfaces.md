# 媒体与 Surface

## 总体模型

- `media.AudioPlayer`：原生音频播放。
- `media.VideoPlayer`：原生视频播放，可绑定 Surface。
- `view.SurfaceView`：在 View 树中为原生媒体 Surface 预留区域。
- `media/imaging`：静态图处理、缩放、JPEG 和 contact sheet。
- `view.ImageLoader`：异步图片加载与有界缓存。

## 媒体探测

```go
info, err := media.ProbeFile("/path/movie.mp4")
if err != nil {
	return err
}
log.Println(info.Duration)
for _, stream := range info.Streams {
	log.Println(stream.Type, stream.Codec)
}
```

URL 探测需要 context：

```go
info, err := media.ProbeURL(ctx, "https://example.com/video.mp4")
```

不支持格式返回 `media.ErrProbeUnsupported`。

## AudioPlayer

```go
type PlayerWindow struct {
	player *media.AudioPlayer
}

func (w *PlayerWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.player = media.NewAudioPlayer(ctx)
	err := w.player.Play("/path/music.flac")
	_ = err
}

func (w *PlayerWindow) OnDestroy() {
	w.player.Close()
}
```

控制：

```go
player.Pause()
player.Resume()
player.Seek(30 * time.Second)
player.SetVolume(0.8)
player.SetPlaybackRate(1.25)
player.Stop()
```

状态和事件：

```go
player.OnStateChanged(func(state media.PlaybackState) {})
player.OnCompleted(func() {})
player.OnError(func(err error) {})
```

AudioPlayer 不是 View。

## VideoPlayer

```go
type VideoWindow struct {
	surface *view.SurfaceView
	player  *media.VideoPlayer
}

func (w *VideoWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := view.NewFrameLayout(ctx)

	w.surface = view.NewSurfaceView(ctx)
	w.player = media.NewVideoPlayer(ctx)
	w.surface.SetSurfaceHandler(w.player)

	root.AddView(w.surface, view.LayoutParams{
		Width:  view.MatchParent,
		Height: view.MatchParent,
	})
	ctx.SetContentView(root)

	if err := w.player.Play("/path/video.mp4"); err != nil {
		// report error
	}
}

func (w *VideoWindow) OnDestroy() {
	w.player.Close()
}
```

设置比例：

```go
player.SetAspectMode(media.AspectFit)
player.SetMuted(false)
player.SetVolume(1)
```

Surface 顺序：

```text
View layout
  → SurfaceView rectangle
  → native surface attach/update
  → VideoPlayer renders into surface
```

Surface 被裁剪、隐藏或移出窗口时会同步隐藏，避免原生视图漂浮在错误位置。

## 在原生视频上叠加普通控件（类似 HTML video）

`SurfaceView` 在绘制顺序中像一个普通的 replaced element：按子节点声明顺序，**在它之后绘制的任何可见普通组件都自动盖在视频上方**，不需要 `SetOverlayRects` 或手写控件矩形。视频不会吃掉上层组件的点击。

```go
playerCard.AddView(surfaceView, view.LayoutParams{Width: view.MatchParent, Height: view.MatchParent})

// 普通按钮声明在 video 之后，自动显示在视频画面之上并可点击。
playPause := material.NewButton(ctx, "暂停", material.Filled)
playerCard.AddView(playPause, view.LayoutParams{
    Width: 98, Height: 38, Gravity: view.GravityLeft | view.GravityBottom,
    Margins: view.Insets{Left: 13, Bottom: 11},
})
```

实现上，原生表面同步时由 View 树自动找出绘制顺序在它之后且与它相交的可见内容组件（Button、Text、Image、Icon、有绘制内容的容器等），并把这些窗口坐标区域交给可选的 `media/surface.SurfaceOverlayHandler`。随后原生后端在视频窗口上裁掉这些区域；该接口属于 Backend 内部能力，应用代码不传任何矩形。只有透明布局容器不会形成遮挡；其可见子组件仍会。组件隐藏、出现、调整位置、滚动离开/进入视口时会随布局重新计算。Windows 的 Media Foundation 后端用 `SetWindowRgn` 完成裁剪，无原生 region 支持的后端可忽略该提示。

该能力同样覆盖位于 `ScrollView` 中的多个 `SurfaceView`：滚动时框架会重新同步每个原生视频的裁剪窗口坐标与可见区域，避免旧画面停在原位盖住上方组件。

## Surface 截图

```go
image, err := surfaceView.CaptureSurface()
```

平台不支持时返回 `view.ErrSurfaceCaptureUnsupported`。

## 媒体提取

探测：

```go
info, err := media.ProbeFile(source)
```

指定时间帧：

```go
frames, err := media.ExtractFramesAt(
	ctx,
	source,
	outputDir,
	[]time.Duration{0, 5 * time.Second, 10 * time.Second},
	media.FrameExtractionOptions{},
	nil,
)
```

编码资产与关键帧：

```go
result, err := media.ExtractAssets(ctx, source, outputDir,
	media.ExtractionOptions{}, nil)
```

提取任务必须使用 Window 或 Application 的生命周期 context，以便关闭时取消。

## Imaging

```go
img, err := imaging.DecodeFile(path)
thumb := imaging.Resize(img, 320, 180, imaging.FitCover, color.Black)
err = imaging.SaveJPEG(output, thumb, 85)
```

Pipeline：

```go
result, err := imaging.From(img).
	Map(func(src image.Image) (image.Image, error) {
		return imaging.Resize(src, 800, 600, imaging.FitContain, color.Transparent), nil
	}).
	Run()
```

## ImageLoader

```go
loader := view.NewImageLoader(128)
loader.Load(ctx, source, 640, 360,
	func(img *view.Image, err error) {
		// store into DisplayState or compare request generation
	})
```

ImageListLoader：

```go
loader := view.NewImageListLoader(view.NewImageLoader(128), 4)
task := loader.Load(ctx, requests,
	func(progress view.ImageListProgress) {
		// update thread-safe progress state
	})

results := task.Wait() // results are ordered by request index
```

缓存和并发是 bounded 的。取消上下文后旧请求不应再提交 UI 状态。

## 线程规则

- Media player 的事件可能来自平台线程。
- 在事件中只更新线程安全状态。
- View 修改通过 DisplayState 或显示帧提交。
- `Close` 和 Surface 解绑由框架生命周期管理。
