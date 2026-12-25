# Retained View 与布局

## Retained View

View 创建一次后长期保留。Setter 修改状态，布局和绘制由显示帧统一提交。

```go
label := view.NewTextView(ctx, "Count: 0")
label.SetText("Count: 1")
```

Setter 不直接绘制。多个状态更新在同一显示帧合并。

## ViewRef 与自定义 View

内置控件都是 `ViewRef`。自定义 View 实现一个或多个内容接口：

```go
type Measurer interface {
	MeasureContent(v *view.View, c view.Canvas,
		width, height view.MeasureSpec) view.Size
}

type Layouter interface {
	LayoutContent(v *view.View, bounds view.Rect)
}

type Drawer interface {
	DrawContent(v *view.View, c view.Canvas, bounds view.Rect)
}

type OverlayDrawer interface {
	DrawOverlay(v *view.View, c view.Canvas, bounds view.Rect)
}
```

创建：

```go
custom := view.NewCustomView(ctx, myComponent)
root.AddView(custom)
```

## 基础布局

### FrameLayout

层叠布局，通过 Gravity 定位子 View。

```go
root := view.NewFrameLayout(ctx)
root.AddView(child, view.LayoutParams{
	Width:   120,
	Height:  80,
	Gravity: view.GravityCenter,
})
```

### LinearLayout

单轴布局。

```go
root := view.NewLinearLayout(ctx, view.Vertical)
root.SetGap(12)
root.Padding(24)

root.AddView(title)
root.AddView(content, view.LayoutParams{
	Weight: 1,
	Height: view.MatchParent,
})
```

### FlexLayout

提供接近 CSS Flexbox 的布局模型：行/列方向、换行、主轴分布、交叉轴对齐、`gap`、
`order`、`flex-grow`、`flex-shrink`、`flex-basis` 和 `align-self`。子项通过
`LayoutParams.Flex` 或 `SetFlex` 配置，尺寸可以使用 `SetWidth`、`SetMinimumWidth`、
`SetMaximumWidth` 及对应的 Height 变体。

```go
root := view.NewFlexLayout(ctx).
	SetDirection(view.FlexColumn).
	SetJustifyContent(view.JustifySpaceBetween).
	SetAlignItems(view.Center).
	SetGap(16)

toolbar := view.NewFlexLayout(ctx).
	SetDirection(view.FlexRow).
	SetWrap(view.FlexWrapOn).       // 宽度不足时自动换行，不叠在一起
	SetAlignItems(view.Center).
	SetColumnGap(12)
toolbar.AddView(title, view.LayoutParams{
	Flex: view.FlexItemParams(1, 1, 320), // grow / shrink / basis
})
toolbar.AddView(actions, view.LayoutParams{
	Flex: view.FlexItemParams(0, 0, view.FlexBasisAuto),
})
```

`FlexWrapOn` 按每项的假设主轴尺寸分行，行内再分配增长/收缩空间；增长到
`MaxWidth`（或 `MaxHeight`）后冻结该项并把余量分给其它可增长项，收缩到
`MinWidth`（或 `MinHeight`）后停止收缩并把剩余缺口分给其它可收缩项。这避免了
“测量宽度与实际约束宽度不一致”造成的重叠或意外留白。固定操作的控件可使用
`Shrink:0`，可伸缩的标题/进度区使用正 `Grow` 和显式 `Basis`，容器高度由换行后的
实际内容测量，不要给可换行容器写死单行高度。

### GridLayout

```go
grid := view.NewGridLayout(ctx).
	SetColumns(
		view.GridFractionTrack(1),
		view.GridFractionTrack(2),
	).
	SetRows(
		view.GridAutoTrack(),
		view.GridAutoTrack(),
	).
	SetGap(12)

grid.AddView(card, view.LayoutParams{Width: view.MatchParent})
card.SetGrid(row, column, rowSpan, columnSpan)
```

轨道可用 `GridFixedTrack`、`GridFractionTrack`、`GridAutoTrack`、
`GridMinMaxTrack`、`GridRepeatTrack`、`GridAutoFillTrack` 和
`GridAutoFitTrack` 声明。`SetDense(false)` 选择按文档顺序的稀疏排列；
`SetGridArea` 与 `gridAreas` XML 区域声明共享同一套跨格放置。轨道解析
按轴、约束和配置版本缓存，修改轨道声明会使缓存失效。

嵌套 Grid 可以让子 Grid 直接复用父 Grid 已解析的列尺寸和对齐间距：

```go
nested := view.NewGridLayout(ctx).
	SetSharedParentColumns(2, 2) // 与父 Grid 的第 2 至第 3 列对齐
```

XML 使用 `gridParentColumns="2,2"`。父 Grid 的列尺寸先完成解析，子 Grid
的列使用相同宽度和间距；越界声明通过 `LastLayoutError()` 返回配置错误，
不会静默退回另一套列宽。

### ScrollView

```go
scroll := view.NewScrollView(ctx)
scroll.Fill()
scroll.AddView(content)
```

`ScrollView` 负责裁剪、X/Y 滚动位置、滚轮、键盘、滚动条和嵌套滚动传播。
保留原有的 `ScrollTo(y)`／`ScrollBy(dy)`，双轴操作使用：

```go
scroll.SetScrollAxes(view.ScrollAxisBoth)
scroll.ScrollToPosition(120, 80)
scroll.SmoothScrollTo(240, 360)
scroll.SetScrollPhysics(view.ScrollPhysics{
	Inertia:        true,
	Deceleration:   7,
	SettleDuration: 500 * time.Millisecond,
	SnapInterval:   80,
	SnapPointsX:    []float32{0, 120, 240},
	SnapPointsY:    []float32{0, 80, 160},
})
scroll.Fling(900, 0)
```

`ScrollRegion` 保存视口、内容范围、当前偏移、最大偏移、惯性参数和吸附点，
布局与绘制始终读取同一份范围。方向键按 `ScrollStep` 移动，`PageUp`／
`PageDown` 使用视口大小的 80%，`Home`／`End` 作用于主方向。嵌套容器余量会传给
外层的 `NestedScrollHost`。

