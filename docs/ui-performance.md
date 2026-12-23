# UI 性能优化：Android 模型与 go-view 实现

本文以 Android 37 SDK 中的 `Choreographer`、`ViewRootImpl`、`View`、`ViewGroup`、
`RenderNode`、`ThreadedRenderer` 和 `FrameMetrics` 为参考，实现 go-view 的
层级 UI 性能模型。

状态图、失效分级、布局边界、层级场景缓存、帧调度、列表预取和遥测已经统一到
同一套路径，不保留旧性能模型的兼容层。

## 结论

Android UI 快，关键不是 GPU 调用更少，而是以下三件事同时成立：

1. 每帧只调度一次 traversal。
2. 每次变化都按最小代价分级失效。
3. 未变化的节点和子树可以重复使用已有绘制结果。

go-view 现在已具备：

- `State[T]` 状态依赖图及四级读取类型。
- composition/layout/property/draw 失效分类。
- 重布局边界和新旧 bounds damage。
- 不可变 SceneNode 快照和 clean subtree copy-on-write。
- 场景缓存预算、LRU 淘汰、文字测量缓存。
- 方向感知的列表预取、取消和 keyed diff 通知。
- FrameTelemetry、场景计数、damage、jank 和 benchmark 阶段输出。

## Android 实际做了什么

### 1. 用一个帧时钟合并整条调度链

Android 的 `Choreographer` 在同一个 Vsync 帧中依次执行：

```text
CALLBACK_INPUT
  → CALLBACK_ANIMATION
  → CALLBACK_INSETS_ANIMATION
  → CALLBACK_TRAVERSAL
  → CALLBACK_COMMIT
```

`ViewRootImpl.scheduleTraversals` 使用 `mTraversalScheduled` 去重。多次
`invalidate`、`requestLayout` 或动画请求不会创建多次 traversal，而是合并为下一帧
的一次 `performTraversals`。

`scheduleTraversals` 还会设置 traversal 同步屏障，确保 traversal 排队之后提交的
普通主线程消息不能插入本轮测量、布局和绘制之前。屏障在 traversal 开始时移除，
但当前 UI 线程仍会先完成 `performTraversals`。

对 go-view 的要求：

- 一个 Window 的显示帧只能有一个待执行对象。
- 多次状态写入、布局请求和绘制请求必须合并成一次 commit。
- 状态提交、布局、场景构建、场景发布必须有明确的帧边界。
- 在 commit、layout 或 record 过程中产生的新变化进入下一帧，不能在同一帧递归重跑。

### 2. 区分绘制失效、布局失效和渲染属性失效

Android 至少区分三种变化：

```text
invalidate
  → 标记需要重绘，传播 dirty rectangle

requestLayout
  → 设置 FORCE_LAYOUT
  → 清理 measure cache
  → 向父节点传播 layout 请求

RenderNode property change
  → translation / scale / rotation / alpha 等只更新渲染属性
  → damage 父级区域
  → 通常不重新录制 DisplayList
```

`View.invalidateInternal` 会把局部 damage 矩形交给父节点，而不是每次请求整个窗口
重绘。`View.invalidateViewProperty` 在已有 RenderNode DisplayList 时调用
`damageInParent`，保留原 DisplayList，只更新节点属性。

软件绘制层和 drawing cache 依赖矩形 damage；硬件加速路径则通过
`onDescendantInvalidated` 传递失效节点，由 HWUI 在原生层计算实际 damage。
go-view 应继续维护显式区域作为跨后端统一表达，同时允许 renderer 扩展 damage。

对 go-view 的要求：

- 状态变化必须声明为 no-op、draw-only、property-only 或 layout。
- draw-only 不得触发布局。
- transform、opacity 等 property-only 变化不得重新记录文字、图片和路径。
- layout 变化必须同时记录旧 bounds 和新 bounds 的 damage。
- 失效不能只用一个布尔值表达。

### 3. RenderNode 是层级复用，不是每帧重新展开整棵树

Android 每个 View 持有自己的 `RenderNode`。`View.updateDisplayListIfDirty` 只在节点
失效时重新录制 DisplayList；未失效节点继续复用已有 RenderNode。

父 ViewGroup 更新自己的 DisplayList 时，可以把子节点已有的 RenderNode 作为引用
写入，而不需要重新执行所有子节点绘制。`ThreadedRenderer` 最终把根 RenderNode
交给 RenderThread。

