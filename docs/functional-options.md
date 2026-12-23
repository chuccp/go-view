# go-view 函数式配置统一方案

> 状态：已按本文完成 go-view、示例、测试及 go-mysql-worker 迁移。

## 1. 背景

改造前弹窗类 API 的配置方式并不统一：

| API | 当前配置方式 |
|---|---|
| `NewSystemDialog` | 创建后链式 `SetXxx` |
| `SystemFormDialog` | `SystemFormDialogOptions` |
| `MessageBox` | `MessageBoxOptions` |
| `NewConfirmDialog` | `Confirm(ConfirmDialogOptions)` |
| `NewOpenFileDialog` | `Open(FileDialogOptions)` |
| `NewSaveFileDialog` | `Save(FileDialogOptions)` |
| `ContextMenu` | 创建后 `SetOverlay` |
| `view.NewDialog` | 创建后 `SetXxx` |
| `view.NewAlertDialog` | `AlertOptions` |

`go-agent-sdk/agent/config.go` 中的 `WithChatOption(opt ...chat.Option)`
展示了函数式配置和组合转发的写法：

```go
type Option func(*Config)

func WithChatOption(opt ...chat.Option) Option {
	return func(o *Config) {
		o.ChatOption(opt...)
	}
}
```

本方案把相同思路应用到所有弹窗，目标不是只改 `SystemDialog`，而是统一：

- 构造入口。
- Option 命名。
- 默认值处理。
- 配置冻结规则。
- Overlay 和原生呈现边界。
- 表单、确认、文件选择和右键菜单的专用配置。

## 2. API 选型结论

本方案明确选择**函数式配置（Functional Options）**，不选择链式配置作为
构造方式。

### 2.1 选择函数式配置的原因

| 对比项 | 函数式 Option | 链式 Set |
|---|---|---|
| 构造边界 | `New(..., options...)` 一次完成 | 构造完成后仍可继续修改 |
| 不可变配置 | 返回后冻结 | Set 方法持续暴露 |
| Overlay 等架构选项 | 可在类型层面限制为构造期 | 容易产生中途切换 |
| 配置复用 | Option 可组合、可封装 | 只能重复书写链 |
| 条件配置 | 可收集 `[]Option` 后统一传入 | 需要条件分支拼接 Set 链 |
| 错误位置 | 构造和 Show 边界明确 | 错误可能分散在链式调用中 |
| 测试 | 只验证最终配置快照 | 需要覆盖多次 Set 顺序 |

### 2.2 统一规则

- 所有构造期配置使用 `...Option`。
- 构造函数返回后，配置不可再改变。
- 不保留 `SetTitle`、`SetOverlay`、`AddButton` 等配置型链式 API。
- `Run`、`Show`、`Open`、`Confirm` 是动作方法，不属于配置链。
- `SetText`、`SetValue` 等运行期状态方法可以保留，因为它们改变的是对象
  后续行为，不是构造形态。
- Title、Size 等展示属性可以作为构造初始值，同时保留明确的运行期修改方法。
- Overlay、窗口所有权、弹窗类型等架构属性只能在构造期确定，运行期不提供
  Set 方法。
- 不提供“函数式 Option + 链式 Set”双入口。

### 2.3 唯一构造形式

```go
app := goview.New(options...)
dialog := goview.NewSystemDialog(ctx, options...)
form := goview.SystemFormDialog(ctx, options...)
menu := goview.ContextMenu(ctx, items, options...)
```

错误形式：

```go
goview.New().Title("App").Size(1280, 800)
goview.NewSystemDialog(ctx).SetOverlay(true)
```

旧链式写法只出现在迁移说明中，不属于新 API。

## 3. 统一原则

1. 配置全部在构造函数中完成。
2. 弹窗创建后不再提供修改配置的方法。
3. `Overlay` 是构造期呈现类型，不能中途改变。
4. Option 使用短名称：`WithTitle`、`WithMessage`、`WithOverlay`。
5. 主窗口和所有高层弹窗共用同一个 `Option` 类型。
6. 弹窗专属能力使用同一命名体系扩展，不另建 Options 结构。
7. 结果回调保留在 `Show/Open/Confirm`，属于调用期参数。
8. 不保留旧版 `XxxDialogOptions`、`FileDialogOptions` 和 Set 链式 API。

## 4. 统一 Option 与高层 API

### 4.1 统一 Option 类型

```go
type Option func(*config)

type config struct {
	main     mainWindowConfig
	dialog   dialogConfig
	launch   windowLaunchConfig
	headless headlessConfig
}
```

`mainWindowConfig`、`dialogConfig`、`windowLaunchConfig`、`headlessConfig`
和 `config` 保持包内私有，业务代码只使用导出的 Option 函数。

同一个 Option 函数可以同时供主窗口和弹窗使用：

- `WithTitle` 写主窗口标题和弹窗标题。
- `WithSize` 写主窗口尺寸和弹窗尺寸。
- `WithResizable` 写主窗口和弹窗的缩放能力。
- 其余 Option 只写适用字段，由构造器读取自己需要的部分。

示意实现：

```go
func WithTitle(title string) Option {
	return func(c *config) {
		c.main.title = title
		c.dialog.title = title
		c.launch.title = title
	}
}

func WithSize(width, height int) Option {
	return func(c *config) {
		c.main.width = width
		c.main.height = height
		c.dialog.width = width
		c.dialog.height = height
		c.launch.width = width
		c.launch.height = height
	}
}
```

因此写一次 Option，就可以同时复用于主窗口和弹窗：

```go
shared := goview.WithSize(480, 320)

app := goview.New(goview.WithTitle("MySQL Worker"), shared)
dialog := goview.NewSystemDialog(ctx, goview.WithTitle("编辑连接"), shared)
```