内容尺寸变化时，`ScrollRegion.UpdatePreservingAnchor` 可以指定一段内容坐标与
它在视口中的相对位置，从而在内容向前插入或增长后保持该可见锚点。滚动区域在
用户已经位于底部或右端时也使用同一语义：旧边缘在新范围内保持原视口位置，
新增在末尾的内容不会把旧内容顶出锚点。

默认不接管内容区域的鼠标拖动，以保留子控件点击。设置 `SetPanEnabled(true)`
或 `scrollPan="true"` 后可以拖动内容；释放时根据速度继续惯性滚动或吸附：

```xml
<ScrollView
    view:scrollAxes="both"
    view:scrollStep="40dp"
    view:scrollPan="true"
    view:scrollInertia="true"
    view:scrollDeceleration="7"
    view:scrollFlingMin="100dp"
    view:scrollFlingMax="6000dp"
    view:scrollSettle="520ms"
    view:scrollSnapInterval="80dp"
    view:scrollSnapX="0dp;120dp;240dp"
    view:scrollSnapY="0dp;80dp;160dp">
    ...
</ScrollView>
```

`orientation="horizontal"` 保留为单轴简写。`scrollAxes` 接受
`vertical`、`horizontal`、`both` 和 `none`。这些属性与 ViewConfig 使用同一解析
结果；`TreeXML` 会输出当前实际生效的滚动配置。

需要限制 layout 失效范围时，把约束稳定的容器标记为重布局边界：

```go
panel.SetRelayoutBoundary(true)
panel.SetSize(600, 400)
```

边界以上的祖先只保留 layout 传播，不强制重新测量无关兄弟分支。

## 尺寸

```text
view.WrapContent   内容尺寸
view.MatchParent   填充父级内容区
正数               固定 DIP
```

约束优先于内容偏好：

```go
child.SetMinimumWidth(120)
child.SetMinimumHeight(40)
child.SetLayoutParams(view.LayoutParams{
	Width:  320,
	Height: 40,
})
```

### 相对长度

布局请求和尺寸约束使用 `view.Length` 表示。现有 `float32`/DIP API 保持不变：

```go
child.SetLayoutSize(
	view.Percent(50),              // 父级内容区宽度的 50%
	view.WindowHeightPercent(60),  // 窗口客户区高度的 60%
)
child.SetMaximumWidthLength(view.Percent(80))
child.SetAspectRatio(16.0 / 9.0)
```

XML 中使用相同语义：

```xml
<View
    view:layout_width="50%"
    view:layout_height="60%wh"
    view:minWidth="160dp"
    view:maxWidth="80%"
    view:aspectRatio="16/9" />
```

- `%`：相对包含布局同一轴的内容区。
- `%ww`：相对 Window 客户区宽度。
- `%wh`：相对 Window 客户区高度。
- `dp` 或不带单位的数值：固定 DIP。

窗口尺寸变化后，百分比会随下一次布局重新解析。设置宽高比时，只固定一个轴会
推导另一个轴；两个轴都显式固定时，显式尺寸优先。

### 定位、层序与排列顺序

普通子项继续参与父布局。需要脱离正常布局空间时，可以设置定位方式：

```go
overlay.SetPositionMode(view.PositionWindow)
overlay.SetPositionOffsets(
	view.Length{}, view.Length{},
	view.DIP(20), view.DIP(16),
)
overlay.SetLayerOrder(10)
```

XML 使用相同语义：

```xml
<View
    view:layout_position="window"
    view:layout_left="24dp"
    view:layout_top="20%"
    view:layout_layer="10" />
```

定位方式：

| 模式 | 行为 |
|---|---|
| `flow` | 参与父布局，默认模式 |
| `independent` | 不占父布局空间，相对最近定位区域放置 |
| `window` | 相对 Window 客户区放置，不随内部布局祖先移动 |
| `scroll_clamped` | 位于滚动可视区内时暂时固定 |

根内容默认是定位区域。其他 View 可通过 `SetPositionArea(true)` 或
`layout_positionArea="true"` 建立新的定位区域。

左右同时指定且宽度未显式固定时，宽度由两边偏移推导；上下同时指定时同理。
宽度或高度已经显式固定时，显式尺寸优先。

`SetLayerOrder`／`layout_layer` 只改变绘制和命中顺序；`SetArrangementOrder`／
`layout_order` 只改变 Flex 和 Grid 的排列顺序。两者都不改变 View 树的父子关系。

## 背景、边框与阴影

View 支持按声明顺序绘制的背景层：

```go
panel.SetRadius(16)
panel.SetBackgroundLayers(
	view.ColorBackground{Color: view.RGB(255, 255, 255)},
	view.LinearGradientBackground{Gradient: &view.LinearGradient{
		From: view.Point{X: 0, Y: 0},
		To:   view.Point{X: 0, Y: 120},
		Stops: []view.GradientStop{
			{Offset: 0, Color: view.RGBA(37, 99, 235, 0.20)},
			{Offset: 1, Color: view.RGBA(37, 99, 235, 0)},
		},
	}},
	view.ImageBackground{
		Image:     badge,
		ScaleType: view.ImageScaleFit,
		Alpha:     0.8,
	},
)
```

`ImageBackground` 支持适应、填充、拉伸、居中和平铺。背景层列表优先于旧
`background` 纯色；重新调用 `SetBackgroundColor` 会恢复单色背景。
`RadialGradientBackground` 和 `AngularGradientBackground` 使用相同的渐变停靠点，
分别支持中心半径和起始角度。

背景也可以通过 `drawable/*.xml` 声明：

