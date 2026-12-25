# go-view

`go-view` 是一个纯 Go、无 cgo 的跨平台桌面 UI 框架。它采用 retained-mode View
模型，并提供 Application、Window、Context、Worker、Adapter 和资源系统。

```text
Application
└── Window(s)
    └── Context
        └── Retained View Tree
            └── FrameScene → Native Renderer
```

## 特性

- `CGO_ENABLED=0` 构建 Windows、macOS 和 Linux 应用。
- Windows：Win32、Direct2D、D3D11 和 WebView2。
- macOS：AppKit、CoreGraphics、Metal 和 WKWebView。
- Linux：实验性 X11 后端。
- 无头运行、交互注入和 RGBA 截图。
- 不可变 SceneTree / FrameScene 异步渲染，状态按显示帧提交。
- State 依赖图、布局作用域、场景缓存预算和 FrameTelemetry。
- Window、导航、生命周期、窗口状态持久化和多根窗口。
- Linear、Frame、Flex、Grid、Scroll、Table、Tree、VirtualList 等布局与控件。
  FlexLayout 接近 CSS Flexbox，支持 wrap、gap、grow/shrink/basis、align-self，并在
  flex 分配时按 min/max 约束冻结和重分配空间，适合自动换行的响应式工具栏和表单。
- SurfaceView 类似 HTML video 的原生替换元素：其后声明的普通组件自动绘制并命中在视频上方，
  无需手动指定挖孔区域；Windows Media Foundation 后端自动完成裁剪，滚动时同步原生窗口位置。
- 动态页签、可扩展树、稳定 Row ID 表格和 CodeEditor 补全协议。
- 原生菜单、托盘、文件对话框、通知、剪贴板、电源和全局快捷键。
- 音频、视频、媒体探测、关键帧与资源提取。
- XML 布局、`embed.FS` 资源、SVG、主题、无障碍语义和 i18n。

## 环境

```text
Go 1.27.3+
```

项目不要求 cgo，也不依赖本地 C 编译器。

## 最小应用

```go
package main

import (
	"fmt"
	"log"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

type MainWindow struct {
	label *view.TextView
	count int
}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.Padding(24)
	root.SetGap(12)

	w.label = view.NewTextView(ctx, "Clicked 0 times")
	button := view.NewPrimaryButton(ctx, "Click")
	button.OnClick(func(*view.Event) {
		w.count++
		w.label.SetText(fmt.Sprintf("Clicked %d times", w.count))
	})

	root.AddView(w.label)
	root.AddView(button)
	ctx.SetContentView(root)
}

func main() {
	err := goview.New(
		goview.WithTitle("go-view demo"),
		goview.WithSize(520, 360),
		goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
```

运行：

```sh
go run .
```

## 调试模式

在开发配置中传入 `WithDebugMode(true)`，每个窗口右下角都会显示一个 `Debug` 浮动按钮：

```go
debug := os.Getenv("APP_DEBUG") == "1"

err := goview.New(
	goview.WithDebugMode(debug),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

按钮采用半透明磨砂玻璃样式，按住即可拖动；普通点击会打开一个完全不透明的独立原生工具窗口。检查器不是模态窗口，不会锁定原窗口或阻止输入，可以同时操作应用和检查器。

检查器拥有自己的原生标题栏、边框和右下角缩放手柄，因此可以跨出当前应用窗口并移动到屏幕上的任意位置，也可以直接拉大或缩小。打开检查器时，原窗口里的
`Debug` 按钮会暂时隐藏，避免重复显示；关闭检查器后按钮会在原位置恢复，可以再次打开。

面板显示的是**当前运行时视图树**，包括控件实际文本、状态、布局参数和窗口尺寸下的边界，并非原始
`layout/*.xml` 文件的副本。面板打开后，应用状态变化并产生新帧时会自动更新，也可以点击“刷新”立即重新抓取。检查器自身的按钮和面板不会混入输出的
XML。调试模式默认关闭；Headless 运行也不会显示任何界面控件。

## 包结构

| 包 | 职责 |
|---|---|
| `github.com/chuccp/go-view` | Application、Window、Context 和函数式配置 |
| `github.com/chuccp/go-view/view` | Retained View、布局、Canvas、控件和资源 |
| `github.com/chuccp/go-view/async` | Goroutine、异步任务、加载和 worker pool |
| `github.com/chuccp/go-view/event` | View/Window 订阅句柄 |
| `github.com/chuccp/go-view/system` | 桌面系统 adapter 和 manager |
| `github.com/chuccp/go-view/device` | 电池、网络、媒体设备与权限 |
| `github.com/chuccp/go-view/media` | 原生音视频和媒体提取 |
| `github.com/chuccp/go-view/material` | Material 风格 token 和组件 recipe |
| `github.com/chuccp/go-view/i18n` | BCP 47 Catalog、格式化和翻译 |

原生实现位于 `internal/win32`、`internal/cocoa`、`internal/x11` 和
`internal/headless`，公共 API 不暴露这些包。

## 平台状态

| 平台 | 后端 | 状态 |
|---|---|---|
| Windows | Win32 / D3D11 / Direct2D / WebView2 | 主要平台 |
| macOS | AppKit / Metal / CoreGraphics / WKWebView | 主要平台 |
| Linux | X11 / software Canvas | 实验性 |
| Headless | Pure Go software Canvas | 可用 |

## 示例

```sh
go run ./examples/counter
go run ./examples/flexgrid
go run ./examples/form
go run ./examples/windows
go run ./examples/services
go run ./examples/material
go run ./examples/transparent
go run ./examples/pet-manager
go run ./examples/workbench
go run ./examples/browser
go run ./examples/headless ./headless.jpg
go run ./examples/audio
go run ./examples/video
```

## 文档

- [文档导航](docs/README.md)
- [快速开始](docs/getting-started.md)
- [应用、依赖与 Worker](docs/application.md)
- [Retained View 与布局](docs/view.md)
- [View 能力补齐路线](docs/view-capability-roadmap.md)
- [资源、XML 与 i18n](docs/resources-and-i18n.md)
- [Window 与导航](docs/window.md)
- [显示帧与异步](docs/async-and-frames.md)
- [渲染与 FrameScene](docs/rendering.md)
- [UI 性能优化](docs/ui-performance.md)
- [媒体与 Surface](docs/media-and-surfaces.md)
- [系统服务](docs/system-services.md)
- [Headless 与测试](docs/headless-and-testing.md)
- [平台与限制](docs/platforms.md)

## License

[MIT](LICENSE)
