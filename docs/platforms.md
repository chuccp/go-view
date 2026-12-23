# 平台与限制

## 支持矩阵

| 能力 | Windows | macOS | Linux X11 | Headless |
|---|---|---|---|---|
| 原生窗口 | 可用 | 可用 | 实验性 | 虚拟窗口 |
| GPU | D3D11/Direct2D | Metal | 暂无 | Pure Go |
| CPU fallback | GDI | CoreGraphics | Software Canvas | Software Canvas |
| WebView | WebView2 | WKWebView | 占位 | 无 |
| 透明窗口 | 支持 | 支持 | 未支持 | 支持模型 |
| 多根窗口 | 支持 | 支持 | 支持 | 支持 |
| Window 状态 | 支持 | 支持 | 基础 | 虚拟 |
| Modal | owner | sheet | 未完整 | 假后端 |
| 原生菜单 | 支持 | 支持 | 部分/未完整 | 记录 |
| Tray | 支持 | 支持 | 未完整 | 记录 |
| Notification | 未完整 | 支持 | 未完整 | 记录 |
| Rich clipboard | 支持 | 支持 | 未完整 | 模型 |
| File dialog | 支持 | 支持 | 未完整 | 记录 |
| Global shortcut | 支持 | 支持 | 支持 | 模型 |
| Power | 支持 | 支持 | 部分 | 模型 |
| Screen | 静态枚举 | 静态枚举 | 单屏/基础 | 模型 |
| Accessibility | UIA 未完整 | AX 支持 | 未完整 | 模型 |

“待真机”或“实验性”能力不能按稳定 API 承诺处理。

## Windows

优点：

- D3D11 persistent target
- Direct2D replay
- WebView2
- 透明分层窗口
- Win32 原生菜单、托盘和文件框

限制：

- Windows UI Automation provider 未完整。
- 部分平台能力仍需多版本/高 DPI 真机验收。
- WebView2 Runtime 缺失时会显示占位。

## macOS

优点：

- AppKit 原生窗口
- Metal 异步 FrameScene
- CoreGraphics CPU fallback
- CoreText/CJK
- WKWebView
- AppKit menu、tray、notification、power 和 shortcut

限制：

- `.app` 打包、签名和 notarization 仍需应用侧或工具链处理。
- 无障碍语义已接 AppKit，但复杂控件仍需完整 VoiceOver 矩阵。
- 原生媒体 Surface 和透明窗口需要真实窗口 smoke。
- Metal 可用时不使用 CPU 自动降级；renderer 选择发生在窗口创建阶段。

## Linux X11

目标：

- 纯 Go X11
- 无 cgo
- 软件 Canvas

限制：

- 实验性后端。
- GPU 和原生 WebView 未完成。
- 富剪贴板、菜单、托盘、通知等能力不完整。
- Wayland 需要独立后端。

## Headless

优点：

- 无显示服务器
- 确定性截图
- 事件注入
- CI 友好

限制：

- 不代表原生字体 shaping、IME、窗口合成和 GPU 行为。
- 原生 WebView/Media 在 Headless 中只提供模型或占位。

## Renderer 选择

```text
GOUI_RENDERER 未设置/auto  平台首选，失败时可使用兼容路径
GOUI_RENDERER=gpu          强制 GPU，失败返回错误
GOUI_RENDERER=cpu          强制 CPU
```

不要在业务代码依赖 `RendererInfo().Backend` 字符串。需要能力判断时使用 adapter、
接口或 capability。

## 发布检查

发布前至少验证：

```sh
go test ./...
go vet ./...
go test -race ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...
```

目标平台还应运行：

- 真实窗口启动/关闭
- 透明窗口
- 高 DPI
- IME
- WebView
- Media
- 文件拖放
- 菜单/托盘/通知