```xml
<!-- drawable/panel.xml -->
<background>
    <color value="@color/panelSurface" />
    <linearGradient from="0%,0%" to="100%,100%">
        <stop offset="0%" color="#332563EB" />
        <stop offset="100%" color="#002563EB" />
    </linearGradient>
    <radialGradient center="50%,50%" radius="50%">
        <stop offset="0" color="#33FFFFFF" />
        <stop offset="1" color="#00FFFFFF" />
    </radialGradient>
    <angularGradient center="50%,50%" startAngle="45">
        <stop offset="0" color="#FF00FF00" />
        <stop offset="1" color="#FFFF0000" />
    </angularGradient>
</background>
```

布局中通过 `view:background="@background/panel"` 使用。`image` 层支持
`src="@drawable/name"`、`scaleType`、`repeat`、`alpha`、百分比 `position` 和
`crop="left,top,right,bottom"` 百分比裁剪框。裁剪在应用背景层时生成保留图片，
例如 `crop="25%,0%,75%,100%"`。背景资源的颜色可以是字面颜色或
`@color/name`；动态 Theme attr 颜色暂不进入静态 drawable。

背景、圆角、边框和阴影可以组合为一个 surface 资源：

```xml
<!-- drawable/card.xml -->
<surface>
    <color value="@color/panelSurface" />
    <corners
        topLeftX="16dp" topLeftY="16dp"
        topRightX="16dp" topRightY="16dp"
        bottomRightX="4dp" bottomRightY="4dp"
        bottomLeftX="4dp" bottomLeftY="4dp" />
    <border width="1dp" color="#ff94a3b8" />
    <shadow offsetY="6dp" blur="18dp" spread="2dp" color="#3d0f172a" />
</surface>
```

布局通过 `view:surface="@surface/card"` 应用。`border` 支持统一 `width`/`color`
和 `leftWidth`、`topWidth`、`rightWidth`、`bottomWidth` 及对应颜色，也支持
`lineStyle="solid|dashed|dotted"`、`dash`、`gap`。`shadow` 可以重复声明，支持偏移、模糊、扩散、颜色和
`inset`。边框默认向内绘制；`position="outside"`（或 `outside="true"`）把边框画在
View 外侧，并会根据四边宽度扩展圆角外轮廓。

独立边框和四角半径使用 `BoxBorder`：

```go
panel.SetBoxBorder(&view.BoxBorder{
	Edges: view.BorderEdges{
		Widths: view.Insets{Left: 3, Top: 2, Right: 1, Bottom: 1},
		Colors: view.BorderColors{
			Left:  view.RGB(37, 99, 235),
			Top:   view.RGB(15, 23, 42),
			Right: view.RGB(148, 163, 184),
			Bottom: view.RGB(148, 163, 184),
		},
	},
	Radii:   view.UniformCornerRadii(12),
	Outside: true,
})
```

表面本身可以使用四角独立曲率：

```go
panel.SetCornerRadii(view.CornerRadii{
	TopLeftX: 18, TopLeftY: 18,
	TopRightX: 18, TopRightY: 18,
	BottomRightX: 4, BottomRightY: 4,
	BottomLeftX: 4, BottomLeftY: 4,
})
```

纯色填充使用独立圆角路径精确绘制。依赖裁剪的渐变、图片和边框会优先使用
Canvas 的独立圆角能力；没有该能力的渲染器保守使用最大统一圆角，避免把直角
区域错误暴露出来。

显式阴影与 elevation 分离：

```go
panel.SetShadows(
	view.Shadow{
		OffsetX: 0,
		OffsetY: 6,
		Blur:    18,
		Spread:  2,
		Color:   view.RGBA(15, 23, 42, 0.24),
	},
	view.Shadow{
		OffsetY: 1,
		Blur:    3,
		Inset:   true,
		Color:   view.RGBA(15, 23, 42, 0.18),
	},
)
```

阴影范围自动进入 View 的视觉边界、脏区与场景缓存。当前多层背景覆盖纯色、
线性/径向/角度渐变和图片，并支持完整的声明式 surface 资源。外描边同样会扩展
视觉边界和脏区，避免偏移到 View 外侧后留下截断边缘。

### 裁剪策略

View 默认按父级内容区裁剪子节点，可以分别控制两个轴：

```go
panel.SetOverflowAxes(view.OverflowVisible, view.OverflowHidden)
```

`OverflowVisible` 允许该轴上的后代绘制并命中到父级边界之外；
`OverflowHidden` 使用父级内容区裁剪。这两个模式进入场景快照，因此绘制与点击
使用同一结果。支持单轴裁剪的 Canvas 只会限制指定轴；缺少该能力的渲染器会
保守地同时裁剪两个轴，避免泄漏未裁剪像素。

任意路径可以作为子节点裁剪区域：

```go
clip := view.NewPath().
	MoveTo(0, 0).
	LineTo(120, 0).
	LineTo(0, 120).
	Close()
panel.SetClipPath(clip)
```

路径坐标相对于 View 内容区，传入后会复制成不可变配置。Headless 软件 Canvas
使用像素遮罩精确裁剪；没有路径裁剪能力的平台回退到路径外接矩形，优先避免
越界绘制，并提供能力查询供调用方决定是否使用。

子节点也可以按圆角裁剪，独立四角半径与表面圆角使用同一归一化规则：

```go
panel.SetClipRadius(16)
panel.SetClipRadii(view.CornerRadii{TopLeftX: 24, TopLeftY: 24})
```

圆角裁剪进入场景快照，绘制与命中测试共享同一边界；单轴 `OverflowVisible`
开启时仍保留该轴不裁剪的语义。XML 可使用 `view:clipRadius="16dp"`。

## 内容滤镜与背景模糊

View 支持按声明顺序执行内容滤镜和背景模糊。可用操作包括：

- `Blur`：模糊半径，单位为 DIP。
- `Brightness`、`Contrast`、`Saturation`：`-1..1` 的偏移量，零值不改变颜色。
- `Grayscale`、`Sepia`：`0..1` 的强度。
- `HueRotate`：色相旋转角度。