### 4.2 统一构造入口

保留已有构造器命名，全部接收同一个 Option 类型：

```go
func New(options ...Option) *UI

func NewSystemDialog(
	ctx *Context,
	options ...Option,
) *SystemDialog

func SystemFormDialog(
	ctx *Context,
	options ...Option,
) *FormDialog

func MessageBox(
	ctx *Context,
	options ...Option,
) *MessageBoxDialog

func NewConfirmDialog(
	ctx *Context,
	options ...Option,
) *ConfirmDialog

func NewOpenFileDialog(
	ctx *Context,
	options ...Option,
) *OpenFileDialog

func NewSaveFileDialog(
	ctx *Context,
	options ...Option,
) *SaveFileDialog

func ContextMenu(
	ctx *Context,
	items []view.ContextMenuItem,
	options ...Option,
) *ContextMenuDialog
```

生命周期 Context 仍然通过 `RunWithCtx` 提供，不属于窗口构建配置。

### 4.3 公共 Option

```go
func WithTitle(title string) Option
func WithMessage(message string) Option
func WithSize(width, height int) Option
func WithResizable(resizable bool) Option
func WithOverlay(overlay bool) Option
func WithIcon(icon *view.Image) Option
func WithContent(factory func(ctx *Context) view.ViewRef) Option

func WithButton(button SystemDialogButton) Option
func WithButtons(buttons ...SystemDialogButton) Option
func WithDefaultButton(index int) Option
func WithCancelButton(index int) Option
```

### 4.4 表单 Option

```go
func WithSubmitText(text string) Option
func WithCancelText(text string) Option
func WithCollect(
	collect func(ctx *Context, data *Bundle) bool,
) Option
```

### 4.5 确认框 Option

```go
func WithConfirmText(text string) Option
func WithDefaultNo(defaultNo bool) Option
func WithDestructive(destructive bool) Option
```

`WithCancelText` 同时供表单和确认框使用。

### 4.6 文件选择 Option

```go
func WithInitialDirectory(path string) Option
func WithInitialFile(name string) Option
func WithFilter(filter FileFilter) Option
func WithFilters(filters ...FileFilter) Option
func WithAllowMultiple(allow bool) Option
func WithAllowDirectories(allow bool) Option
```

### 4.7 右键菜单 Option

```go
func WithMenuWidth(width float32) Option
```

`WithOverlay(true)` 对其他弹窗表示应用内 Overlay；对右键菜单表示使用
`view.Popover` + `Overlay`。默认右键菜单使用可超出主窗口的原生弹层。

### 4.8 组合 Option

```go
func WithOptions(options ...Option) Option
```

示例：

```go
func SharedDialogOptions() goview.Option {
	return goview.WithOptions(
		goview.WithSize(460, 320),
		goview.WithOverlay(true),
	)
}
```

## 5. Option 适用范围

| Option | Main | System | Form | MessageBox | Confirm | Open/Save | ContextMenu |
|---|---:|---:|---:|---:|---:|---:|---:|
| `WithTitle` | 是 | 是 | 是 | 是 | 是 | 是 | 否 |
| `WithMessage` | 否 | 是 | 是 | 是 | 是 | 是 | 否 |
| `WithSize` | 是 | 是 | 是 | 是 | Overlay | 否 | 否 |
| `WithResizable` | 是 | 是 | 是 | 否 | 否 | 否 | 否 |
| `WithMinSize` / `WithMaxSize` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |
| `WithTitleBar` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |
| `WithTransparent` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |
| `WithStateKey` / `WithStateStore` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |
| `WithOverlay` | 否 | 是 | 是 | 是 | 是 | 否 | 是 |
| `WithIcon` | 否 | 是 | 是 | 是 | 否 | 否 | 否 |
| `WithContent` | 否 | 是 | 是 | 否 | 否 | 否 | 否 |
| `WithButton` / `WithButtons` | 否 | 是 | 否 | 是 | 否 | 否 | 否 |
| `WithDefaultButton` / `WithCancelButton` | 否 | 是 | 否 | 是 | 否 | 否 | 否 |
| `WithSubmitText` / `WithCollect` | 否 | 否 | 是 | 否 | 否 | 否 | 否 |
| `WithCancelText` | 否 | 否 | 是 | 否 | 是 | 否 | 否 |
| `WithConfirmText` / `WithDefaultNo` / `WithDestructive` | 否 | 否 | 否 | 否 | 是 | 否 | 否 |
| `WithInitialDirectory` / `WithInitialFile` | 否 | 否 | 否 | 否 | 否 | 是 | 否 |
| `WithFilter(s)` | 否 | 否 | 否 | 否 | 否 | 是 | 否 |
| `WithAllowMultiple` | 否 | 否 | 否 | 否 | 否 | Open | 否 |
| `WithAllowDirectories` | 否 | 否 | 否 | 否 | 否 | Open | 否 |
| `WithMenuWidth` | 否 | 否 | 否 | 否 | 否 | 否 | 是 |
| `WithApplication` / `WithRootWindow` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |
| `WithMenu` / `WithTray` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |
| `WithTheme` / `WithLocale` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |
| `WithDependency` / `WithAdapter` / `WithWorker` | 是 | 否 | 否 | 否 | 否 | 否 | 否 |

非适用 Option 会被对应构造器忽略，不会被解释成另一种行为。业务代码应按
上表使用；测试同时覆盖“合法组合生效”和“非适用字段不污染当前模式”。

表中的 `Main` 指应用主窗口。普通子窗口和独立根窗口涉及额外启动参数，
其完整适用矩阵见 17.1。

## 6. 使用示例

### 6.1 SystemDialog

