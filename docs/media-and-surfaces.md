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