```go
panel.SetFilters(
	view.Filter{Blur: 4},
	view.Filter{Contrast: 0.08},
)
panel.SetBackdropFilters(
	view.Filter{Blur: 18},
	view.Filter{Saturation: 0.15},
)
```

内容滤镜隔离 View 自身及其子树，再对完整结果执行滤镜。背景、边框、阴影和子节点
一起参与合成，模糊扩散范围会进入该 View 的滤镜边界。背景滤镜只读取该 View 后方
已经合成的像素，不会对 View 自身内容着色，并受 View 尺寸、圆角、父级裁剪和
滚动裁剪限制。

滤镜可以作为值资源复用并绑定到 Style：

```xml
<!-- values/filters.xml -->
<resources>
    <filter name="glass">
        <blur radius="18dp" />
        <saturation amount="0.15" />
        <brightness amount="0.04" />
    </filter>
</resources>
```

```xml
<View
    view:filter="@filter/glass"
    view:backdropFilter="@filter/glass" />
```

布局属性也接受一次性解析的紧凑写法：
`blur:18dp;saturation:0.15;brightness:0.04`。资源引用和紧凑写法在 inflate 或
ViewConfig 应用时校验；负模糊半径、越界强度、未知操作和缺失资源会返回配置错误。
`@null` 清除滤镜。

Surface 资源可以绑定滤镜或直接内联操作：

```xml
<surface>
    <color value="#b3ffffff" />
    <corners topLeftX="16dp" topLeftY="16dp"
        topRightX="16dp" topRightY="16dp"
        bottomRightX="16dp" bottomRightY="16dp"
        bottomLeftX="16dp" bottomLeftY="16dp" />
    <contentFilter ref="@filter/glass" />
    <backdropFilter>
        <blur radius="18dp" />
        <saturation amount="0.15" />
    </backdropFilter>
</surface>
```

`SupportsContentFilters` 和 `SupportsBackdropFilters` 可查询 Canvas 能力。
`FrameScene.RequiredCapabilities()` 返回场景需要的滤镜能力，
`FrameScene.UnsupportedCapabilities()` 返回当前渲染路径无法执行的能力；调用方
不会把降级结果误认为完整效果。重放到另一种 Canvas 前可以调用
`FrameScene.UnsupportedCapabilitiesFor(canvas)` 检查目标能力。WebView 和原生
Surface 不属于 Canvas 像素命令，因此包含它们的内容滤镜会通过
`NativeSurfaceFilters` 明确报告为不可完整执行。保留场景缓存和重放分别保存滤镜
参数、边界与能力要求。使用软件 Canvas 的 Headless 提供确定性参考实现；需要
离屏采样的帧会完整重绘，避免局部重绘边缘缺少模糊所需的相邻像素。多个背景模糊
按场景顺序在各自的裁剪和临时副本中执行，后绘制的背景层可以读取前面已经合成的
结果，但不会把滤镜像素写到自身边界之外。

## 高级合成

### 遮罩、混合模式和自定义着色

View 可以声明路径遮罩、亮度遮罩，并在隔离图层后与父级合成：

```go
badge.SetBlendMode(view.BlendOverlay)
badge.SetMask(&view.ViewMask{
	Path:   view.NewPath().MoveTo(0, 0).LineTo(120, 0).LineTo(60, 80).Close(),
	Invert: false,
})
banner.SetMask(&view.ViewMask{Luminance: maskImage, Opacity: 0.9})
panel.SetShader(&view.CustomShader{Operations: []view.ShaderOperation{
	{Kind: view.ShaderVignette, Strength: 0.5, Radius: 40},
	{Kind: view.ShaderTint, Strength: 0.2, Color: view.RGB(0, 0, 0)},
}})
```

- `BlendMode` 支持 `normal`、`multiply`、`screen`、`overlay`、`softLight`、
  `hardLight`、`darken`、`lighten`、`difference` 和 `exclusion`，使用 W3C
  straight-alpha source-over 参考公式。
- 路径遮罩在 View 本地 DIP 坐标中按 even-odd 规则计算；亮度遮罩把图片映射到
  View 尺寸，用亮度乘源 alpha 得到覆盖率。两者可以同时设置，覆盖率取较小值，
  `Invert` 反转结果，`Opacity` 缩放覆盖率。命中测试和绘制使用同一遮罩结果。
- `CustomShader` 是由封闭操作集组成的声明式程序：`vignette`、`scanlines`、
  `pixelate`、`chromaticAberration` 和 `tint`。参数在提交时归一化，未知操作和
  非正强度会报配置错误；不执行任意脚本。
- 合成、遮罩或着色启用时 View 会建立隔离图层，图层内的背景模糊会先复制父级
  背景，再执行模糊、绘制、着色、遮罩和最终混合。保留场景指令包含这些设置，
  局部重绘时自动转为完整重绘。
- 路径遮罩、亮度遮罩、混合模式和着色分别通过 `FrameCapabilities` 的
  `PathMasks`、`LuminanceMasks`、`BlendModes`、`CustomShaders` 报告；Canvas
  可选接口是 `LayerCanvas`（`BeginLayer`/`EndLayer`）和 `ShaderCanvas`
  （`ApplyShader`）。Headless 软件 Canvas 是确定性参考实现。

### 斜切、三维变换与透视

`ViewTransform` 在平移、缩放、旋转和变换原点之外增加 `SkewX`、`SkewY`、
`RotateX`、`RotateY` 和 `Perspective`，对应 setter 为 `SetSkew`/`SetSkewX`/
`SetSkewY`、`SetRotateX`/`SetRotateY` 和 `SetPerspective`。角度单位为度，
`Perspective` 为相机距离 DIP，零表示关闭透视投影。动画属性名称为 `skewX`、
`skewY`、`rotateX`、`rotateY` 和 `perspective`，并参与 `SetAutoTransition`。