```go
dialog := goview.NewSystemDialog(ctx,
	goview.WithTitle("编辑连接"),
	goview.WithMessage("修改连接配置。"),
	goview.WithSize(460, 320),
	goview.WithOverlay(false),
	goview.WithContent(func(dialogCtx *goview.Context) view.ViewRef {
		return buildConnectionForm(dialogCtx)
	}),
	goview.WithButton(goview.SystemDialogButton{
		Label:   "保存",
		Result:  goview.ResultOK,
		Primary: true,
	}),
	goview.WithButton(goview.SystemDialogButton{
		Label:  "取消",
		Result: goview.ResultCanceled,
		Cancel: true,
	}),
)
dialog.Show(onResult)
```

### 6.2 SystemFormDialog

`WithCollect` 返回 `false` 时提交被拒绝，弹窗保持打开并保留输入；返回
`true` 时写入结果并关闭。

```go
dialog := goview.SystemFormDialog(ctx,
	goview.WithTitle("新建数据库"),
	goview.WithOverlay(true),
	goview.WithSize(520, 420),
	goview.WithSubmitText("创建"),
	goview.WithCancelText("取消"),
	goview.WithCollect(collectDatabaseForm),
)
dialog.Show(onResult)
```

### 6.3 MessageBox

```go
message := goview.MessageBox(ctx,
	goview.WithTitle("提示"),
	goview.WithMessage("操作已完成。"),
	goview.WithOverlay(true),
)
message.Show(onResult)
```

### 6.4 ConfirmDialog

```go
var confirmed bool
var confirmErr error
goview.NewConfirmDialog(ctx,
	goview.WithTitle("删除连接"),
	goview.WithMessage("此操作无法撤销。"),
	goview.WithConfirmText("删除"),
	goview.WithCancelText("取消"),
	goview.WithDestructive(true),
	goview.WithDefaultNo(true),
).Show(func(value bool, err error) {
	confirmed, confirmErr = value, err
})
```

### 6.5 OpenFileDialog

```go
paths, err := goview.NewOpenFileDialog(ctx,
	goview.WithTitle("打开视频"),
	goview.WithInitialDirectory(lastDir),
	goview.WithFilter(goview.FileFilter{
		Name:       "Video",
		Extensions: []string{"mp4", "mkv", "mov"},
	}),
	goview.WithAllowMultiple(true),
).Open()
```

配置必须在创建 `OpenFileDialog` 时确定，`Open()` 不再接收参数。

### 6.6 SaveFileDialog

```go
path, err := goview.NewSaveFileDialog(ctx,
	goview.WithTitle("保存查询结果"),
	goview.WithInitialFile("result.csv"),
	goview.WithFilter(goview.FileFilter{
		Name:       "CSV",
		Extensions: []string{"csv"},
	}),
).Save()
```

### 6.7 ContextMenu

```go
menu := goview.ContextMenu(ctx, items,
	goview.WithOverlay(true),
	goview.WithMenuWidth(280),
)
menu.Show(x, y, onResult)
```

## 7. 构造与不可变语义

以 `SystemDialog` 为例：

```go
type SystemDialog struct {
	ctx    *Context
	config dialogConfig
	active bool
}
```

- 构造函数先创建标量默认配置。
- 按顺序应用 Option。
- 最后补齐依赖 Option 结果的默认值。
- 完成按钮索引和模式校验。
- 复制最终配置到实例。
- 返回后不再提供修改配置的方法。

所有高层弹窗遵循相同流程。

配置不可变不等于实例没有运行状态：

- `active`、`IsOpen` 等属于运行状态。
- 结果回调属于单次 `Show/Open/Confirm`。
- 同一实例活动期间不能重复打开。
- 关闭后可以再次打开，复用已冻结配置。

配置错误处理：

- `New` 保留首个主窗口配置错误，`Run/RunWithCtx` 在创建窗口前返回该错误。
- 弹窗构造器不返回 error；无效配置使 `Show/Open/Confirm` 返回 false 或错误。
- 任何 Option 都不应绕过最终规范化阶段。
- 不允许“部分打开后再补配置”。

### 7.1 配置快照与复制语义

构造 Option 的快照规则：

- 标量字段按值复制。
- Button、Filter、FallbackFonts 等切片在构造时复制。
- `*ScreenshotOptions` 复制配置字段；`Image` 指针保留为输出目标。
- Menu、Tray 是支持动态刷新的共享模型；框架将其作为初始配置读取，调用方
  仍可通过 `Menu.Refresh` 更新原生菜单状态。
- Theme、Image、Resources 按只读对象共享，调用方不得在构造后并发修改。
- Content 工厂、OnClick、OnDismiss 等函数值复制函数指针，闭包捕获的外部状态
  仍由调用方负责。
- Dependency、Adapter、Worker 属于应用服务，保持共享对象语义，不做深拷贝。

“冻结配置”保证配置字段不会再次被框架修改，不表示对整个对象图做深拷贝。

## 8. Option 合并规则

- Option 按传入顺序执行。
- 标题、消息、尺寸、Overlay、图标等后设置覆盖前设置。
- `WithButton` 追加一个按钮。
- `WithButtons` 替换当前按钮列表。
- `WithContent` 后设置覆盖前设置。
- `WithFilter` 追加一个过滤器。
- `WithFilters` 替换当前过滤器列表。
- nil Option 会被跳过。

默认按钮不能在 Option 前加入按钮列表，否则用户自定义按钮会混入默认
`OK`。按钮默认值必须在所有 Option 应用完成后补齐。

## 9. 各构造器默认值

