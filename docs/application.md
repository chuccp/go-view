# 应用、依赖与 Worker

## Application

`Application` 是进程级对象，在根 Window 创建前初始化，在消息循环正常结束时销毁。

```go
type App struct {
	goview.ApplicationBase
	DB *Database `inject:""`
}

func (a *App) OnCreate()    {}
func (a *App) OnTerminate() {}
func (a *App) ProvideDependencies(registry *goview.DependencyRegistry) {
	_ = registry.Inject(&Greeting{Prefix: "Hello"})
}
```

启动：

```go
goview.New(
	goview.WithApplication(func() goview.Application { return &App{} }),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

需要由外部上下文控制应用生命周期时使用 `RunWithCtx`：

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

err := goview.New(
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).RunWithCtx(ctx)
```

取消 `ctx` 会退出消息循环，并取消 Application、Window 和 Worker 的上下文。

## DependencyRegistry

依赖分为两类：

- 进程级依赖：Application、Worker 和 Window 共享。
- Window 级对象：Context、View、WindowController 和 adapter。

注册：

```go
goview.New(
	goview.WithDependency(&Store{Count: 1}),
	goview.WithDependencyFactory(func(app goview.Application) *Cache {
		return NewCache(app)
	}),
)
```

字段注入：

```go
type MainWindow struct {
	Store *Store `inject:""`
}
```

显式获取：

```go
store, ok := ctx.GetDependency[*Store]()
worker, _ := ctx.GetDependency[*WorkerService]()
```

确认依赖存在时：

```go
store := ctx.MustGetDependency[*Store]()
```

依赖应按具体类型注册。接口依赖应显式注册对应接口类型或其 adapter。

## ApplicationContext

`ApplicationContext` 本身不包含窗口或 UI 操作，适合：

- 进程级依赖查询。
- Worker 管理。
- 后台任务。

`ApplicationContext` 实现 `context.Context`。应用级实例覆盖一次
`Run` / `RunWithCtx` 运行期；Worker 在 `OnCreate` 中收到的实例覆盖该 Worker
的单次运行期，并在 Worker 停止时自动取消。

Window 内的 `Context` 内嵌绑定当前 Window 生命周期的 `ApplicationContext`。
因此它既能访问应用级依赖，也直接实现 `context.Context`；异步 API 直接接收
`ctx`。

## Worker

Worker 是框架管理的应用级生命周期单元：

```go
type Worker struct {
	goview.WorkerBase
	ctx *goview.ApplicationContext
}

func (w *Worker) OnCreate(ctx *goview.ApplicationContext) {
	w.ctx = ctx
}
func (w *Worker) OnStart(*goview.Intent) {}
func (w *Worker) OnDestroy()             {}
```

生命周期：

```text
OnCreate
  → OnStart
  → OnDestroy
```

注册和启动：

```go
worker := &Worker{}
goview.New(
	goview.WithLaunchWorker(func() *Worker { return worker }),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

需要由 Controller 再次启动时，注册实例而不是只注册工厂：

```go
worker := &Worker{}
goview.New(
	goview.WithWorker(func() *Worker { return worker }),
	goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
).Run()
```

然后在 UI 线程调用：

```go
goview.StartWorker(ctx, worker, goview.NewIntent(nil).
	PutString("source", "button"))
```

仅需启动时运行、不需要持有实例时，可以使用工厂：

```go
goview.New(
	goview.WithLaunchWorker(func() *Worker { return &Worker{} }),
	goview.WithRootWindow(...),
).Run()
```

### 后台任务

Worker 不使用独立的 `Run` 生命周期。需要后台循环时，在 `OnStart` 中通过
`OnCreate` 收到的 `ApplicationContext` 启动任务。`ApplicationContext` 实现
`context.Context`，并在 Worker 停止时由框架自动取消。循环
只能更新线程安全状态，不直接修改 View。

## 依赖注入顺序

推荐顺序：

```text
Application
  → 注入已注册依赖
  → Application.OnCreate
  → ProvideDependencies 和依赖 factory 解析
  → 构造并注入 Worker
  → 构造并注入 Window
  → Window.OnCreate
  → StartOnLaunch Worker 的 OnCreate / OnStart
  → Window Show / Activate
```

构造和依赖注入失败应返回错误，不要创建半初始化状态。

## 错误与 panic

生命周期 panic：

```go
goview.New(
	goview.WithPanicHandler(func(recovered any) {
		log.Printf("lifecycle panic: %v", recovered)
	}),
)
```

后台 goroutine 使用 `async.Go(...).Panic(...)` 或返回 error。

## 模块边界

Application 负责进程级编排，不负责 View 渲染。Window 负责 Window 生命周期，
不承载全局后台循环。Worker 负责应用级生命周期。View 只负责 retained UI 树。