变换在二维 Skew/Scale/Rotation 后应用三维 X/Y 旋转与透视投影，最终形成 3x3
平面单应矩阵 `ProjectiveMatrix`。Canvas 实现 `TransformProjective` 可精确消费
透视矩阵；没有该能力时按原点处的仿射近似绘制，并在
`FrameCapabilities.ProjectiveTransforms` 报告降级。斜切本身是仿射变换，不需要
投影能力。场景快照保存投影矩阵，命中测试使用相同矩阵的局部仿射近似。

### XML 配置与平台降级矩阵

```xml
<View
    view:blendMode="multiply"
    view:maskPath="M0,0 L120,0 L60,80 Z"
    view:maskLuminance="@drawable/luminance_mask"
    view:maskInvert="false"
    view:maskOpacity="0.9"
    view:shader="vignette:0.5:40;tint:0.2:0:0:0:#000000"
    view:skewX="8"
    view:rotateY="18"
    view:perspective="600dp" />
```

`shader` 使用分号分隔多个操作，每个操作为
`kind[:strength[:radius[:frequency[:phase[:#color]]]]]`，在 inflate 时一次解析
并校验。以上属性同时加入容器响应规则允许集合。

| 能力 | Headless 软件 Canvas | 平台 Canvas（无对应可选接口时） |
|---|---|---|
| 内容/背景滤镜 | 完整像素参考实现 | 由 `FilterCanvas`/`BackdropFilterCanvas` 声明 |
| 路径/亮度遮罩、混合模式 | `LayerCanvas` 完整实现 | 不隔离合成，`BlendModes`/`PathMasks`/`LuminanceMasks` 报告不支持并保持普通绘制 |
| 受控自定义着色 | `LayerCanvas` + `ShaderCanvas` 参考实现 | 未实现时仍正常绘制原内容，`CustomShaders` 报告不支持 |
| 斜切与二维组合变换 | 完整仿射矩阵 | 所有 Canvas 通过 `Transform(Matrix)` 原生支持 |
| 三维旋转与透视 | `TransformProjective` 精确单应投影 | 无该接口时使用局部仿射近似，`ProjectiveTransforms` 报告不支持 |

`FrameScene.RequiredCapabilities()` 与 `UnsupportedCapabilities()` 覆盖上述全部
能力，`UnsupportedCapabilitiesFor(canvas)` 可在切换渲染目标前查询缺失项。无法
执行时不会静默伪造成功：场景照常保留几何和内容，但调用方能够明确得知哪些高级
合成效果已降级。

## 响应式资源

资源目录可以带窗口宽度、高度、night 和 Locale 限定符：

```text
layout/main.xml
layout-w600dp/main.xml
layout-w600dp-h400dp/main.xml
values/strings.xml
values-w600dp/strings.xml
values-w600dp-fr/strings.xml
values-w600dp-night/strings.xml
```

Inflate 时按当前 Window 客户区选择匹配资源。`w600dp` 与 `h400dp` 表示至少
达到该 DIP 阈值；同时满足时优先声明更多限定项的目录，同等条件下选择阈值更高
的规则。night 和语言/地区限定可以继续组合。选择结果在当前 inflate 使用的
Resources 副本中合并，基础资源表不会被改写。

通过 `Context.GetContentViewLayout` 安装的布局会记录选中的资源配置。窗口缩放、
主题或 Locale 变化只在跨越资源阈值时重新 inflate 一次；同一阈值范围内继续
调整尺寸不会重复创建 View。重新 inflate 会创建新树，因此应用状态应保存在
ViewModel、Bundle 或外部模型中。直接调用 `InflateLayout` 后再
`SetContentView` 保持调用方自行控制重建时机。

### 容器规则

需要按控件所在区域而不是窗口尺寸切换配置时，显式声明约束区域并安装规则：

```go
panel.SetConstraintArea(true)
card.SetContainerResponsiveRules(&view.ContainerResponsiveRuleSet{
	Default: view.ContainerResponsiveRule{
		Attributes: view.Attributes{"padding": "8dp"},
	},
	Rules: []view.ContainerResponsiveRule{{
		MinWidth:   320,
		Style:      "WideCard",
		Attributes: view.Attributes{"padding": "16dp"},
	}},
})
```

资源文件使用相同模型：

```xml
<!-- responsive/card.xml -->
<rules>
    <default background="#ffffff" padding="8dp" />
    <rule minWidth="320dp" maxWidth="599dp"
        style="@style/Card.Narrow" background="#f8fafc" />
    <rule minWidth="600dp" style="@style/Card.Wide" />
</rules>

<!-- layout/main.xml -->
<FrameLayout constraintArea="true" layout_width="match_parent">
    <View containerRules="@responsive/card" />
</FrameLayout>
```

规则匹配最近的已标记约束区域的稳定内容约束，而不是目标 View 或区域最终由
内容决定的尺寸。依赖当前像素宽度会振荡的规则应在内容测量前切换，同一区域尺寸
内只应用一次；不匹配任何条件时恢复显式的 `<default>`。规则只能修改通用布局、
背景边框、滤镜、文本继承属性和视觉变换，并通过完整基础快照恢复原值，不会插入
View，也不会替换对象身份。不支持的属性在加载规则时直接返回配置错误。

## 文本

```go
text := view.NewTextView(ctx, "Hello")
text.SetTextSize(18)
text.SetBold(true)
text.SetTextColor(view.Hex("#2563EB"))
text.SetGravity(view.GravityCenter)
```

文本换行与省略由布局和 Canvas 测量驱动。中英文混排依赖平台文字系统或 Headless
字体 fallback。

### 文本排版

TextView 支持按词、任意字符或整词保留换行，以及最大行数、截断/省略、空白处理、
大小写显示转换和垂直对齐：

```go
text.
	SetWrapMode(view.TextWrapWords).
	SetMaxLines(3).
	SetTextOverflow(view.TextOverflowEllipsis).
	SetWhitespaceMode(view.TextWhitespaceNormal).
	SetTextTransform(view.TextTransformUppercase).
	SetVerticalAlignment(view.TextVerticalCenter)
```

