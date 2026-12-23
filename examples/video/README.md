# Native video example

```sh
go run ./examples/video
go run ./examples/video /path/movie.mp4
```

示例包含：

- `SurfaceView` 原生视频表面
- 播放、暂停、停止和 seek
- 音量、静音和播放速度
- Aspect fit/fill
- 全屏
- Surface 截图
- 媒体事件和显示帧状态合并

调试：

```sh
GO_VIEW_VIDEO_DEBUG=1 \
GOUI_RENDERER=gpu \
go run ./examples/video
```

无参数启动后可以通过界面打开文件。

不支持原生媒体播放的平台会返回 `media.ErrUnsupported`。