RenderNode 还把 position、translation、scale、rotation、alpha、clip、layer type
等渲染属性保留在节点上。属性动画修改这些值，不需要改写节点内部的绘制命令。

对 go-view 的要求：

- 场景必须是树，而不是每帧把所有节点压成一个完整命令切片。
- 每个节点同时保存本地命令、子节点引用和渲染属性。
- 干净节点只更新 generation 或直接复用，不重新执行 `drawSelf`。
- 干净父节点可以复用子节点 composition，不再逐层展开。
- 提交给 renderer 的必须是不可变场景快照，不能引用可变的 View 或 SceneNode。
- 脏节点使用 copy-on-write 替换，干净子节点在旧快照和新快照之间共享。
- 只有 renderer 需要扁平命令时，才在 renderer 侧展开快照。

### 4. 布局通过约束缓存和重布局边界控制范围

Android 的 `requestLayout` 会给当前 View 设置 `FORCE_LAYOUT`，清理该 View 的
measure cache，并向父级传播 layout 请求。

`View.measure` 会检查：

- 是否强制布局。
- MeasureSpec 是否变化。
- 已测量尺寸是否满足新的 EXACTLY 约束。
- 当前约束是否命中 measure cache。

没有这些条件时不重新执行 `onMeasure`。这使 layout 请求可以到达根节点，但实际
重新测量的范围仍可以很小。

对 go-view 的要求：

- 每个 View 缓存最近约束的结果，并按约束键索引，而不是只有一个 `measured bool`。
- ViewGroup 支持显式重布局边界。
- 子节点变化在约束不变时不得强制父级重新测量所有兄弟节点。
- 父级只传播 “layout 可能变化”，最终测量范围由约束和缓存决定。
- 布局结果变化后，对旧 bounds 和新 bounds 都产生 damage。

### 5. 减少无效节点、无效绘制和不透明区域

Android 的 View 系统还包含多种降本机制：

- `skipInvalidate` 避免不可见或无需重绘的 View 产生失效。
- `setWillNotDraw(true)` 避免无自身绘制的 ViewGroup 执行不必要的背景绘制。
- `quickReject` 跳过裁剪区域外的子树。
- `isOpaque` 帮助父级减少透明合成和重复绘制。
- `setLayerType` 为特定动画或昂贵子树建立硬件层或软件位图缓存。

对 go-view 的要求：

- ViewGroup 没有背景、边框和自身内容时不能生成空绘制命令。
- 被裁剪的子树必须在进入记录器前快速剔除。
- 不透明区域应参与 damage 合并和背景消除。
- 场景树结构复用不能依赖默认创建纹理层。

### 6. FrameMetrics 按阶段定位瓶颈

Android 37 的 `FrameMetrics` 主要阶段包括：

```text
UNKNOWN_DELAY_DURATION
INPUT_HANDLING_DURATION
ANIMATION_DURATION
LAYOUT_MEASURE_DURATION
DRAW_DURATION
SYNC_DURATION
COMMAND_ISSUE_DURATION
SWAP_BUFFERS_DURATION
TOTAL_DURATION
GPU_DURATION
DEADLINE
```

判断是否 jank 不能只看总耗时，而要看 `TOTAL_DURATION` 是否超过目标帧的
`DEADLINE`，以及超时发生在哪个阶段。

go-view 使用同类 `FrameTelemetry` 输出阶段、缓存、damage 和 jank 数据。

### 7. Compose 的关键是依赖图，不是 DSL

Compose 将 UI 工作拆为：

```text
Composition
  → Layout
  → Draw
```

运行时记录状态读取与组合 scope 的依赖。状态变化后，只让依赖它的 scope 重新执行；
layout 和 draw 继续按各自读取的状态决定是否执行。

Compose 的其他关键机制包括：

- 稳定类型和 skipping 避免参数未变时重复执行。
- `remember` 保留昂贵结果。
- `derivedStateOf` 只传播派生结果变化。
- 延迟状态读取，使只在 draw 使用的状态不必触发 composition 或 layout。
- Lazy 列表只组合、测量和绘制视口附近的 item。
- `key` 保持 item 身份。
- `contentType` 避免不同内容类型错误复用。
- `graphicsLayer` 隔离 transform 和 alpha。

go-view 不需要 Compose DSL，但需要相同的依赖和阶段语义。

### 8. 列表把数据工作与 View 工作分开

Android 列表优化的核心是：