| 构造器 | 默认尺寸 | 默认按钮 | 其他默认 |
|---|---|---|---|
| `SystemDialog` | `420 x 220` | `OK` | 原生模式 |
| `SystemFormDialog` | `520 x 420` | 提交、取消 | 原生模式 |
| `MessageBox` | `420 x 190` | `OK` | 原生模式 |
| `ConfirmDialog` | 系统决定 / Overlay 使用系统弹窗尺寸 | 确认、取消 | 默认选择“否”由 Option 决定 |
| `OpenFileDialog` | 系统决定 | 系统决定 | 不允许多选和目录 |
| `SaveFileDialog` | 系统决定 | 系统决定 | 允许覆盖提示由平台决定 |
| `ContextMenu` | `264 x 内容高度` | 无 | 原生弹层 |

## 10. Overlay 的固定边界

`WithOverlay` 在构造期决定呈现模式：

```go
goview.WithOverlay(true)
goview.WithOverlay(false)
```

运行期不可改变。切换模式必须关闭当前实例并新建弹窗。

支持 Overlay 的入口：

- `SystemDialog`
- `SystemFormDialog`
- `MessageBox`
- `ConfirmDialog`
- `ContextMenu`

不支持 Overlay 的入口：

- `OpenFileDialog`
- `SaveFileDialog`

文件选择器由操作系统提供完整文件浏览、权限和沙箱行为，不应伪装成应用内
Overlay。

呈现模式对照：

| 入口 | `WithOverlay(false)` | `WithOverlay(true)` |
|---|---|---|
| `SystemDialog` | 原生模态子窗口 | `view.Dialog` 应用内模态 |
| `SystemFormDialog` | 原生表单窗口 | 应用内表单 Overlay |
| `MessageBox` | 原生消息窗口 | 应用内消息 Overlay |
| `ConfirmDialog` | 平台原生确认框 | 应用内确认 Overlay |
| `ContextMenu` | 可超出主窗口的原生弹层 | `view.Popover` 窗口内菜单 |

Overlay 模式下 `WithResizable` 无效果。`Title` 显示在 Overlay 头部；
`WithIcon` 仅对支持标题图标的弹窗生效。

Overlay 模态弹窗默认不允许点击遮罩关闭，避免误触导致表单内容丢失。

## 11. 主窗口与应用配置

主窗口同样改为构造期函数式配置，消除当前
`goview.New().Title(...).Size(...).Window(...).Run()` 长链。

### 11.1 统一 Option

```go
func New(options ...Option) *UI
```

主窗口和弹窗使用完全相同的 `Option`。`WithTitle`、`WithSize` 等函数同时
写入主窗口配置和弹窗配置；`New` 只读取主窗口部分，弹窗构造器只读取弹窗
部分。

配置在 `New` 中完成并冻结，`UI` 只保留 `Run`、`RunWithCtx` 等运行方法。

### 11.2 主窗口 Option

```go
func WithTitle(title string) Option
func WithSize(width, height int) Option
func WithResizable(resizable bool) Option
func WithMinSize(width, height int) Option
func WithMaxSize(width, height int) Option
func WithTitleBar(style TitleBarStyle) Option
func WithTransparent(transparent bool) Option
func WithStateKey(key string) Option
func WithStateStore(store WindowStateStore) Option
```

`WithMinSize`、`WithMaxSize`、`WithTitleBar`、`WithTransparent` 和窗口状态
Option 只对窗口类目标生效，包括主窗口和适用的子窗口；传入弹窗构造器时被
忽略。

### 11.3 应用与生命周期 Option

```go
func WithApplication(factory func() Application) Option
func WithRootWindow(factory func() Window) Option
func WithRegisteredWindow(name string, factory func() Window) Option
func WithPanicHandler(handler func(recovered any)) Option
```

`WithRootWindow` 使用明确名称，避免和普通子窗口配置混淆。

### 11.4 服务与资源 Option

```go
func WithMenu(menu *Menu) Option
func WithTray(tray *Tray) Option
func WithTheme(theme *view.Theme) Option
func WithThemes(light, dark *view.Theme) Option
func WithThemeMode(mode ThemeMode) Option
func WithThemeStyles(light, dark string) Option
func WithLocale(locale string) Option
func WithSystemLocale() Option
func WithResources(resources *view.Resources) Option
func WithResourceDir(dir string) Option
func WithResourceFS(fsys fs.FS) Option
func WithDependency(value any) Option
func WithDependencyFactory[T any](
	factory func(Application) T,
) Option
func WithAdapter[T any](factory func(*Context) T) Option
func WithWorker[T Worker](factory func() T) Option
func WithLaunchWorker[T Worker](factory func() T) Option
```

### 11.5 测试与无头 Option

```go
func WithHeadless(script *Headless) Option
func WithScreenshot(options *ScreenshotOptions) Option
```

### 11.6 组合 Option

主窗口和弹窗统一使用同一个组合函数：

```go
func WithOptions(options ...Option) Option
```

### 11.7 主窗口示例

旧代码：

```go
err := goview.New().
	Title("MySQL Worker").
	Size(1280, 800).
	MinSize(960, 640).
	TitleBar(goview.TitleBarHidden).
	Theme(theme).
	Menu(menu).
	Window(func() goview.Window {
		return &mainWindow{}
	}).
	Run()
```

新代码：

```go
err := goview.New(
	goview.WithTitle("MySQL Worker"),
	goview.WithSize(1280, 800),
	goview.WithMinSize(960, 640),
	goview.WithTitleBar(goview.TitleBarHidden),
	goview.WithTheme(theme),
	goview.WithMenu(menu),
	goview.WithRootWindow(func() goview.Window {
		return &mainWindow{}
	}),
).Run()
```

带生命周期 Context：

```go
err := goview.New(
	goview.WithTitle("Worker"),
	goview.WithRootWindow(func() goview.Window {
		return &mainWindow{}
	}),
).RunWithCtx(ctx)
```