`TextWrapWords` 会在单词过长时按字符拆开；`TextWrapWholeWords`／
`textWrap="whole-words"` 保持整词，即使该词暂时超过可用宽度，再由裁剪或省略策略
处理超出部分。

显示转换只影响绘制，`GetText`、复制内容和选择结果仍保留源文本。

继承式文本样式包括：

```go
text.SetFontWeight(600)
text.SetFontFamilies("Inter", "Noto Sans SC", "sans-serif")
text.SetLetterSpacing(0.5)
text.SetItalic(true)
text.SetUnderline(true)
text.SetStrikeThrough(true)
text.SetLineHeight(22)
text.SetLineHeightMultiplier(1.5)
text.SetTextShadows(view.TextShadow{
	OffsetX: 1,
	OffsetY: 2,
	Color:   view.RGBA(0, 0, 0, 0.35),
})
```

固定行高和倍率行高二选一，后设置的有效值会覆盖前一种。`TextShadow.Blur` 在
Canvas 支持内容滤镜时通过离屏模糊执行；不支持时保留偏移和颜色降级，并在
FrameScene 能力查询中报告缺少内容滤镜。字体族在当前平台不可用时会回退到渲染器
默认字体；Headless 使用内置字体和配置的 fallback 字体。

`SetFontFamily` 保留为单字体和逗号分隔写法的兼容入口；
`SetFontFamilies` 接受明确的主字体与 fallback 顺序。Inflate 时列表会变为不可变
`FontFamilySet`，绘制和测量只读取数值列表，不重复解析字符串。平台在字体不可用时
按声明顺序尝试下一项；平台支持字形级处理时继续使用系统字形 fallback，最终仍
不可用时使用渲染器默认字体。

普通文本和带样式片段都按段落缓存排版结果，缓存键包含 Canvas、可用宽度、换行
模式、变换和完整测量属性。文本修改时未变化段落直接复用，
`TextLayoutCacheStats()` 返回最近一次布局的段落数和复用数；字体、宽度、片段
样式或换行配置变化会使对应段落失效。

XML 使用相同属性：

```xml
<TextView
    view:text="Hello"
    view:fontWeight="600"
    view:fontFamily="Inter, Noto Sans SC, sans-serif"
    view:letterSpacing="0.5dp"
    view:italic="true"
    view:underline="true"
    view:lineHeightMultiplier="1.5"
    view:textWrap="words"
    view:maxLines="3"
    view:textOverflow="ellipsis"
    view:textTransform="uppercase"
    view:textVerticalAlign="center"
    view:textShadow="1dp 2dp 0dp #59000000" />
```

需要同一行使用多种样式时使用 `TextSpan`：

```go
text.SetSpans([]view.TextSpan{
	{Text: "状态："},
	{
		Text: "已完成",
		Style: &view.TextStyle{
			Color:           view.Hex("#15803D"),
			Background:      view.RGBA(21, 128, 61, 0.12),
			FontWeight:      600,
			Underline:       true,
			BaselineOffset:  1,
		},
	},
})
```

片段样式可以是字体、字号、字重、斜体、前景/背景色、下划线、删除线和基线偏移。
片段参与换行和宽度计算；`GetText`、复制与选择范围始终使用拼接后的源文本，
自动生成的省略号不会进入源文本。`Style == nil` 的片段继承 TextView 当前样式。

多行文本的选择位置由实际排版结果生成：换行、空白折叠、显示转换、不同字号、
字距和省略号都不会改变源文本索引。点击、拖动和双击选择共享同一份字符映射。
绘制后可以通过 `TextLayoutMetrics()` 读取每行的文本、局部边界、基线、
ascent/descent、字符偏移、逐字符范围和源字符索引。`FontRuns` 给出一段可见文字
最终使用的字体族；Headless 能报告内置字体、显式 fallback 和系统缺字回退。
macOS 从 Core Text 的 glyph run 报告实际使用的 PostScript 字体名及对应源文本。
Windows 对可以确认直接使用的 ASCII 字体报告已解析结果，可能触发系统字体链接
的复杂脚本会以 `Resolved == false` 明确标记。没有字体诊断能力的渲染器也不会
把请求字体误报为最终字体。
从右到左文字和混合双向文本会先生成视觉字符簇，再映射回逻辑源字符；选择、
双击和复制使用源文本索引。需要自行实现文本控件时，可以使用
`view.VisualTextClusters(text)` 获取同样的视觉顺序与源字符范围。

## 输入事件

```go
button.OnClick(func(ev *view.Event) {})
target.OnMouseDown(...)
target.OnMouseMove(...)
target.OnWheel(...)
target.OnKeyDown(...)
target.OnFocus(...)
target.OnBlur(...)
```

事件可以阻止默认行为：

```go
ev.PreventDefault()
ev.StopPropagation()
```

## 状态样式与动画

`StateStyleSet` 为每个 `VisualState` 提供 `SurfaceStyle`。除纯色背景、文字色、
边框颜色/宽度、统一圆角和 elevation 外，可以覆盖背景层、`BoxBorder`、阴影、
内容滤镜、背景模糊、视觉变换以及显式允许的布局属性；未提供的字段继承 View
的常规配置：

```go
target.SetStateStyle(&view.StateStyleSet{
	Transition: 120 * time.Millisecond,
	Normal: view.SurfaceStyle{Fill: view.RGB(40, 44, 52)},
	Hover: view.SurfaceStyle{
		Fill:             view.RGB(66, 72, 88),
		BackgroundLayers: []view.BackgroundLayer{view.ColorBackground{Color: view.RGB(66, 72, 88)}},
		BoxBorder:        &view.BoxBorder{Edges: view.BorderEdges{Widths: view.Insets{Left: 2, Top: 2, Right: 2, Bottom: 2}}, Radii: view.UniformCornerRadii(8)},
		Shadows:          []view.Shadow{{OffsetY: 4, Blur: 12}},
		ContentFilters:   []view.Filter{{Brightness: 0.04}},
		BackdropFilters:  []view.Filter{{Saturation: 0.1}},
		Transform:        &view.StateTransform{TranslationY: -2, ScaleX: 1.02, ScaleY: 1.02},
		Layout:           &view.StateLayout{Padding: &view.Insets{Left: 14, Top: 8, Right: 14, Bottom: 8}},
	},
})
```

