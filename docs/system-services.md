# 系统服务

## Adapter 模型

系统能力通过可选 adapter 暴露：

```go
power, ok := ctx.GetAdapter[goview.Power]()
if !ok || !power.Supported() {
	// unsupported
}
```

确认存在：

```go
screens := ctx.MustGetAdapter[goview.Screens]()
```

`goview.WithAdapter` 可以替换或注入自定义实现：

```go
goview.New(
	goview.WithAdapter(func(ctx *goview.Context) MyService {
		return NewService(ctx)
	}),
)
```

## Screen

```go
screens, ok := ctx.GetAdapter[goview.Screens]()
if ok {
	primary, found := screens.Primary()
	all := screens.Displays()
	near, found := screens.Nearest(rect)
}
```

`Display` 包含 bounds 和 work area，坐标使用桌面 DIP。

静态枚举可用，热插拔事件仍不是所有平台都支持。

## Notification

```go
notes, ok := ctx.GetAdapter[goview.Notifications]()
if ok && notes.Supported() {
	err := notes.Show(goview.NotificationOptions{
		ID:    "build-done",
		Title: "Build complete",
		Body:  "Artifacts are ready",
	})
}
```

关闭和清空：

```go
notes.Close("build-done")
notes.Clear()
```

点击：

```go
cancel := notes.OnClick(func(event goview.NotificationEvent) {
	// update state
})
defer cancel()
```

macOS 使用原生通知。Windows/Linux 的支持状态应通过 `Supported` 判断。

## Clipboard

富剪贴板：

```go
clipboard, ok := ctx.GetAdapter[goview.Clipboard]()
if ok {
	_ = clipboard.WriteText("hello")
	text, err := clipboard.ReadText()
	_ = text
	_ = err
}
```

文件：

```go
paths, err := clipboard.ReadFiles()
err = clipboard.WriteFiles(paths...)
```

多格式：

```go
data, err := clipboard.Read("text/html", "image/png")
err = clipboard.Write(data)
```

简单文本输入控件仍可通过 `ctx.Clipboard()` 使用 Context 级文本剪贴板。

## Power

```go
power, ok := ctx.GetAdapter[goview.Power]()
if ok && power.Supported() {
	release, err := power.KeepAwake("export", true)
	if err == nil {
		defer release()
	}
}
```

事件：

```go
power.OnSuspend(func() {})
power.OnResume(func() {})
power.OnLock(func() {})
power.OnUnlock(func() {})
```

状态：

```go
onBattery := power.IsOnBattery()
idle := power.IdleTime()
```

Linux 支持范围较小，必须检查能力。

## GlobalShortcut

```go
shortcuts, ok := ctx.GetAdapter[goview.GlobalShortcuts]()
if ok && shortcuts.Supported() {
	handle, err := shortcuts.Register(goview.GlobalShortcut{
		Key:   "F12",
		Ctrl:  true,
		Shift: true,
	}, func() {
		// update thread-safe state
	})
	if err == nil {
		defer handle.Close()
	}
}
```

全局快捷键冲突时返回错误。不要把它和窗口内菜单快捷键混用。

## Shell

```go
shell, ok := ctx.GetAdapter[goview.Shell]()
if ok && shell.Supported() {
	shell.OpenExternal("https://go.dev")
	shell.OpenPath("/path/file.pdf")
	shell.ShowInFolder("/path/file.pdf")
	shell.Trash("/path/file.pdf")
	shell.Beep()
}
```

外部 URL 的 scheme 会校验。文件删除优先使用可恢复的 trash 路径。

## 文件与确认对话框

打开文件：

```go
paths, err := goview.NewOpenFileDialog(ctx,
	goview.WithTitle("Open media"),
	goview.WithFilter(goview.FileFilter{
		Name:       "Media",
		Extensions: []string{"mp4", "mov", "mp3", "wav"},
	}),
).Open()
```

保存：

```go
path, err := goview.NewSaveFileDialog(ctx,
	goview.WithTitle("Save media"),
	goview.WithInitialFile("export.mp4"),
).Save()
```

确认：

```go
var confirmed bool
var confirmErr error
started := goview.NewConfirmDialog(ctx,
	goview.WithTitle("Delete file"),
	goview.WithMessage("This action cannot be undone."),
	goview.WithConfirmText("Delete"),
	goview.WithDestructive(true),
	goview.WithDefaultNo(true),
).Show(func(value bool, err error) {
	confirmed, confirmErr = value, err
})
```

用户取消与平台不支持应区分处理。

## Device

电池、Wi-Fi、蓝牙：

```go
manager := ctx.MustGetAdapter[*goview.DeviceManager]()
battery, err := manager.Battery()
wifi, err := manager.WiFi()
bluetooth, err := manager.Bluetooth()
```

媒体设备：

```go
cameras, err := manager.Cameras()
microphones, err := manager.Microphones()
outputs, err := manager.AudioOutputs()
```

权限：

```go
state, err := manager.CameraPermission()
state, err = manager.RequestCameraPermission(ctx)
```

权限值：

```text
unknown, granted, denied, restricted, prompt
```

## Menu 与 Tray

```go
menu := goview.NewMenu(
	goview.MenuItem{
		Role: goview.MenuRoleFile,
		Children: []goview.MenuItem{
			{
				Label:    "Open",
				Shortcut: "CmdOrCtrl+O",
				Action: func(ctx *goview.Context) {
					// open
				},
			},
		},
	},
)

goview.New(goview.WithMenu(menu))
```

Tray：

```go
goview.New(goview.WithTray(&goview.Tray{
	Tooltip: "My App",
	Items: []goview.MenuItem{
		{Label: "Show", Action: func(ctx *goview.Context) {
			ctx.GetWindow().Show()
		}},
		goview.MenuSeparator(),
		{Label: "Quit", Action: func(ctx *goview.Context) { goview.Quit(ctx) }},
	},
}))
```

## 错误语义

建议区分：

- unsupported
- permission denied
- user canceled
- conflict
- invalid argument
- platform failure

不要将失败转换为成功。