### 11.8 UI 运行方法

`UI` 构造完成后只保留运行相关方法：

```go
func (u *UI) Run() error
func (u *UI) RunWithCtx(ctx context.Context) error
```

原 `Title`、`Size`、`Window`、`Theme`、`InjectDependency`、`RegisterWorker`
等链式配置方法全部移除。

### 11.9 主窗口默认值

| 配置 | 默认值 |
|---|---|
| Title | `"go-view"` |
| Size | `800 x 600` |
| Resizable | `true` |
| MinSize / MaxSize | `0`，不限制 |
| TitleBar | 原生标题栏 |
| Transparent | `false` |
| Theme | `view.LightTheme()` |
| Locale | 系统语言 |
| Root Window | 无，`Run` 返回配置错误 |
| Headless | `false` |

### 11.10 Option 合并规则

- Option 按传入顺序执行。
- 标题、尺寸、边界、标题栏、透明、主题、Locale 等标量配置后设置覆盖前设置。
- `WithTheme` 与 `WithThemes` 后设置覆盖前设置。
- `WithResources`、`WithResourceDir`、`WithResourceFS` 后设置覆盖前设置。
- `WithLocale` 与 `WithSystemLocale` 后设置覆盖前设置。
- `WithRootWindow`、`WithApplication`、`WithMenu`、`WithTray` 后设置覆盖前设置。
- `WithRegisteredWindow` 同名注册后设置覆盖前设置；不同名称追加。
- `WithDependency` 与 `WithDependencyFactory` 同类型后设置覆盖前设置。
- `WithAdapter` 同类型后设置覆盖前设置。
- `WithWorker` 同类型 Worker 配置后设置覆盖前设置。
- `WithHeadless` 后传入的脚本覆盖前一个脚本。
- `WithScreenshot` 后设置覆盖前设置。
- nil Option 会被跳过。

主窗口配置只在 `New` 内写入，`UI` 返回后配置冻结。`RunWithCtx` 的生命周期
Context 仍属于运行参数，不放入 Option。

## 12. view 包统一 Option

低层 `view` 包不能引用 `goview.Context`，因此保留独立的 `view.Option`。
但 `view` 包内部也只使用这一套 Option：

```go
type Option func(*config)
```

构造入口：

```go
func NewDialog(ctx Context, options ...Option) *Dialog
func NewAlertDialog(ctx Context, options ...Option) *AlertDialog
func NewToast(ctx Context, content ViewRef, options ...Option) *Toast
func NewPopover(ctx Context, content ViewRef, options ...Option) *Popover
func NewOverlay(ctx Context, options ...Option) *Overlay
```

通用 Option：

```go
func WithContent(content ViewRef) Option
func WithCancelable(cancelable bool) Option
func WithCanceledOnTouchOutside(cancel bool) Option
func WithDismissOnDeactivate(dismiss bool) Option
func WithDismiss(handler func()) Option
func WithTitle(title string) Option
func WithMessage(message string) Option
func WithText(text string) Option
func WithAction(text string, callback func()) Option
func WithDuration(duration time.Duration) Option
func WithWidth(width float32) Option
func WithAnchor(anchor *View) Option
func WithAnchorRect(rect Rect) Option
func WithOffset(x, y float32) Option
func WithPlacement(placement PopoverPlacement) Option
func WithAlertButton(button AlertButton) Option
func WithAlertButtons(buttons ...AlertButton) Option
func WithDefaultButtonID(id string) Option
func WithCancelButtonID(id string) Option
```

Option 适用范围：

| Option | Dialog | Alert | Toast | Popover | Overlay |
|---|---:|---:|---:|---:|---:|
| `WithContent` | 是 | 否 | 否 | 否 | 是 |
| `WithCancelable` | 是 | 是 | 否 | 是 | 是 |
| `WithCanceledOnTouchOutside` | 是 | 是 | 否 | 否 | 否 |
| `WithDismissOnDeactivate` | 是 | 否 | 否 | 否 | 是 |
| `WithDismiss` | 是 | 是 | 否 | 是 | 是 |
| `WithTitle` | 否 | 是 | 否 | 否 | 否 |
| `WithMessage` | 否 | 是 | 否 | 否 | 否 |
| `WithText` | 否 | 否 | 是 | 否 | 否 |
| `WithAction` | 否 | 否 | 是 | 否 | 否 |
| `WithDuration` | 否 | 否 | 是 | 否 | 否 |
| `WithWidth` | 否 | 否 | 否 | 是 | 否 |
| `WithAnchor` / `WithAnchorRect` | 否 | 否 | 否 | 是 | 否 |
| `WithOffset` / `WithPlacement` | 否 | 否 | 否 | 是 | 否 |
| `WithAlertButton(s)` | 否 | 是 | 否 | 否 | 否 |
| `WithDefaultButtonID` / `WithCancelButtonID` | 否 | 是 | 否 | 否 | 否 |

Toast 和 Popover 的内容由位置参数提供，不使用 `WithContent`。所有非适用
Option 会被忽略。

AlertDialog 未显式设置 `WithCancelable` 时，根据
`WithCancelButtonID` 或 `AlertCancel` 角色自动决定 Escape 是否可关闭；
显式 Option 优先于自动推导。

`WithDismissOnDeactivate` 默认是 `true`：Host 窗口失去激活时，临时弹层会关闭。
需要跨窗口切换保留的表单类浮层可传 `false`；它仍会被显式 `Dismiss`、Escape
（若可取消）、窗口内容替换和窗口销毁关闭。

`WithDismiss` 只追加业务回调，不能覆盖框架内部的关闭和结果回调。执行顺序为：