过渡中形状一致的颜色、数值、滤镜和阴影逐项插值，背景层/圆角边框/内边距等
也会连续过渡；列表长度或类型变化时直接提交目标配置。`Layout` 只包含
`StateLayout` 中明确列出的 DIP 宽高、四边外边距和内边距，变更会请求重新布局；
清理状态样式或目标不再提供布局覆盖时恢复原布局。能用变换表达的移动仍应优先
使用 `Transform`。

一次性进度动画：

```go
view.AnimateFrames(target, 180*time.Millisecond, func(t float32) {
	target.SetTranslation(0, 20*(1-t))
})
```

属性关键帧动画：

```go
view.NewObjectAnimator(target, view.PropertyTranslationX, 0, 120).
	SetDuration(600 * time.Millisecond).
	SetInterpolator(view.CubicBezierInterpolator(0.25, 0.1, 0.25, 1)).
	SetKeyframes(
		view.Keyframe{Fraction: 0, Value: 0},
		view.Keyframe{Fraction: 0.35, Value: 120},
		view.Keyframe{Fraction: 1, Value: 80, Interpolator: view.SpringInterpolator(180, 12, 1)},
	).
	SetRepeatCount(2).
	SetRepeatMode(view.AnimationRepeatReverse).
	SetFillMode(view.AnimationFillBoth).
	Start()
```

`SetRepeatCount(-1)` 持续到取消；`AnimationRepeatReverse` 反向播放下一次循环。
`AnimationFillNone`、`AnimationFillBackwards`、`AnimationFillForwards` 和
`AnimationFillBoth` 决定延迟与结束后的保留值。减少动态效果开启时仍直接提交最终
语义值，不启动帧动画。Animator XML 支持相同的关键帧、重复、填充和插值配置：

```xml
<objectAnimator propertyName="translationX" duration="600"
    repeatCount="infinite" repeatMode="reverse" fillMode="both"
    interpolator="cubic(0.25,0.1,0.25,1)">
    <keyframe fraction="35%" value="120" interpolator="linear" />
    <keyframe fraction="100%" value="80"
        interpolator="spring(180,12,1)" />
</objectAnimator>
```

属性变化自动过渡必须显式开启：

```go
target.SetAutoTransition(view.AutoTransition{
	Enabled:      true,
	Surface:      true,
	Layout:       true,
	Duration:     180 * time.Millisecond,
	StartDelay:   20 * time.Millisecond,
	Interpolator: view.FastOutSlowIn,
})
target.SetAlpha(0.4)
target.SetTranslation(24, 0)
```

同一帧内对 Alpha、平移、缩放、旋转、斜切、三维旋转、透视和 elevation 的多次设置会合并成一个过渡。
`Surface` 开启后，纯色背景、文字色、边框颜色/宽度、统一
圆角以及阴影的水平/垂直偏移、模糊、扩散和颜色也走同一套帧过渡。内容滤镜和
背景滤镜在列表长度不变时插值 Blur、Brightness、Contrast、Saturation、
Grayscale、Sepia 和 HueRotate；滤镜列表长度变化、阴影内外部属性切换或使用复杂
背景层时直接提交目标配置。过渡中再次修改属性时，未修改的属性继续向原目标值
收敛；`TransformOrigin` 的变化立即生效。关闭自动过渡或
`Theme.Motion.Reduced` 开启时直接提交目标值。

`Layout` 是独立且默认关闭的显式开关。开启后，DIP 宽高、四边外边距和四边内边距
可以逐帧插值，动画的每一帧会请求重新测量和布局。`FrameTelemetry` 通过
`LayoutAnimationFrames` 单独记录发生布局动画的帧数，同时保留 `LayoutCount`
和 `Measure`/`Layout` 耗时。`match_parent`、`wrap_content`、百分比/窗口长度、
布局参数整体替换和非有限数值不会进入布局动画，而是直接提交目标配置；能用
平移、缩放表达的移动应优先使用默认关闭 `Layout` 的视觉变换。

自定义帧动画实现：

```go
type FrameAnimator interface {
	AdvanceFrame(v *view.View, frame view.FrameTime) bool
}
```

返回 `true` 请求下一显示帧，返回 `false` 结束。

## 主题

```go
goview.New(goview.WithTheme(view.DarkTheme()))
```

明暗跟随：

```go
goview.New(
	goview.WithThemes(view.LightTheme(), view.DarkTheme()),
	goview.WithThemeMode(goview.ThemeSystem),
)
```

Material token：

```go
theme := material.FromSeed(view.Hex("#2563EB"), false)
```

## 内容控件

基础：

- Button、PrimaryButton
- TextView、EditText、SearchField
- CheckBox、RadioButton、RadioGroup
- Spinner、ComboBox、Autocomplete
- ImageView、Avatar、ProgressBar、Spinner

应用级：

- TableView
- TreeView
- VirtualListView
- ScrollView
- TabView
- SplitView
- Sidebar
- Form
- Calendar
- Chart

内容编辑：

- RichTextEditor
- MarkdownView
- CodeEditor
- DiffViewer
- WebView

## 表格

```go
table := view.NewTableView(ctx)
table.SetColumns([]view.TableColumn{
	{Title: "Name", Width: 220},
	{Title: "Status", Width: 120},
})
table.OnCellCommit(func(event view.TableCellEditEvent) {
	// update the data source
})
table.BeginCellEdit(1, 0)
```

## 虚拟列表

虚拟列表只创建可见项，并支持回收、选择、拖放和自定义布局管理器。

```go
list := view.NewVirtualListView(ctx)
list.SetLayoutManager(view.NewLinearLayoutManager(view.AxisVertical))
list.SetAdapter(adapter)
```