- 按类型回收 ViewHolder，避免重复创建 View。
- 稳定 ID 保持滚动锚点、焦点和动画身份。
- DiffUtil 和 payload 只更新变化项。
- 预取下一屏数据或资源。
- 离开视口的请求取消或降级。
- 最终 View 绑定仍在 UI 线程完成。

对 go-view 的要求：

- 预取数据、图片和文本 shaping，不预取可变的 View 树。
- 预取结果是线程安全资源，进入可视区后再在显示帧中绑定。
- 快速滚动时，距离越远、方向越旧的任务优先级越低。
- `KeyedDiff` 的计算结果应直接转换成列表通知，而不是要求每个调用方手写映射。

### 9. 文字、图片和稳态分配

Android 的绘制热路径不仅减少调用次数，也尽量避免持续创建临时对象：

- 文本 shaping、换行和字形栅格结果会缓存并复用。
- 图片按目标尺寸解码，避免把超大原图长期留在纹理或 Bitmap 缓存中。
- 离屏图片请求可以取消或降低优先级。
- 绘制过程复用 Canvas 状态、Paint 和临时矩形。
- 缓存都有大小预算，不能只增加缓存而缺少淘汰。

对 go-view 的要求：

- 文字 shaping 结果按字体、字号、文本、约束和 density 缓存。
- 图片按物理像素目标尺寸加载，尺寸变化时取消旧请求。
- SceneNode record 使用可复用命令缓冲，避免每帧创建新切片。
- 布局、damage 合并和场景组装复用 scratch buffer。
- Glyph cache、图片缓存和纹理层分别统计预算与淘汰。
- 预热后的 scheduler、layout 和 scene assembly 不应产生未解释的堆分配。

## go-view 实现

### 实现帧路径

```text
RefreshQueue.Take
  → processStates
  → processDirtyViews
  → layoutNow
  → drawNow
  → build immutable SceneTree snapshot
  → publish FrameScene
  → SceneMailbox
  → renderer replay / encode / present
```

### 已经具备的能力

| 能力 | 当前实现 | 评价 |
|---|---|---|
| 刷新合并 | `RefreshQueue` | 合并四级失效请求 |
| 最新帧替换 | `SceneMailbox` | Windows scene renderer 和 macOS Metal 已使用 |
| 局部 damage | Dirty Regions | 支持多矩形合并和 partial 标志 |
| 本地节点命令缓存 | `renderNode` | 只重录失效节点的 `drawSelf` |
| 层级场景缓存 | SceneNode snapshot | clean subtree copy-on-write |
| 后台状态提交 | `State[T]` | equality、最新值和四级 reader |
| 布局作用域 | `SetRelayoutBoundary` | 无约束变化的兄弟分支不重测 |
| 虚拟列表 | `VirtualListView` | overscan、回收池、稳定 ID、payload |
| 预取 | `PrefetchAdapter` | 方向、范围、context 取消和统计 |
| keyed diff | `KeyedDiff.ApplyTo` | 增删改移直接映射通知 |
| 帧遥测 | `FrameTelemetry` | 阶段、节点、damage、jank |
| 异步取消 | `RunWithCtx` 和各生命周期 Context | 应用、Window、Worker 可整体取消 |

## 统一架构

完整性能模型由六个部分组成：

```text
FrameScheduler
  ├── StateGraph
  ├── InvalidationGraph
  ├── LayoutTree
  ├── SceneTree
  └── FrameTelemetry
        ↓
 FrameScene（不可变场景快照）
        ↓
  latest-wins RenderMailbox
        ↓
   replay / encode / present
```

### FrameScheduler

Window 只保留一个待提交帧：

```text
pending input/animation/state/layout/draw flags
```

一帧执行内容：

1. 合并输入和动画结果。
2. 提交最新状态。
3. 传播失效等级。
4. 在约束变化的分支执行 measure/layout。
5. 更新失效率低的 SceneNode。
6. 组装并发布新的 FrameScene。
7. 记录阶段耗时和 deadline。

帧执行期间新增的变化只能进入下一帧。

### StateGraph

`State[T]` 是独立、并发安全的最新值对象：

```text
State[T]
  ├── value
  ├── version
  ├── equality
  └── readers: composition/layout/property/draw
```

状态写入只更新值和版本。FrameScheduler 在帧提交时找到依赖它的 scope：