1. 框架恢复焦点并清理 Overlay。
2. 框架发送 Alert/Dialog 结果。
3. 执行用户通过 `WithDismiss` 注册的回调。

```go
dialog := view.NewDialog(ctx,
	view.WithContent(content),
	view.WithCancelable(true),
	view.WithCanceledOnTouchOutside(false),
	view.WithDismiss(onDismiss),
)
dialog.Show()
```

AlertDialog：

```go
alert := view.NewAlertDialog(ctx,
	view.WithTitle("提示"),
	view.WithMessage("操作完成。"),
	view.WithAlertButton(view.AlertButton{
		ID:   "ok",
		Text: "确定",
		Role: view.AlertNormal,
	}),
)
alert.Show(onResult)
```

`Popover`、`Overlay`、`Toast` 是通用 View 能力，不是弹窗业务配置，不强制
套用窗口层 `goview.Option`；它们仍统一使用 `view.Option`。

`NewPopupMenu` 是低层原生菜单展示器，菜单内容属于单次 `Show(menu, x, y)`
数据，不是弹窗生命周期配置，因此保持现有接口。

## 13. 代码目录

```text
go-ui/
├── window/
│   ├── options.go
│   │   ├── Option
│   │   ├── config
│   │   ├── mainWindowConfig
│   │   ├── dialogConfig
│   │   ├── windowLaunchConfig
│   │   ├── headlessConfig
│   │   └── With*
│   ├── context_navigation.go
│   │   └── StartWindow Option
│   ├── system_dialog.go
│   ├── system_dialog_overlay.go
│   ├── system_form_dialog.go
│   ├── dialog.go
│   │   ├── ConfirmDialog
│   │   ├── OpenFileDialog
│   │   └── SaveFileDialog
│   └── context_menu_dialog.go
├── view/
│   ├── dialog.go
│   ├── toast.go
│   ├── popover.go
│   ├── overlay.go
│   ├── options.go
│   │   ├── Option
│   │   ├── config
│   │   └── With*
│   ├── widget_alert.go
│   └── widget_form.go
├── material/
│   └── navigation.go
├── aliases.go
│   ├── Option 类型别名
│   └── With* 函数转发
├── app.go
│   ├── New(Option...)
│   └── 应用 Option 到主窗口配置
├── headless.go
│   └── NewHeadless(Option...)
└── docs/
    └── functional-options.md
```

## 14. 测试设计

- 每个构造器在无 Option 时使用正确默认值。
- Option 顺序和覆盖规则一致。
- 主窗口和所有高层弹窗构造器都接收同一个 `Option`。
- System/Form/MessageBox/Confirm/ContextMenu 的 Overlay 在构造期固定。
- 文件选择器拒绝或不接受 Overlay。
- Form 使用 Submit/Cancel/Collect 生成按钮。
- Confirm 使用 ConfirmText/CancelText/DefaultNo/Destructive。
- Open/Save 的过滤器、初始路径、多选和目录配置在构造期冻结。
- ContextMenu 的宽度与 Overlay 模式在构造期冻结。
- `view.NewDialog`、`NewAlertDialog`、`NewToast`、`NewPopover` 和
  `NewOverlay` 共用 `view.Option`。
- 活动实例不能重复打开。
- 结果回调执行前清除活动状态。
- 旧 Options 结构和 Set 链式 API 已移除。
- 主窗口的所有配置都能通过 `New(Option...)` 完成。
- `UI` 不再暴露配置 Set 方法。
- 主窗口 Option 顺序和默认值规则与弹窗一致。
- 非适用 Option 被忽略，不改变当前构造器模式。
- `StartWindow`、`StartWindowForResult`、`StartRootWindowWithOptions` 复用同一
  Option。
- Toast、Popover、Overlay、Headless 使用各自包内的函数式配置。

## 15. 迁移表

| 旧 API | 新 API |
|---|---|
| `NewSystemDialog(ctx).SetTitle(...)` | `NewSystemDialog(ctx, WithTitle(...))` |
| `SystemFormDialog(ctx, SystemFormDialogOptions{...})` | `SystemFormDialog(ctx, With...)` |
| `MessageBox(ctx, MessageBoxOptions{...})` | `MessageBox(ctx, With...)` |
| `NewConfirmDialog(ctx).Confirm(ConfirmDialogOptions{...})` | `NewConfirmDialog(ctx, With...).Show(...)` |
| `NewOpenFileDialog(ctx).Open(FileDialogOptions{...})` | `NewOpenFileDialog(ctx, With...).Open()` |
| `NewSaveFileDialog(ctx).Save(FileDialogOptions{...})` | `NewSaveFileDialog(ctx, With...).Save()` |
| `ContextMenu(ctx, items).SetOverlay(true)` | `ContextMenu(ctx, items, WithOverlay(true))` |
| `view.NewDialog(ctx).SetContentView(...)` | `view.NewDialog(ctx, view.WithContent(...))` |
| `view.NewAlertDialog(ctx, AlertOptions{...})` | `view.NewAlertDialog(ctx, view.With...)` |
| `goview.New().Title(...).Size(...)` | `goview.New(WithTitle(...), WithSize(...))` |
| `goview.New().WindowStateKey(key)` | `goview.New(WithStateKey(key))` |
| `goview.New().WindowStateStore(store)` | `goview.New(WithStateStore(store))` |
| `goview.New().InjectDependency(value)` | `goview.New(WithDependency(value))` |
| `RegisterWorker(factory, WorkerOptions{StartOnLaunch: true})` | `WithLaunchWorker(factory)` |
| `goview.New().Headless(script)` | `goview.New(WithHeadless(script))` |

## 16. 核心约束