适合数千到数万项的大列表。

## 状态保存

有稳定 ID 的 View 可以保存状态：

```go
type StateSaver interface {
	SaveViewState(v *view.View, state view.StateWriter)
}

type StateRestorer interface {
	RestoreViewState(v *view.View, state view.StateReader)
}
```

```go
input.SetID("search")
```

`Context.Recreate` 会重建 Window 实例并恢复标识 View 的状态与焦点。

## 无障碍

```go
button.SetContentDescription("Save document")
button.SetAccessibilityRole(view.AccessibilityButton)
status.SetAccessibilityLiveRegion(view.AccessibilityLivePolite)
```

平台支持程度见 [平台与限制](platforms.md)。

## XML 与自定义标签

```go
view.RegisterViewTag("MyWidget", func(ctx view.Context) view.ViewRef {
	return NewMyWidget(ctx)
})
```

自定义属性：

```go
type XMLAttributeSetter interface {
	SetXMLAttribute(name, value string, resources *view.Resources) error
}
```

自定义容器：

```go
type XMLViewContainer interface {
	XMLContainer() *view.ViewGroup
}
```

## 数据表 Row ID 与自定义编辑器

数据源可以实现 `view.TableRowIdentity`，为排序和刷新提供稳定 Row ID：

```go
type RowIdentity interface {
	RowID(row int) string
}
```

实现后可以使用 `SelectedRowIDs` 和 `SetSelectedRowIDs` 保存并恢复选中行。

普通单元格使用内置单行编辑器。复杂类型可以让数据源实现
`view.TableCellEditorProvider`，返回实现 `view.TableCellEditor` 的
自定义编辑器。Enter/Tab 提交，Escape 取消。

## 桌面标题栏

`view.NewTitleBar` 会读取平台原生窗口按钮 insets，保留拖动区域，并提供
leading/trailing 插槽。标题文本与子控件不会被当作拖动区域截获：

```go
bar := view.NewTitleBar(ctx, "Editor")
bar.SetLeading(view.NewIcon(ctx, logo))
bar.SetTrailing(saveButton)
```

## 系统模态弹窗

`NewSystemDialog`、`SystemFormDialog` 和 `MessageBox` 会创建由当前窗口
拥有的原生子窗口。弹窗启用系统模态，父窗口在弹窗关闭前不能操作；Windows
使用 `EnableWindow`，macOS 使用原生 sheet，X11 使用 transient owner 并
配合框架输入阻断。

设置 `Overlay: true` 后，弹窗改为使用当前窗口的 `view.Dialog` +
`Overlay`，不会创建原生子窗口，并在主窗口内居中显示。

通用弹窗：

```go
dialog := goview.NewSystemDialog(ctx,
	goview.WithTitle("Rename table"),
	goview.WithOverlay(true),
	goview.WithMessage("Enter a new table name."),
	goview.WithButton(goview.SystemDialogButton{
		Label: "Rename", Result: goview.ResultOK, Primary: true,
	}),
	goview.WithButton(goview.SystemDialogButton{
		Label: "Cancel", Result: goview.ResultCanceled, Cancel: true,
	}),
)
dialog.Show(func(result *goview.Result) {
	// ...
})
```

表单使用函数式 Option 创建。`Content` 在弹窗自己的 Context 中创建控件，
`Collect` 负责校验并写入 `Bundle`。`Collect` 返回 false 时弹窗保持打开。
`Show` 与 `Open` 等价：

```go
dialog := goview.SystemFormDialog(ctx,
	goview.WithTitle("Create database"),
	goview.WithOverlay(true),
	goview.WithSubmitText("Create"),
	goview.WithCancelText("Cancel"),
	goview.WithContent(func(dialogCtx *goview.Context) view.ViewRef {
		return makeForm(dialogCtx)
	}),
	goview.WithCollect(func(dialogCtx *goview.Context, data *goview.Bundle) bool {
		data.PutString("name", formName(dialogCtx))
		return true
	}),
)
dialog.Open(onDialogResult)
```

已打开的实例可以主动关闭：

```go
dialog.Close()
```

主动关闭会向 `Show/Open` 回调发送 `ResultCanceled`。

简单提示：

```go
dialog := goview.MessageBox(ctx,
	goview.WithTitle("Information"),
	goview.WithMessage("Operation completed."),
	goview.WithOverlay(true),
)
dialog.Show(onDialogResult)
```

上下文菜单默认使用可超出主窗口的原生弹层；需要限制在窗口内时设置
`ContextMenu(ctx, items, WithOverlay(true))`，即可改用
`view.Popover` + `Overlay`。

系统弹窗默认不显示标题栏图标。需要时通过 `WithIcon` 设置：

```go
dialog := goview.SystemFormDialog(ctx,
	goview.WithTitle("Edit settings"),
	goview.WithIcon(appIcon),
)
dialog.Show(onDialogResult)
```

## 动态页签

`TabView.AddTabSpec` 接受稳定 ID、标题、leading View、closable、dirty
和 tooltip：

```go
tabs.AddTabSpec(view.TabSpec{
	ID:       "query-1",
	Title:    "Query",
	Closable: true,
	Dirty:    true,
}, page)
```

之后可以调用 `SetTabTitle`、`SetTabDirty`、`SetTabClosable` 和
`SetTabTooltip` 更新页签，而不重建页面。`OnTabContextMenu` 接收右键事件
和当前 `TabSpec`。

## 可扩展树节点

`TreeNode` 支持普通 Image 图标、SVG 图标、行背景、Badge 和 trailing
文本。设置 `OnTrailingClick` 可以处理行尾操作。

## 代码补全

`CodeEditor` 接受 `CompletionProvider`。提供者返回插入范围和候选，编辑器
负责 Popover、上下键、Enter/Tab 采用和 Escape 关闭：

```go
editor.SetCompletionProvider(view.CompletionFunc(
	func(text string, caret int) []view.CompletionItem {
		return suggestions(text, caret)
	},
))
```