- 没有可见值变化：零失效。
- property reader 变化：更新父 composition 中的 placement，不重录本地命令。
- draw reader 变化：重新记录该节点。
- layout reader 变化：进入布局失效传播。
- composition reader 变化：重新构建对应 View 子树。

状态相等判断在写入时执行，而不是在绘制时执行。

### InvalidationGraph

每个 View 或逻辑 scope 使用四个独立失效级别：

```text
compositionDirty
layoutDirty
propertyDirty
drawDirty
```

传播规则：

- drawDirty 标记节点和 damage，不设置父节点 layoutDirty。
- propertyDirty 更新 placement/composition，不重新录制本地命令。
- layoutDirty 向最近重布局边界传播。
- compositionDirty 使节点 composition 和场景引用失效。
- 任何干净的父级都不应因为子级 drawDirty 重新执行自己的 `drawSelf`。

### LayoutTree

布局结果带约束键和 generation：

```text
measureKey:
  widthSpec
  heightSpec
  density
  contentVersion
  styleVersion
```

布局流程：

- constraint 未变化且节点未强制布局时直接复用测量结果。
- 子节点 contentVersion 变化但约束未变时，只询问该节点是否需要新尺寸。
- 父级只在约束或自身布局算法输入变化时重新测量其他子节点。
- 重布局边界阻止 layoutDirty 无限向根传播。
- layout 完成后比较旧 bounds 和新 bounds，二者都加入 damage。

### SceneTree

SceneNode 替代当前“单 View 本地命令缓存 + 整帧扁平命令”的组合。

每个 SceneNode 包含：

```text
localCommands
overlayCommands
children
absoluteBounds
padding
contentClip
```

规则：

- 本地命令未失效时复用。
- 子节点 composition 未失效时复用。
- translation 等位置变化只重建父 composition，不重录子节点本地命令。
- 干净子树由父 composition 直接引用，不再递归展开。
- SceneNode 对外只暴露不可变快照。
- UI 线程更新时创建新 generation，脏路径 copy-on-write，干净子树继续共享。
- FrameScene 持有根节点快照的引用、damage、generation 和目标显示参数。
- renderer 只读取 FrameScene 及其不可变 SceneNode，不读取 View 树或可变场景状态。
- 需要扁平命令的后端在 renderer 线程展开快照，避免 UI 线程重复复制整棵树。

### FrameTelemetry

实现的 go-view 阶段：

```text
state_commit
measure
layout
record
scene_assemble
replay
total
deadline
```

平台 renderer 的 sync、encode 和 present 继续由现有 `GOUI_FRAME_STATS` 日志补充；
它们不属于 UI 线程帧对象，避免把跨线程时间错误计入 UI 阶段。

`FrameTelemetry` 同时携带：

```text
layout count
composition count
recorded node count
reused node count
scene command count
damage area
damage ratio
full redraw reason
jank
```

SceneMailbox 的替换次数、列表预取计数、holder 回收、场景缓存和文字测量缓存通过
各自统计接口读取。帧是否 jank 由 `total > deadline` 判断，阶段数据用于定位根因。

## 替换结果

旧路径已经替换为：

| 当前路径 | 新路径 |
|---|---|
| `DisplayState` apply 适配层 | 底层统一使用 `StateGraph` reader |
| `RefreshKind{Layout, Draw}` | composition/layout/property/draw 四级失效 |
| 每帧遍历完整 View 树 | `SceneTree` 层级 composition |
| `renderNode` 只缓存自身命令 | SceneNode 保存自身命令和子节点引用 |
| 扁平 FrameScene 命令数组 | FrameScene 引用不可变 SceneNode 快照 |
| `RequestLayout` 全窗口升级 | relayout boundary 和约束缓存 |
| 显式层缓存决定复用 | SceneTree 默认复用，不创建额外纹理层 |
| 列表只依赖 overscan | 数据/资源预取协议和离屏取消 |
| `PaintTiming` | 完整 FrameTelemetry |

### 核心不变量

当前实现必须始终满足：

1. 没有可见状态变化时不生成场景。
2. draw-only 变化时 `layout_count == 0`。
3. property-only 变化时 `recorded_node_count == 0`。
4. 单文本节点变化时，其他节点不重新记录。
5. 一次显示帧最多执行一次 traversal。
6. 一次显示帧最多发布一个待渲染最新场景。
7. layout damage 同时覆盖旧 bounds 和新 bounds。
8. 干净父节点不会因为子节点 drawDirty 重新记录自身。
9. 列表预热后正常滚动不重复创建同类型 ViewHolder。
10. 预取任务不直接创建或修改 View。
11. 所有缓存都有预算或容量上限；可命中缓存暴露相应统计。
12. Headless 输出与原生 renderer 使用同一 SceneTree。
13. UI 线程阶段的工作不能通过移到后台伪装成性能改善。
14. benchmark 必须报告 `allocBytesPerFrame`，固定路径的分配回归可被定位。
15. renderer 在另一线程消费场景期间，不会读取任何可变 View 或 SceneNode。