- 主窗口和所有高层弹窗共用 `goview.Option`。
- 短 Option 名称在所有高层弹窗中保持相同含义。
- 配置只在构造期生效，返回后冻结。
- `Overlay` 不能中途切换。
- 文件选择器保持系统原生，不提供假 Overlay。
- 表单、确认和文件专用 Option 与公共 Option 使用同一命名体系。
- 结果回调在打开动作中传入，不进入构造配置。
- 不保留旧版 Options 结构和 `SetXxx` 配置链。
- 主窗口通过同一个 `Option` 在 `New` 中完成配置。
- 主窗口和弹窗都采用构造期配置、返回后冻结的规则。
- 同一 Option 集合可复用，但构造器只消费自身适用字段。

## 17. 其他适合函数式配置的 API

优先级建议：

| 优先级 | API | 理由 |
|---|---|---|
| 高 | 子窗口启动配置 | 与主窗口复用 Title、Size、StateKey 等 Option |
| 高 | Toast | 内容和时长一次确定，当前存在 setter |
| 高 | Popover | 锚点、宽度、方向一次确定，当前链式 Set 较多 |
| 高 | Overlay | 内容、取消和关闭回调适合构造期配置 |
| 中 | Headless | 测试模式一次确定，但属于测试 API |
| 中 | FormField / TextField | 字段配置稳定，但属于组件层 |
| 不改 | 通知、媒体处理数据 | 属于单次调用载荷 |
| 不改 | MenuItem、Tray | 属于可动态刷新的数据模型 |

### 17.1 子窗口启动配置

改造前 `StartWindow` 使用 `StartOptions`，独立根窗口使用
`RootWindowOptions`。它们现在已并入同一套 Option：

```go
func (c *Context) StartWindow(
	intent *Intent,
	options ...Option,
) bool

func (c *Context) StartWindowForResult(
	intent *Intent,
	onResult func(*Result),
	options ...Option,
) bool

func (c *Context) StartRootWindowWithOptions(
	intent *Intent,
	options ...Option,
) bool
```

复用已有 Option：

```text
WithTitle
WithSize
WithResizable
WithTitleBar
WithTransparent
WithStateKey
```

新增启动 Option：

```go
func WithHideParent(hide bool) Option
func WithFixedSize(fixed bool) Option
func WithCenterParent(center bool) Option
func WithNativeTitleBar(native bool) Option
func WithNoMenu(noMenu bool) Option
func WithNoIcon(noIcon bool) Option
func WithModal(modal bool) Option
func WithAlwaysOnTop(always bool) Option
func WithUtility(utility bool) Option
func WithPopup(popup bool) Option
func WithShadow(shadow bool) Option
func WithNoActivate(noActivate bool) Option
```

子窗口与独立根窗口的适用矩阵：

| Option | 子窗口 | 独立根窗口 |
|---|---:|---:|
| `WithTitle` | 是 | 是 |
| `WithSize` | 是 | 是 |
| `WithResizable` | 是 | 是 |
| `WithTitleBar` | 是 | 是 |
| `WithTransparent` | 否 | 是 |
| `WithStateKey` | 是 | 是 |
| `WithHideParent` | 是 | 否 |
| `WithFixedSize` | 是 | 否 |
| `WithCenterParent` | 是 | 否 |
| `WithNativeTitleBar` | 是 | 否 |
| `WithNoMenu` / `WithNoIcon` | 是 | 否 |
| `WithModal` | 是 | 否 |
| `WithAlwaysOnTop` | 否 | 是 |
| `WithUtility` / `WithPopup` | 否 | 是 |
| `WithShadow` | 否 | 是 |
| `WithNoActivate` | 否 | 是 |

这样主窗口、普通子窗口、独立根窗口和弹窗都使用一致的
`WithTitle`、`WithSize` 和 `WithStateKey`。

### 17.2 Toast

Toast 有固定内容和显示时长，属于构造期配置，适合改成：

```go
func NewToast(
	ctx Context,
	content ViewRef,
	options ...view.Option,
) *Toast

func ShowToast(
	ctx Context,
	options ...view.Option,
) bool
```

建议 Option：

```go
func WithDuration(duration time.Duration) view.Option
func WithText(text string) view.Option
func WithAction(text string, callback func()) view.Option
```

`WithDuration` 非正值回退到三秒默认时长；空 Text 使 Toast 不显示。

### 17.3 Popover

当前 Popover 使用多个链式 Set。锚点、宽度、偏移和方向在显示前确定，适合：

```go
func NewPopover(
	ctx Context,
	content ViewRef,
	options ...view.Option,
) *Popover
```

建议 Option：

```go
func WithAnchor(anchor *View) view.Option
func WithAnchorRect(rect Rect) view.Option
func WithWidth(width float32) view.Option
func WithOffset(x, y float32) view.Option
func WithPlacement(placement PopoverPlacement) view.Option
```

关闭回调复用 `view.WithDismiss`。

### 17.4 Overlay

Overlay 的内容、取消能力和关闭回调可以统一为：

```go
func NewOverlay(
	ctx Context,
	options ...view.Option,
) *Overlay
```

建议 Option：

```go
func WithContent(content ViewRef) view.Option
func WithCancelable(cancelable bool) view.Option
func WithDismissOnDeactivate(dismiss bool) view.Option
```

`WithDismissOnDeactivate(false)` 让 Overlay 在窗口短暂失焦后保持显示，适用于
不可丢失用户输入的模态表单。关闭回调复用 `view.WithDismiss`。

### 17.5 Headless

Headless 初始化和测试模式配置适合函数式构造：

```go
func NewHeadless(options ...Option) *Headless
```

建议 Option：

```go
func WithLive() Option
func WithSettle(duration time.Duration) Option
func WithDensity(density float32) Option
func WithFallbackFonts(paths ...string) Option
```

