# Headless 与测试

## Headless 截图

```go
shot := &goview.ScreenshotOptions{
	Density:      2,
	MaxDimension: 1600,
}

err := goview.New(
	goview.WithHeadless(nil),
	goview.WithTitle("Capture"),
	goview.WithSize(720, 420),
	goview.WithScreenshot(shot),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

`shot.Image` 是 `*image.RGBA`。文件编码由应用负责。

```go
file, _ := os.Create("capture.png")
png.Encode(file, shot.Image)
```

## 声明式脚本

```go
script := goview.NewHeadless(
	goview.WithSettle(80 * time.Millisecond),
).
	MouseMove(20, 20).
	Click(100, 80).
	TextInput("hello").
	KeyDown(view.KeyEnter, '\n', false, false, false).
	KeyUp(view.KeyEnter, '\n', false, false, false).
	Wait(80 * time.Millisecond).
	Capture(&goview.ScreenshotOptions{MaxDimension: 1200})

goview.New(
	goview.WithHeadless(script),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

脚本按调用顺序入队。`Drain` 处理当前已有事件；`Wait` 会在指定时长内持续
推进无头事件循环。构造时的 `WithSettle` 设置后端每次排空后的默认稳定期。

## Live 模式

```go
headless := goview.NewHeadless(goview.WithLive())

go func() {
	err := goview.New(
		goview.WithHeadless(headless),
		goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
	).Run()
}()

err := headless.Screenshot(&goview.ScreenshotOptions{
	Density:      2,
	MaxDimension: 1200,
})

headless.Close()
<-headless.Done()
```

Live 模式只允许一个消费者按顺序调用截图和输入。

## 拖放

```go
script := goview.NewHeadless().
	DragEnter([]string{"/tmp/a.txt"}, 20, 20).
	DragOver([]string{"/tmp/a.txt"}, 30, 30).
	Drop([]string{"/tmp/a.txt"}, 30, 30)
```

## 测试分层

### 单元测试

不创建原生窗口：

```sh
go test ./...
```

重点：

- Layout 和控件状态
- ViewHost 事件路由
- Canvas 像素
- Resource/XML/SVG/Markdown 解析
- Window 生命周期状态机
- Async cancellation 和 coalescing
- FrameScene immutability

### Race

```sh
go test -race ./...
```

后台消息、Worker、ImageLoader、SceneMailbox 和媒体事件都需要 race 覆盖。

### Fuzz

```sh
go test ./view -run '^$' -fuzz FuzzParseSVGNoPanic
go test ./view -run '^$' -fuzz FuzzHighlightCodePreservesSource
go test ./i18n -run '^$' -fuzz FuzzFormatMessageNeverPanics
```

解析器和文本格式化工具适合 fuzz。

## 原生 smoke

smoke 默认跳过，需要显式启用。

macOS：

```sh
GOUI_MACOS_SMOKE=1 \
GOUI_RENDERER=gpu \
go test -run TestMacOSSmoke -v .

GOUI_MACOS_SCENE_SMOKE=1 \
GOUI_RENDERER=gpu \
go test -run TestMacOSSceneSmoke -v .

GOUI_MACOS_TRANSPARENT_SMOKE=1 \
GOUI_RENDERER=gpu \
go test -run TestMacOSTransparentSmoke -v .
```

Windows：

```powershell
$env:GOUI_WIN32_SMOKE="1"
go test -run TestWin32Smoke -v .
```

Linux：

```sh
xvfb-run -a env GOUI_LINUX_SMOKE=1 go test -run TestLinuxSmoke -v .
```

其他 macOS smoke：

```text
GOUI_MACOS_WEBVIEW_SMOKE
GOUI_MACOS_WINDOW_SMOKE
GOUI_MACOS_MODAL_SMOKE
GOUI_MACOS_NAV_SMOKE
GOUI_MACOS_MULTIROOT_SMOKE
GOUI_MACOS_NOTIFICATION_SMOKE
GOUI_MACOS_POWER_SMOKE
GOUI_MACOS_SHORTCUT_SMOKE
```

## 测试建议

- 业务状态和布局优先用 Headless。
- 原生 smoke 只验证平台边界。
- 浮点像素比较使用容差。
- 动画使用 ManualAnimationClock。
- 异步测试必须取消并等待 goroutine 退出。
- 窗口 smoke 中不要用 `time.AfterFunc` 直接修改 View 或关闭 Window，应使用显示帧。

## 按 View 定位交互

应用应为稳定控件设置 ID，然后在 Headless live 模式下通过 View 树定位并计算
窗口坐标。这样可以避免在测试中硬编码布局坐标：

```go
button, ok := view.FindWidget[view.Button](root, "save")
if !ok {
	t.Fatal("save button not found")
}
bounds := button.BaseView().BoundsInWindow()
headless.Click((bounds.Left+bounds.Right)/2, (bounds.Top+bounds.Bottom)/2)
```

定位和读取 Bounds 应在 UI 线程完成；Headless 的点击、键盘和截图方法可以从
测试 goroutine 排队。

## CI

核心 CI：

```sh
go test ./...
go vet ./...
go build ./...
```

Linux X11 使用 Xvfb。真实 Windows/macOS smoke 最好放在有桌面会话的专用 runner。
