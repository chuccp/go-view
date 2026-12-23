# Window、生命周期与导航

## Window 生命周期

```text
Create → Shown → Active → Inactive → Hidden → Destroyed
```

可选接口：

```go
type ShowListener interface       { OnShow() }
type ActivateListener interface   { OnActivate() }
type DeactivateListener interface { OnDeactivate() }
type HideListener interface       { OnHide() }
type DestroyListener interface    { OnDestroy() }
```

`OnCreate(ctx, saved)` 必选。其他回调按需实现。

## WindowController

```go
ctrl := ctx.GetWindow()
ctrl.SetTitle("Editor")
ctrl.SetSize(900, 640)
ctrl.SetPosition(80, 100)
ctrl.SetMinimumSize(640, 400)
ctrl.SetAlwaysOnTop(true)
ctrl.SetOpacity(0.95)
ctrl.RequestAttention()
```

常用操作：

- `Show` / `Hide` / `Focus`
- `Maximize` / `Unmaximize` / `Minimize` / `Restore`
- `SetFullscreen`
- `SetSize` / `SetPosition`
- `SetMinimumSize` / `SetMaximumSize`
- `SetTheme` / `SetLocale`
- `SetAlwaysOnTop`
- `SetOpacity`
- `SetIgnoreMouseEvents`
- `SetCursor`
- `SetIcon`
- `BeginDrag`
- `Close`
- `RendererInfo`

平台不支持时，能力查询会返回 false 或零值；不要假设所有窗口控制均一致。

## Window 事件

```go
sub := ctx.GetWindow().OnResize(func(ev *goview.WindowEvent) {
	log.Printf("size: %dx%d", ev.Width, ev.Height)
})
defer sub.Close()
```

内置事件：

```text
created, shown, hidden, focused, blurred
moved, resized
minimized, maximized, unmaximized, restored
entered_fullscreen, left_fullscreen
state_changed, title_changed
theme_changed, locale_changed, configuration_changed
close_requested, closed
```

关闭拦截：

```go
ctx.GetWindow().OnCloseRequested(func(ev *goview.WindowEvent) {
	ev.PreventDefault()
	ctx.GetWindow().Hide()
})
```

## 父子 Window 导航

### 普通子 Window

```go
intent := goview.NewIntent(func() goview.Window {
	return &DetailWindow{}
})
ctx.StartWindow(intent)
```

### Result

```go
intent := goview.NewIntent(func() goview.Window {
	return &PickerWindow{}
})

ok := ctx.StartWindowForResult(intent, func(result *goview.Result) {
	if result.Code == goview.ResultOK {
		item, _ := result.Data.GetString("item")
		ctx.GetWindow().SetTitle(item)
	}
}, goview.WithHideParent(true), goview.WithModal(true))
```

子窗口：

```go
ctx.SetResult(goview.ResultOK, goview.NewIntent(nil).
	PutString("item", "selected"))
ctx.Finish()
```

默认结果：

```text
ResultCanceled = 0
ResultOK       = -1
ResultFirstUser = 1
```

子窗口未调用 `SetResult` 时结果为 `ResultCanceled`。

## HideParent

```go
ctx.StartWindow(intent, goview.WithHideParent(true))
```

父 Window 在子 Window 启动后隐藏。最后一个 `HideParent` 子窗口关闭时恢复。
`HideParent` 与 `Modal` 不能同时使用。

## Modal

```go
ctx.StartWindow(intent, goview.WithModal(true))
```

Windows 使用 owner 与禁用父窗口；macOS 使用 sheet。

## 独立根 Window

`StartRootWindow` 创建独立 Window 树：

```go
ctx.StartRootWindow(goview.NewIntent(func() goview.Window {
	return &EditorWindow{}
}))
```

关闭一个根 Window 时，只要还有其他根窗口，应用继续运行。

## 浮窗与透明根窗口

```go
ctx.StartRootWindowWithOptions(intent,
	goview.WithTitle("Pet"),
	goview.WithSize(220, 220),
	goview.WithTitleBar(goview.TitleBarFrameless),
	goview.WithTransparent(true),
	goview.WithAlwaysOnTop(true),
	goview.WithNoActivate(true),
	goview.WithResizable(false),
	goview.WithStateKey("pet-main"),
)
```

透明窗口要求后端声明 `TransparentWindowBackend`。macOS 和 Windows 支持；Linux X11
尚未支持。

## 标题栏

```go
goview.TitleBarNative
goview.TitleBarHidden
goview.TitleBarFrameless
```

- `TitleBarHidden`：客户区扩展到标题栏，macOS 保留交通灯。
- `TitleBarFrameless`：移除系统标题栏和窗口按钮。
- 自定义标题栏可以设置 `SetWindowDrag(true)`。

## Window 状态持久化

```go
goview.New(
	goview.WithStateKey("main"),
	goview.WithStateStore(&goview.JSONWindowStateStore{
		Path: "/path/to/window-state.json",
	}),
)
```

保存内容：

- 位置
- 尺寸
- 最大化/全屏状态

恢复位置会检查是否仍与当前显示器工作区相交。

## 关闭与退出

```go
ctx.Finish()     // 正常关闭当前 Window
ctx.GetWindow().Close()
goview.Quit(ctx) // 退出应用
```

`Close` 走可拦截的关闭请求流程；`Finish` 直接进入正常销毁生命周期。

## Recreate

```go
ctx.Recreate()
```

Keep native Window，替换 Window 实例和内容树。保存状态通过：

```go
OnSaveInstanceState(*Bundle)
OnRestoreInstanceState(*Bundle)
```

标识 View 的状态和焦点会自动保存、恢复。