## 已删除的旧路径

- 核心状态模型不再使用 `apply(T)`；`DisplayState` 仅保留为 draw-bound 适配层。
- 删除 `RefreshKind` 只有 Layout/Draw 两级的做法。
- 删除 layout 失效默认升级为全窗口重绘。
- 删除每帧把完整内容树重新展开成扁平命令的路径。
- 删除把 Layer Cache 当作主要复用机制的路径。
- 删除调用方手动把 `KeyedDiff` 映射成列表通知的模式。
- 删除只有总耗时和命令数量的帧统计。

## 基准和约束

现有场景：

- `document`：大量静态文本，验证场景复用和文字 shaping。
- `grid`：大量子节点，验证布局、裁剪和短路。
- `partial`：单节点持续变化，验证 damage 和局部记录。

新增场景：

- `list`：快速滚动、混合 contentType、稳定 ID、异步图片和取消。
- `property-animation`：只运行 transform/alpha 动画。
- `state-burst`：一帧内多次写状态。
- `layout-scope`：单个子节点改变尺寸。
- `deep-tree`：深层 ViewGroup 和层级 composition。
- `overdraw`：重叠不透明背景和浮层。

每项必须同时报告：

```text
input
state_commit
composition
measure
layout
record
scene_assemble
sync
encode
present
total
deadline
layout_count
recorded_nodes
reused_nodes
damage_ratio
full_redraw_reason
scene_replaced
holder_create
holder_bind
holder_reuse
prefetch_submitted
prefetch_cancelled
allocations
```

当前 benchmark JSON 已输出 `p50Us`、`p95Us`、`p99Us`、`jankFrames`、
`fullRedrawFrames`、`avgDamageRatio`、`avgLayoutUs`、`avgRecordUs`、
`avgRecordedNodes`、`avgReusedNodes`、`allocBytes` 和
`allocBytesPerFrame`。其余阶段由 `FrameTelemetry` 提供。

测试要求：

- 同场景至少运行多次，报告 p50、p95、p99 和最大值。
- 先按平台、DPI、窗口尺寸和 renderer 分组，再做比较。
- 图像结果必须与完整重录路径一致。
- Headless 使用 `ManualAnimationClock` 验证帧顺序。
- race 覆盖状态写入、场景快照发布、图层缓存和预取取消。

## 明确禁止

- 在后台 goroutine 直接修改 View、焦点、布局或原生 Window。
- 用逐帧定时器绕过 FrameScheduler。
- 每个子控件变化都调用全窗口 layout。
- 默认给所有树节点创建纹理层。
- 把 GPU renderer 当作自动解决 UI 线程瓶颈。
- 在没有阶段指标的情况下只优化平均帧时间。
- 为了性能破坏裁剪、透明度、焦点、无障碍或滚动语义。
- 为了保留旧 API 而维持两套失效和缓存系统。

## Android 参考

- Android 37 SDK source: `android.view.Choreographer`
- Android 37 SDK source: `android.view.ViewRootImpl`
- Android 37 SDK source: `android.view.View`
- Android 37 SDK source: `android.view.ViewGroup`
- Android 37 SDK source: `android.graphics.RenderNode`
- Android 37 SDK source: `android.view.ThreadedRenderer`
- Android 37 SDK source: `android.view.FrameMetrics`
- [Rendering performance](https://developer.android.com/topic/performance/rendering)
- [Render frame metrics](https://developer.android.com/topic/performance/vitals/render)
- [Compose performance best practices](https://developer.android.com/develop/ui/compose/performance/bestpractices)
- [Compose phases](https://developer.android.com/develop/ui/compose/phases)
- [Improve layout performance](https://developer.android.com/develop/ui/views/layout/improving-layouts)

## 相关文档

- [Retained View 与布局](view.md)
- [显示帧与异步](async-and-frames.md)
- [渲染与 FrameScene](rendering.md)
- [Headless 与测试](headless-and-testing.md)