`ScreenshotOptions.Density` 非零时覆盖 Headless 的 `WithDensity`；
`ScreenshotOptions.MaxDimension` 继续控制输出图片最长边。

### 17.6 FormField 与 Material TextField

表单字段也是构造期配置，适合：

```go
func (f *Form) AddField(options ...FormFieldOption) *FormField

func (f *material.Form) AddTextField(
	options ...TextFieldOption,
) *view.FormField
```

建议复用：

```text
WithLabel
WithDescription
WithRequired
WithValidators
WithFieldID
WithControl
WithTextFieldVariant
```

`WithControl` 允许 `AddField` 一次完成字段和输入控件绑定，不再需要后续调用
`SetControl`。

`FormFieldOption` 和 Material 的 `TextFieldOption` 是组件级 Option，不并入
`goview.Option` 或 `view.Option`。字段和 TextFieldVariant 属于组件层，
跨包合并会引入不必要依赖。

### 17.7 不建议改造的 API

以下数据属于单次调用载荷或可变运行状态，不适合改造成构造 Option：

| API | 原因 |
|---|---|
| `NotificationOptions` | 每次通知的独立消息载荷 |
| `MediaExtractionOptions` | 单次媒体处理参数 |
| `MenuItem` / `Tray` | 菜单数据模型，可动态刷新 |
| `ScrollbarOptions` | 主题变化时需要运行期重新设置 |
| `ViewConfig` | 已经是声明式配置模型 |

`Popover`、`Overlay`、`Toast` 使用同一个 `view.Option`；`Headless` 位于
`goview`，继续使用 `goview.Option`。两个包各自只有一套 Option，函数命名和
合并规则保持一致。

## 18. 一次性改造清单

本方案不做分阶段兼容，实施时一次性完成以下改动。

### 18.1 根 goview 包

- 新增 `goview.Option`。
- 新增 `WithTitle`、`WithSize`、`WithResizable`、`WithOverlay` 等公共 Option。
- `New` 改为 `New(options ...Option) *UI`。
- 移除 `UI` 上的全部配置型链式方法。
- `Run`、`RunWithCtx` 保留。
- `Headless` 改为函数式构造。
- 删除 `WorkerOptions`，改用 `WithWorker` / `WithLaunchWorker`。
- 窗口和弹窗相关 Option 转发到 `window` 包；Headless、Screenshot 和
  Application 专属 Option 在根包完成最终配置。

### 18.2 window 包

- 新增共享 `Option`、`config` 和 `With*`。
- `SystemDialog`、`SystemFormDialog`、`MessageBox`、`ConfirmDialog`
  改为接收 `...Option`。
- `OpenFileDialog`、`SaveFileDialog` 在构造期接收配置，`Open/Save` 不再
  接收 options。
- `ContextMenu` 接收 `...Option`。
- `StartWindow`、`StartWindowForResult`、`StartRootWindowWithOptions`
  接收 `...Option`。
- 删除 `SystemDialogOptions`、`SystemFormDialogOptions`、
  `MessageBoxOptions`、`ConfirmDialogOptions`、`FileDialogOptions`。
- 删除所有构造配置型 `SetXxx`、`AddButton` 等公开方法。
- `StartOptions`、`RootWindowOptions` 不再作为公开构造结构使用。

### 18.3 view 包

- 新增统一的 `view.Option`。
- `NewDialog`、`NewAlertDialog`、`NewToast`、`NewPopover`、`NewOverlay`
  接收 `...Option`。
- 删除 `AlertOptions`。
- 删除 `ToastOptions` 和 `SetDuration`。
- 删除 `NewDialog`、`NewPopover`、`NewOverlay` 的构造配置型 Set 方法。
- Toast、Popover、Overlay 通过构造传入 Option。
- 保留纯运行期方法，例如 `Show`、`Dismiss`、`IsShowing`。

### 18.4 应用与文档

- 更新所有 `examples/` 示例。
- 更新 `go-mysql-worker` 调用。
- 更新 `docs/view.md`、`docs/window.md`、`docs/getting-started.md`。
- 删除旧 options 和 Set 链式示例。
- 为所有新 Option 补充 GoDoc。

### 18.5 禁止保留的混合状态

- 不能同时保留 `New(...options)` 和 `New().Title(...)`。
- 不能同时保留 `WithOverlay(true)` 和 `SetOverlay(true)`。
- 不能在 `Open/Save/Confirm` 中继续接收旧 options。
- 不能保留兼容别名，避免调用方误用两套 API。

## 19. 验收标准

### 19.1 API 完整性

- 主窗口可以通过 `New(Option...)` 完成全部构建配置。
- 所有高层弹窗接收同一个 `goview.Option`。
- `view` 内 Dialog、Alert、Toast、Popover、Overlay 接收同一个 `view.Option`。
- 子窗口启动配置复用公共 Option。
- 公共 Option 可以在不同构造器之间直接复用。

### 19.2 不可变语义

- 构造函数返回后不能修改配置。
- `Show/Open/Confirm` 不会重新计算构造配置。
- `Overlay` 在实例生命周期内保持不变。
- 运行期状态与构建配置分离。

### 19.3 行为一致

- 默认值统一由包内规范化函数产生。
- Option 顺序和覆盖规则一致。
- 非适用 Option 被忽略，不产生隐式行为。
- 文件选择器保持系统原生，不接受 Overlay。
- 表单提交校验失败时保持打开。
- Confirm、ContextMenu、Toast、Popover 的关闭语义明确。

### 19.4 质量检查

- `go test ./...` 通过。
- `go vet ./...` 通过。
- `git diff --check` 通过。
- 文档中的示例能够编译。
- 旧 API 名称和旧 options 结构无残留。
- 新 API 不出现链式构造调用。
