# 显示帧与异步

## 设计原则

后台生产状态，显示帧提交 UI。

```text
background producer
    ↓ latest value
State / DisplayState / MessageLoop / Worker
    ↓ display frame
View tree update → layout → FrameScene → renderer
```

不要从任意 goroutine 直接修改 View、焦点、布局或原生 Window。

## DisplayState

`view.State[T]` 是状态依赖图的基本单元。它记录值和版本，并允许一个 View 绑定
composition、layout、property 或 draw 读取级别。

```go
type MainWindow struct {
	progress *view.State[Progress]
}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	bar := view.NewProgressBar(ctx)
	text := view.NewTextView(ctx, "0%")
	w.progress = view.NewState(Progress{})
	w.progress.Bind(bar.View, view.StateReadDraw, func(value Progress) {
		bar.SetValue(float32(value.Percent))
		text.SetText(fmt.Sprintf("%d / %d", value.Done, value.Total))
	})
}
```

后台：

```go
w.progress.Store(Progress{Done: 42, Total: 100, Percent: 42})
```

特性：

- `Store` 任意 goroutine 可调用。
- 同一帧内多个值只保留最新一个。
- 相同值可通过 equality 函数直接丢弃。
- layout reader 和 draw reader 使用不同失效级别。
- 生产者不会创建 UI 回调，也不会等待 UI。
- 窗口关闭后旧状态不会重新修改 View。

`view.DisplayState[T]` 现在是 `State[T]` 的 draw-bound 适配层，适合只需要重绘的
简单场景。需要控制失效级别时直接使用 `State.Bind`。

## FrameTelemetry

```go
telemetry := ctx.GetWindow().FrameTelemetry()
```

`FrameTelemetry` 包含：

- StateCommit、Measure、Layout、Record、Assemble、Replay、Total。
- LayoutCount、CompositionCount、RecordedNodes、ReusedNodes。
- SceneNodes、SceneCommands、DamageRatio、FullRedrawReason。
- Deadline 和 Jank。

`ViewHost` 还提供 `SceneCacheStats`、`SetSceneCacheBudget`、
`ClearSceneCaches`、`TextMeasureCacheStats` 和
`SetTextMeasureCacheSize`。Window 层通过 `WindowController` 暴露对应查询和预算
入口。

## 图片取消

`ImageView` 会为每次尺寸请求派生独立 context。尺寸变化、隐藏、替换 source 或
窗口销毁时会取消旧请求，旧回调不能提交过期图片。

## 列表预取

实现 `view.PrefetchAdapter` 可以在列表滚动前准备数据或资源：

```go
func (a *Adapter) Prefetch(ctx context.Context, request view.PrefetchRequest) {
	// request.First / request.Last / request.Direction
	// 只准备线程安全数据，不创建或修改 View。
}
```

## Worker

Worker 只使用 `OnCreate → OnStart → OnDestroy` 生命周期。需要后台循环时，在
`OnStart` 中显式启动，并使用 `OnCreate` 收到的上下文监听取消：

```go
type IndexWorker struct {
	goview.WorkerBase
	ctx *goview.ApplicationContext
}

func (w *IndexWorker) OnCreate(ctx *goview.ApplicationContext) {
	w.ctx = ctx
}

func (w *IndexWorker) OnStart(*goview.Intent) {
	async.Go(func() error {
		for {
			select {
			case <-w.ctx.Done():
				return w.ctx.Err()
			case item := <-w.queue:
				w.result.Store(process(item))
			}
		}
	})
}
```

框架不再为 Worker 提供独立的 `Run` 生命周期；后台任务由 `OnStart` 启动，
`OnCreate` 收到的 `ApplicationContext` 在 Worker 停止时由框架自动取消。

## MessageLoop

每个 Window 可以有独立消息循环：

```go
messages := ctx.GetWindow().Messages()
messages.SetHandler(func(msg goviewwindow.WindowMessage) {
	switch msg.Topic {
	case "progress":
		w.progress.Store(msg.Payload.(Progress))
	}
})
```

发送：

```go
messages.Send("progress", value)
```

语义：

- 非阻塞。
- 相同 topic 只保留最新值。
- 不同 topic 保持进入顺序。
- Handler 在消息 goroutine 运行。
- Handler 只能更新线程安全状态。
- Window 关闭后 `Send` 返回 false。

## AsyncTask

```go
task := async.Async[[]Item]().
	RunCtx(func(ctx context.Context) ([]Item, error) {
		return api.List(ctx)
	}).
	Then(func(items []Item, err error) {
		itemsState.Store(items)
	})

handle := task.Start(ctx)
```

取消：

```go
handle.Cancel()
```

取消后 UI update 不再执行。

`LatestAsync` 用于“只保留最新请求”：

```go
var latest async.LatestAsync[[]Item]
latest.Run(ctx, task)
```

## LoadTask

`async.Load` 用于带进度、阶段和取消的通用加载任务：

```go
task := async.Load[Result]().
	Run(func(ctx context.Context, report async.ProgressReporter) (Result, error) {
		report.Report(async.Progress{
			Current: 0,
			Total:   100,
			Stage:   "start",
		})
		// ...
		return result, nil
	})
```

具体方法以 `go doc github.com/chuccp/go-view/async.LoadTask` 为准。

## Goroutine

```go
async.Go(func() error {
	return work()
}).Error(func(err error) {
	// error handler
}).Panic(func(err error) {
	// panic + stack
})
```

`async.Error` 保留 panic 和 goroutine stack。

## Pool

```go
pool := async.NewPool(4, 256)
err := pool.Submit(ctx, func() {
	// bounded background work
})
```

Pool 必须有非空 context，并在关闭后拒绝新任务。

## FrameAnimator

```go
type FrameAnimator interface {
	AdvanceFrame(v *view.View, frame view.FrameTime) bool
}
```

`FrameTime` 包含：

- `Now`
- `Delta`
- `Elapsed`

窗口隐藏时动画暂停，恢复后首帧 delta 为 0。

## 显示帧约束

允许在 UI 帧中执行：

- View setter 和焦点修改
- Layout
- FrameScene 构建
- 窗口状态提交

不要在后台 goroutine 执行：

- `View.SetText` 等非线程安全操作
- `ctx.SetContentView`
- `WindowController` 原生窗口调用
- AppKit/Win32/X11 直接调用

## 旧 Post API

当前模型没有通用 `Context.Post` 或 `PostDelayed`。延迟业务行为应使用：

- `DisplayState.Store`
- `MessageLoop.Send`
- Worker `OnStart` 中的后台循环或定时器
- `async.Async`
- `view.AnimateFrames`

需要 UI 驱动的延时状态时，使用显示帧和动画，而不是定时器直接改 View。
