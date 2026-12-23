# 快速开始

## 1. 创建项目

```sh
mkdir myapp
cd myapp
go mod init example.com/myapp
go get github.com/chuccp/go-view
```

## 2. 定义 Window

Window 不需要嵌入基类。实现 `OnCreate`，按需实现 `OnShow`、`OnActivate`、
`OnDeactivate`、`OnHide` 和 `OnDestroy`。

```go
type MainWindow struct {
	name  *view.EditText
	hello *view.TextView
}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.Padding(24)
	root.SetGap(12)

	w.name = view.NewEditText(ctx, "go-view")
	w.hello = view.NewTextView(ctx, "Hello")

	button := view.NewPrimaryButton(ctx, "Say hello")
	button.OnClick(func(*view.Event) {
		w.hello.SetText("Hello, " + w.name.GetText())
	})

	root.AddView(w.name)
	root.AddView(w.hello)
	root.AddView(button)
	ctx.SetContentView(root)
}
```

## 3. 启动应用

```go
func main() {
	err := goview.New(
		goview.WithTitle("My App"),
		goview.WithSize(640, 420),
		goview.WithMinSize(420, 280),
		goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
```

`Run` 必须在进程主线程调用，并阻塞到应用退出。

如果应用生命周期由外部 `context.Context` 控制，改用 `RunWithCtx(ctx)`。

## 4. 函数式配置

常用入口：

| Option | 作用 |
|---|---|
| `WithTitle` | 根 Window 标题 |
| `WithSize` | 初始客户区尺寸 |
| `WithMinSize` / `WithMaxSize` | 尺寸约束 |
| `WithResizable` | 是否允许缩放 |
| `WithTitleBar` | 原生、隐藏或无边框标题栏 |
| `WithTransparent` | 逐像素透明根窗口 |
| `WithTheme` / `WithThemes` | 固定主题或明暗主题对 |
| `WithLocale` | BCP 47 Locale |
| `WithResourceDir` / `WithResourceFS` | 布局和资源 |
| `WithDependency` | 注入应用依赖 |
| `WithApplication` | 自定义 Application |
| `WithRegisteredWindow` | 命名 Window 工厂 |
| `WithMenu` / `WithTray` | 原生菜单与托盘 |
| `WithPanicHandler` | 捕获生命周期 panic |

## 5. Context

`Context` 是 Window 级 API：

```go
ctx.SetContentView(root)
ctx.GetWindow().SetTitle("Updated")
ctx.StartWindow(intent)
ctx.Finish()
```

进程级信息通过 `ApplicationContext` 或 Worker 获取。Window 级依赖使用泛型方法：

```go
store := ctx.MustGetDependency[*Store]()
```

系统适配器：

```go
screens, ok := ctx.GetAdapter[goview.Screens]()
```

## 6. Resources

从目录加载：

```go
goview.New(
	goview.WithResourceDir("./res"),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

从 `embed.FS` 加载：

```go
//go:embed res
var resources embed.FS

resFS, err := fs.Sub(resources, "res")
if err != nil {
	log.Fatal(err)
}

goview.New(
	goview.WithResourceFS(resFS),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

目录结构：

```text
res/
  layout/
    main.xml
  values/
    strings.xml
    colors.xml
  drawable/
    logo.png
```

## 7. 生命周期

```text
Create
  → Shown
  → Active
  → Inactive
  → Hidden
  → Destroyed
```

对应回调：

```text
OnCreate
OnShow
OnActivate
OnDeactivate
OnHide
OnDestroy
```

不要在 `OnCreate` 中假设 Window 已激活。需要用户可见后执行的工作放到
`OnActivate`。

## 8. 异步状态

后台生产者不要直接操作 View。使用 `DisplayState`：

```go
type MainWindow struct {
	status view.DisplayState[string]
}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	label := view.NewTextView(ctx, "Waiting")
	w.status = *view.NewDisplayState(label, func(text string) {
		label.SetText(text)
	})
	// 把 w.status.Store(value) 交给后台生产者
}
```

多个更新会合并，UI 只看到最新值。

## 9. 运行模式

强制 GPU：

```sh
GOUI_RENDERER=gpu go run .
```

强制 CPU：

```sh
GOUI_RENDERER=cpu go run .
```

渲染器诊断：

```sh
GOUI_FRAME_STATS=1 go run .
GOUI_METAL_DEBUG=1 GOUI_RENDERER=gpu go run . # macOS Metal
```

`GOUI_FRAME_STATS` 和具体 renderer 调试变量只用于开发诊断。

## 10. 常见问题

### Window 创建了但空白

检查：

- `ctx.SetContentView` 是否在 `OnCreate` 中调用。
- 内容是否有非零尺寸。
- renderer 日志中是否出现 `present=true`。
- 是否强制了不适用的 `GOUI_RENDERER`。
- macOS 是否完成 Metal layer geometry 同步。

### 后台更新报线程错误

View 和 Window API 属于 UI 线程。后台任务应写入 `DisplayState`、Observable 数据或
`MessageLoop`，由显示帧提交。

### 系统能力不可用

显式检查：

```go
power, ok := ctx.GetAdapter[goview.Power]()
if !ok || !power.Supported() {
	// unsupported
}
```

不要把 unsupported 静默当作成功。
