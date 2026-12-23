# go-view 文档

这套文档按使用场景组织，设计目标、迁移记录和历史方案不混入使用指南。

## 学习路径

第一次使用：

1. [快速开始](getting-started.md)
2. [Retained View 与布局](view.md)
3. [资源、XML 与 i18n](resources-and-i18n.md)
4. [Window 与导航](window.md)
5. [显示帧与异步](async-and-frames.md)

构建完整应用：

1. [应用、依赖与 Worker](application.md)
2. [系统服务](system-services.md)
3. [渲染与 FrameScene](rendering.md)
4. [UI 性能优化](ui-performance.md)
5. [媒体与 Surface](media-and-surfaces.md)
6. [Headless 与测试](headless-and-testing.md)

平台适配：

- [平台与限制](platforms.md)

设计文档：

- [统一 View 配置方案](view-configuration-plan.md)
- [View 能力补齐路线](view-capability-roadmap.md)

## 文档约定

- 示例代码以当前模块名 `github.com/chuccp/go-view` 为准。
- “UI 线程”指平台主线程，也是 Window 生命周期、View 修改和原生窗口 API 的线程。
- View setter 可以标记状态，但布局、绘制和窗口提交在显示帧中完成。
- `Context` 中保存短生命周期、与 Window 绑定的资源，并实现 Window 级
  `context.Context`。
- `ApplicationContext` 提供应用级依赖查询；Window 和 Worker 使用绑定各自生命周期
  的实例。
- 平台不支持的能力必须检查 adapter、capability 或返回的 error。

## API 来源

代码是 API 的最终来源：

```sh
go doc github.com/chuccp/go-view
go doc github.com/chuccp/go-view/view
go doc github.com/chuccp/go-view/window
```

## 示例目录

```text
examples/counter       基础 View 和事件
examples/flexgrid      Flex/Grid 布局
examples/form          导航和表单
examples/windows       多窗口和 Result
examples/services      依赖注入和 Worker
examples/material      Material 风格组件
examples/transparent   透明窗口
examples/pet-manager   多根透明窗口
examples/browser       WebView
examples/headless      无头截图
examples/audio         原生音频
examples/video         原生视频与 Surface
examples/probe         媒体探测
examples/preview       文档预览
```
