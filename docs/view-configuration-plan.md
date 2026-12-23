# go-view 统一 View 配置方案

状态：已按本方案完成破坏式改造。文档同时作为实现说明和验收基线。

## 1. 方案定位

参考 Android View 资源配置方式，建立统一的：

```text
attrs.xml       声明 View 属性
styles.xml      定义可复用 View Style
themes.xml      定义 Window Theme 和默认控件 Style
colors.xml      定义颜色资源
dimens.xml      定义尺寸资源
color/*.xml     定义状态颜色
layout/*.xml    定义布局
```

目标不是照搬其他视觉平台，也不引入动态类名机制，而是采用 Android 已有的
“资源引用 + style + theme attr + state selector”模型。

最终所有 View 配置都遵循同一套 Android 风格规则。

## 2. 核心原则

1. View 外观由资源、Theme 和 Style 决定，不在组件代码里直接写颜色常量。
2. 组件通过默认 Style 绑定 Theme，不在每个控件构造函数中重复配色。
3. XML 显式属性覆盖 Style，Style 覆盖组件默认值。
4. Theme attr 保持动态引用，主题切换后自动重新解析。
5. 状态外观使用 selector，不以 `if dark` 或 `if pressed` 在绘制代码中分支。
6. 布局属性统一使用 `layout_*` 命名。
7. Go 构造和 XML 构造必须产生相同的规范化属性集合。
8. 不新增与 Android 命名冲突或语义不同的平行属性。
9. 所有 View 统一通过 `target.ApplyConfig(view.ViewConfig)` 应用配置。
10. 只定义最终配置模型，不提供旧 API 或旧资源语法的兼容层。

## 3. 破坏式重构边界

本方案是一次完整替换，不按兼容模式设计。

- XML 只接受本方案定义的属性名。
- Style 只接受最终 Theme attr、资源引用和 selector 语义。
- 不提供旧属性名到新属性名的别名。
- 不提供旧 Setter 与新 `ApplyConfig` 的双轨行为。
- 不提供旧主题字段到 `?attr/...` 的自动映射。
- 不提供旧 XML layout 的自动转换。
- 不添加 deprecated shim、fallback 分支或迁移兼容测试。
- 代码、资源、文档和测试在同一次重构中切换到最终模型。
- 未识别属性、旧语法和未知资源一律作为加载错误处理。

这样可以避免多套配置语义长期并存，保证最终只有一条解析链。

## 4. 资源目录

```text
res/
  layout/
    home.xml
    settings.xml

  values/
    strings.xml
    colors.xml
    dimens.xml
    attrs.xml
    styles.xml
    themes.xml
    text_appearances.xml

  values-night/
    colors.xml
    themes.xml

  color/
    button_primary_text.xml
    input_border.xml
    list_item_background.xml

  animator/
    button_press.xml
    dialog_enter.xml

  anim/
    window_enter.xml
    window_exit.xml

  drawable/
    icon.png
    save.png
    empty_state.xml
```

约束：

- `values/*.xml` 的根节点为 `<resources>`。
- 文件可以按功能拆分，例如 `styles_button.xml`、`styles_table.xml`。
- 同一限定符目录内，同名资源只能定义一次。
- 同名资源允许在 `values/` 与 `values-night/` 中分别定义，当前配置只解析一个限定符变体。
- 加载阶段校验 parent、引用和目标类型。

### 4.1 基础值资源

`values/colors.xml` 示例：

```xml
<resources>
    <color name="accent">#0E7490</color>
    <color name="brand_primary">#0E7490</color>
    <color name="primary_container">#CFFAFE</color>
    <color name="on_primary_container">#164E63</color>
    <color name="secondary">#64748B</color>
    <color name="background_light">#F3F6FA</color>
    <color name="surface_light">#FFFFFF</color>
    <color name="surface_container_light">#F8FAFC</color>
    <color name="on_surface_light">#0F172A</color>
    <color name="on_surface_variant_light">#64748B</color>
    <color name="outline_light">#DBE3EE</color>
    <color name="danger">#DC2626</color>
    <color name="danger_container">#FEE2E2</color>
    <color name="on_primary_disabled">#D8EEF2</color>
    <color name="on_primary_pressed">#E6F7F9</color>
    <color name="on_primary_focused">#F2FCFD</color>
    <color name="white">#FFFFFF</color>
</resources>
```

`values/strings.xml` 示例：

```xml
<resources>
    <string name="app_name">My Application</string>
    <string name="save">Save</string>
    <string name="description">Description</string>
    <string name="table_name_hint">Enter table name</string>
</resources>
```

`values/dimens.xml` 示例：

```xml
<resources>
    <dimen name="control_height_md">34dp</dimen>
    <dimen name="page_padding">24dp</dimen>
    <dimen name="text_body">14sp</dimen>
</resources>
```

`values-night/colors.xml` 必须为同一组颜色名提供深色值；Theme attr 名称和引用路径保持不变。

## 5. 资源引用语法

统一支持：

```text
@string/app_name
@color/accent
@dimen/page_padding
@dimen/text_body
@drawable/logo
@layout/settings
@animator/button_press
@anim/window_enter
@style/Widget.App.Button
@style/TextAppearance.App.Body
@color/button_primary_text
@id/save
@+id/save

?attr/colorPrimary
?attr/colorOnPrimary
?attr/colorSurface
?attr/colorError
?attr/bodyTextAppearance
?attr/buttonStyle

@null
match_parent
wrap_content
```

### 5.1 资源与主题属性的区别

- `@color/accent` 指向固定资源值。
- `?attr/colorPrimary` 指向当前 Theme 的语义值，主题变化后重新取值。

组件默认颜色必须优先使用 `?attr/...`，品牌固定常量才使用 `@color/...`。

### 5.2 尺寸单位

```text
dp    尺寸、padding、margin、圆角、边框宽度
sp    字体大小
```

字体大小需要支持系统文字缩放。不得把 `sp` 当作 `dp` 处理。

## 6. ID 与命名空间

布局文档：

```xml
<LinearLayout
    xmlns:view="urn:go-view"
    view:layout_width="match_parent"
    view:layout_height="match_parent"
    view:orientation="vertical">

    <Button
        view:id="@+id/save"
        style="@style/Widget.App.Button.Primary"
        view:text="@string/save"
        view:layout_width="wrap_content"
        view:layout_height="wrap_content" />
</LinearLayout>
```

命名规则：

- 资源名使用 `snake_case`。
- Style 名使用 `PascalCase`，点号表示语义层级。
- Theme attr 使用 `camelCase`。
- Style parent 使用完整 Style 名。
- View 类型与 XML tag 保持当前名称，例如 `LinearLayout`、`Button`、`TableView`。
- 所有 View 属性通过 `view:` 命名空间声明。
- `style` 是通用属性，不需要命名空间。

## 7. 属性设置优先级

单个 View 的 XML 配置按 Android 风格顺序应用：

```text
1. View 内建最低默认值
2. Theme 提供的 defStyleAttr
3. 显式 style 的 parent 链，从根 parent 到当前 Style
4. XML 显式 view:* 属性
5. 代码中的运行时覆盖
```

详细说明：

- 第一步保证 View 在没有 Theme 的情况下仍可创建。
- 第二步让 Theme 决定该控件的默认 Style。
- Style parent 先应用，子 Style 后覆盖。
- XML 显式属性和 `style` 中同名属性冲突时，XML 显式属性优先。
- 代码在 inflation 后调用 Setter，属于运行时覆盖，优先级最高。
- 主题刷新不能清除运行时覆盖。

与 Android 的接近关系：

```text
XML 属性 > style > defStyleAttr > 代码默认值
```

Go 构造遵循同一语义：

```text
1. View 内建最低默认值
2. Theme 提供的 defStyleAttr
3. ApplyConfig.Style 的 parent 链
4. ApplyConfig.Layout / Attributes
5. 代码中的运行时 Setter
```

## 8. attrs.xml

所有 XML 属性必须先声明。

```xml
<resources>
    <!-- 通用布局属性 -->
    <attr name="layout_width" format="dimension|reference|enum">
        <enum name="match_parent" value="-1" />
        <enum name="wrap_content" value="0" />
    </attr>
    <attr name="layout_height" format="dimension|reference|enum">
        <enum name="match_parent" value="-1" />
        <enum name="wrap_content" value="0" />
    </attr>
    <attr name="layout_margin" format="dimension|reference" />
    <attr name="layout_marginLeft" format="dimension|reference" />
    <attr name="layout_marginTop" format="dimension|reference" />
    <attr name="layout_marginRight" format="dimension|reference" />
    <attr name="layout_marginBottom" format="dimension|reference" />
    <attr name="layout_weight" format="float" />
    <attr name="layout_gravity" format="enum" />
    <attr name="layout_flexGrow" format="float" />
    <attr name="layout_flexShrink" format="float" />
    <attr name="layout_flexBasis" format="dimension|reference|enum" />
    <attr name="layout_alignSelf" format="enum" />
    <attr name="layout_gridRow" format="integer" />
    <attr name="layout_gridColumn" format="integer" />
    <attr name="layout_gridRowSpan" format="integer" />
    <attr name="layout_gridColumnSpan" format="integer" />
    <attr name="gap" format="dimension|reference" />

    <!-- 通用 View 属性 -->
    <attr name="id" format="reference|string" />
    <attr name="orientation" format="enum">
        <enum name="horizontal" value="0" />
        <enum name="vertical" value="1" />
    </attr>
    <attr name="background" format="color|reference" />
    <attr name="foreground" format="color|reference" />
    <attr name="text" format="string|reference" />
    <attr name="textColor" format="color|reference" />
    <attr name="textSize" format="dimension|reference" />
    <attr name="fontWeight" format="integer" />
    <attr name="lineHeight" format="dimension|reference" />
    <attr name="letterSpacing" format="float" />
    <attr name="textAppearance" format="reference" />
    <attr name="padding" format="dimension|reference" />
    <attr name="minWidth" format="dimension|reference" />
    <attr name="minHeight" format="dimension|reference" />
    <attr name="radius" format="dimension|reference" />
    <attr name="elevation" format="dimension|reference" />
    <attr name="borderWidth" format="dimension|reference" />
    <attr name="borderColor" format="color|reference" />
    <attr name="icon" format="reference" />
    <attr name="hint" format="string|reference" />
    <attr name="visibility" format="enum" />
    <attr name="enabled" format="boolean" />
    <attr name="clickable" format="boolean" />
    <attr name="focusable" format="boolean" />
    <attr name="contentDescription" format="string|reference" />
    <attr name="tooltip" format="string|reference" />
    <attr name="alpha" format="float" />
    <attr name="translationX" format="dimension|reference" />
    <attr name="translationY" format="dimension|reference" />
    <attr name="scaleX" format="float" />
    <attr name="scaleY" format="float" />
    <attr name="rotation" format="float" />
    <attr name="transformOrigin" format="string" />

    <!-- 语义事件 -->
    <attr name="onClick" format="string" />
    <attr name="onLongClick" format="string" />
    <attr name="onDoubleClick" format="string" />
    <attr name="onContextMenu" format="string" />
    <attr name="onValueChanged" format="string" />
    <attr name="onSubmit" format="string" />
    <attr name="onFocusChanged" format="string" />

    <!-- Theme 默认控件 Style -->
    <attr name="buttonStyle" format="reference" />
    <attr name="viewStyle" format="reference" />
    <attr name="linearLayoutStyle" format="reference" />
    <attr name="frameLayoutStyle" format="reference" />
    <attr name="flexLayoutStyle" format="reference" />
    <attr name="gridLayoutStyle" format="reference" />
    <attr name="scrollViewStyle" format="reference" />
    <attr name="textViewStyle" format="reference" />
    <attr name="editTextStyle" format="reference" />
    <attr name="checkBoxStyle" format="reference" />
    <attr name="radioButtonStyle" format="reference" />
    <attr name="radioGroupStyle" format="reference" />
    <attr name="spinnerStyle" format="reference" />
    <attr name="imageViewStyle" format="reference" />
    <attr name="tableStyle" format="reference" />
    <attr name="treeViewStyle" format="reference" />
    <attr name="tabStyle" format="reference" />
    <attr name="comboBoxStyle" format="reference" />
    <attr name="autoCompleteStyle" format="reference" />
    <attr name="richTextStyle" format="reference" />
    <attr name="markdownStyle" format="reference" />
    <attr name="codeEditorStyle" format="reference" />
    <attr name="diffViewerStyle" format="reference" />
    <attr name="surfaceViewStyle" format="reference" />
    <attr name="dialogStyle" format="reference" />
    <attr name="scrollbarStyle" format="reference" />
    <attr name="cardStyle" format="reference" />

    <!-- Theme 语义值 -->
    <attr name="colorPrimary" format="color|reference" />
    <attr name="colorOnPrimary" format="color|reference" />
    <attr name="colorPrimaryContainer" format="color|reference" />
    <attr name="colorOnPrimaryContainer" format="color|reference" />
    <attr name="colorSecondary" format="color|reference" />
    <attr name="colorError" format="color|reference" />
    <attr name="colorOnError" format="color|reference" />
    <attr name="colorErrorContainer" format="color|reference" />
    <attr name="colorBackground" format="color|reference" />
    <attr name="colorSurface" format="color|reference" />
    <attr name="colorSurfaceContainer" format="color|reference" />
    <attr name="colorOnSurface" format="color|reference" />
    <attr name="colorOnSurfaceVariant" format="color|reference" />
    <attr name="colorOutline" format="color|reference" />
    <attr name="colorOutlineVariant" format="color|reference" />
    <attr name="colorOnPrimaryDisabled" format="color|reference" />
    <attr name="colorOnPrimaryPressed" format="color|reference" />
    <attr name="colorOnPrimaryFocused" format="color|reference" />

    <attr name="shapeCornerExtraSmall" format="dimension|reference" />
    <attr name="shapeCornerSmall" format="dimension|reference" />
    <attr name="shapeCornerMedium" format="dimension|reference" />
    <attr name="shapeCornerLarge" format="dimension|reference" />
    <attr name="shapeCornerExtraLarge" format="dimension|reference" />

    <attr name="textSizeLabel" format="dimension|reference" />
    <attr name="textSizeBody" format="dimension|reference" />
    <attr name="textSizeTitle" format="dimension|reference" />
    <attr name="textSizeHeadline" format="dimension|reference" />
    <attr name="bodyTextAppearance" format="reference" />

    <attr name="motionShort" format="integer" />
    <attr name="motionMedium" format="integer" />
    <attr name="motionLong" format="integer" />

    <!-- 动画配置 -->
    <attr name="stateListAnimator" format="reference" />
    <attr name="animateLayoutChanges" format="boolean" />
    <attr name="transitionName" format="string" />
    <attr name="windowAnimationStyle" format="reference" />
    <attr name="dialogAnimationStyle" format="reference" />
    <attr name="layoutAnimationStyle" format="reference" />
    <attr name="layoutTransition" format="reference" />
    <attr name="windowEnterAnimation" format="reference" />
    <attr name="windowExitAnimation" format="reference" />
    <attr name="dialogEnterAnimation" format="reference" />
    <attr name="dialogExitAnimation" format="reference" />

    <!-- Animator XML -->
    <attr name="propertyName" format="enum">
        <enum name="alpha" value="0" />
        <enum name="translationX" value="1" />
        <enum name="translationY" value="2" />
        <enum name="scaleX" value="3" />
        <enum name="scaleY" value="4" />
        <enum name="rotation" value="5" />
        <enum name="elevation" value="6" />
    </attr>
    <attr name="valueFrom" format="float|dimension|color" />
    <attr name="valueTo" format="float|dimension|color" />
    <attr name="valueType" format="enum">
        <enum name="floatType" value="0" />
        <enum name="intType" value="1" />
        <enum name="colorType" value="2" />
        <enum name="dimensionType" value="3" />
    </attr>
    <attr name="duration" format="integer|reference" />
    <attr name="startDelay" format="integer|reference" />
    <attr name="repeatCount" format="integer|reference" />
    <attr name="fromAlpha" format="float" />
    <attr name="toAlpha" format="float" />
    <attr name="fromYDelta" format="dimension|reference" />
    <attr name="toYDelta" format="dimension|reference" />
    <attr name="interpolator" format="enum|reference">
        <enum name="linear" value="0" />
        <enum name="fastOutSlowIn" value="1" />
        <enum name="decelerate" value="2" />
        <enum name="accelerateDecelerate" value="3" />
        <enum name="overshoot" value="4" />
    </attr>

    <!-- Widget 专有属性 -->
    <declare-styleable name="Button">
        <attr name="text" />
        <attr name="icon" />
        <attr name="iconGravity" format="enum">
            <enum name="start" value="0" />
            <enum name="end" value="1" />
        </attr>
    </declare-styleable>

    <declare-styleable name="EditText">
        <attr name="hint" />
        <attr name="multiline" format="boolean" />
    </declare-styleable>

    <declare-styleable name="TableView">
        <attr name="rowHeight" format="dimension|reference" />
        <attr name="headerHeight" format="dimension|reference" />
        <attr name="stripe" format="boolean" />
    </declare-styleable>

    <declare-styleable name="Scrollbar">
        <attr name="scrollbarWidth" format="dimension|reference" />
        <attr name="scrollbarTrackColor" format="color|reference" />
        <attr name="scrollbarThumbColor" format="color|reference" />
    </declare-styleable>
</resources>
```

框架要求：

- 以上内容是节选；容器 orientation/gap 等属性同样必须在框架 descriptor 中声明。
- 通用属性只声明一次。
- Widget 专有属性放进对应 `declare-styleable`。
- 未声明属性直接报错。
- enum 属性收到非法值时直接报错。
- 自定义 View 通过注册 declaration 接入，不能自行吞掉拼写错误。
- `selector` 支持的 `state_*` 和 `color` 属于框架内建 selector schema，
  不要求应用重复声明，但框架必须做同样严格的类型校验。

## 9. styles.xml

### 9.1 基础 Style

```xml
<resources>
    <style name="Widget.App.Button" parent="Widget.Base.Button">
        <item name="minHeight">@dimen/control_height_md</item>
        <item name="padding">12dp</item>
        <item name="radius">?attr/shapeCornerSmall</item>
        <item name="textSize">?attr/textSizeLabel</item>
        <item name="background">?attr/colorSurfaceContainer</item>
        <item name="textColor">?attr/colorOnSurface</item>
        <item name="borderWidth">1dp</item>
        <item name="borderColor">?attr/colorOutlineVariant</item>
        <item name="stateListAnimator">@animator/button_press</item>
    </style>

    <style name="Widget.App.Button.Primary" parent="Widget.App.Button">
        <item name="background">?attr/colorPrimary</item>
        <item name="textColor">?attr/colorOnPrimary</item>
        <item name="borderWidth">0dp</item>
    </style>

    <style name="Widget.App.Button.Danger" parent="Widget.App.Button">
        <item name="background">?attr/colorError</item>
        <item name="textColor">?attr/colorOnError</item>
        <item name="borderWidth">0dp</item>
    </style>

    <style name="Widget.App.TextView" parent="Widget.Base.TextView">
        <item name="textAppearance">?attr/bodyTextAppearance</item>
        <item name="textColor">?attr/colorOnSurface</item>
    </style>

    <style name="Widget.App.TextView.Body" parent="Widget.App.TextView" />

    <style name="Widget.App.TextView.Title" parent="Widget.App.TextView">
        <item name="textSize">?attr/textSizeTitle</item>
        <item name="fontWeight">600</item>
    </style>

    <style name="Widget.App.EditText" parent="Widget.Base.EditText">
        <item name="minHeight">@dimen/control_height_md</item>
        <item name="padding">8dp</item>
        <item name="background">?attr/colorSurfaceContainer</item>
        <item name="textColor">?attr/colorOnSurface</item>
        <item name="radius">?attr/shapeCornerSmall</item>
        <item name="borderWidth">1dp</item>
        <item name="borderColor">?attr/colorOutlineVariant</item>
    </style>

    <style name="Widget.App.EditText.Outlined" parent="Widget.App.EditText">
        <item name="background">@null</item>
        <item name="borderWidth">1dp</item>
        <item name="borderColor">?attr/colorOutline</item>
    </style>

    <style name="Widget.App.TableView" parent="Widget.Base.TableView">
        <item name="background">?attr/colorSurface</item>
        <item name="textColor">?attr/colorOnSurface</item>
        <item name="rowHeight">32dp</item>
        <item name="headerHeight">34dp</item>
    </style>

    <style name="Widget.App.Card" parent="Widget.Base.Card">
        <item name="background">?attr/colorSurfaceContainer</item>
        <item name="textColor">?attr/colorOnSurface</item>
        <item name="radius">?attr/shapeCornerLarge</item>
        <item name="borderWidth">1dp</item>
        <item name="borderColor">?attr/colorOutlineVariant</item>
    </style>

    <style name="Widget.App.Card.Elevated" parent="Widget.App.Card">
        <item name="elevation">3dp</item>
        <item name="borderWidth">0dp</item>
    </style>

    <style name="Widget.App.TreeView" parent="Widget.Base.TreeView">
        <item name="background">?attr/colorSurface</item>
        <item name="textColor">?attr/colorOnSurface</item>
        <item name="rowHeight">28dp</item>
    </style>

    <style name="Widget.App.TabView" parent="Widget.Base.TabView">
        <item name="background">?attr/colorSurface</item>
        <item name="textColor">?attr/colorOnSurfaceVariant</item>
    </style>

    <style name="Widget.App.Dialog" parent="Widget.Base.Dialog">
        <item name="background">?attr/colorSurfaceContainer</item>
        <item name="textColor">?attr/colorOnSurface</item>
        <item name="radius">?attr/shapeCornerLarge</item>
        <item name="elevation">3dp</item>
        <item name="animateLayoutChanges">true</item>
    </style>

    <style name="Widget.App.Scrollbar" parent="Widget.Base.Scrollbar">
        <item name="scrollbarWidth">8dp</item>
        <item name="scrollbarTrackColor">?attr/colorOutlineVariant</item>
        <item name="scrollbarThumbColor">?attr/colorOnSurfaceVariant</item>
    </style>
</resources>
```

### 9.2 Style 继承

- 使用 `parent` 显式继承。
- 不根据组件类型或外部组合规则推导样式。
- 一个 View 只有一条 `style` 链。
- 不允许 Style 循环继承。
- 子 Style 未声明属性时继承 parent。
- 子 Style 显式声明 `@null` 时清除 parent 的可选属性。

`<item name="...">` 中只写规范化属性名，不重复写 `view:` 前缀。命名空间用于
layout/selector 中区分属性，Style 中的 `name` 本身就是 attr 名称。

### 9.3 View 使用 Style

```xml
<Button
    view:id="@+id/save"
    style="@style/Widget.App.Button.Primary"
    view:text="@string/save"
    view:layout_width="wrap_content"
    view:layout_height="wrap_content" />
```

业务布局不应重复 Style 中已有的 padding、圆角、颜色和状态。

## 10. themes.xml

Theme 保存语义属性和默认控件 Style。

```xml
<resources>
    <style name="Theme.App" parent="Theme.Material3.DayNight">
        <item name="colorPrimary">@color/brand_primary</item>
        <item name="colorOnPrimary">@color/white</item>
        <item name="colorPrimaryContainer">@color/primary_container</item>
        <item name="colorOnPrimaryContainer">@color/on_primary_container</item>
        <item name="colorSecondary">@color/secondary</item>
        <item name="colorBackground">@color/background_light</item>
        <item name="colorSurface">@color/surface_light</item>
        <item name="colorSurfaceContainer">@color/surface_container_light</item>
        <item name="colorOnSurface">@color/on_surface_light</item>
        <item name="colorOnSurfaceVariant">@color/on_surface_variant_light</item>
        <item name="colorOutline">@color/outline_light</item>
        <item name="colorOutlineVariant">@color/outline_light</item>
        <item name="colorError">@color/danger</item>
        <item name="colorOnError">@color/white</item>
        <item name="colorErrorContainer">@color/danger_container</item>
        <item name="colorOnPrimaryDisabled">@color/on_primary_disabled</item>
        <item name="colorOnPrimaryPressed">@color/on_primary_pressed</item>
        <item name="colorOnPrimaryFocused">@color/on_primary_focused</item>

        <item name="shapeCornerExtraSmall">4dp</item>
        <item name="shapeCornerSmall">8dp</item>
        <item name="shapeCornerMedium">12dp</item>
        <item name="shapeCornerLarge">16dp</item>
        <item name="shapeCornerExtraLarge">24dp</item>

        <item name="textSizeLabel">12sp</item>
        <item name="textSizeBody">14sp</item>
        <item name="textSizeTitle">20sp</item>
        <item name="textSizeHeadline">24sp</item>
        <item name="bodyTextAppearance">@style/TextAppearance.App.Body</item>

        <item name="motionShort">100</item>
        <item name="motionMedium">200</item>
        <item name="motionLong">300</item>

        <item name="buttonStyle">@style/Widget.App.Button</item>
        <item name="textViewStyle">@style/Widget.App.TextView</item>
        <item name="editTextStyle">@style/Widget.App.EditText</item>
        <item name="tableStyle">@style/Widget.App.TableView</item>
        <item name="treeViewStyle">@style/Widget.App.TreeView</item>
        <item name="tabStyle">@style/Widget.App.TabView</item>
        <item name="dialogStyle">@style/Widget.App.Dialog</item>
        <item name="scrollbarStyle">@style/Widget.App.Scrollbar</item>
        <item name="cardStyle">@style/Widget.App.Card</item>
        <item name="windowAnimationStyle">@style/Animation.App.Window</item>
        <item name="dialogAnimationStyle">@style/Animation.App.Dialog</item>
        <item name="layoutAnimationStyle">@style/Animation.App.Layout</item>
    </style>
</resources>
```

以上为资源示例片段。`Widget.App.TextView`、`Widget.App.EditText` 和
`Widget.App.TableView` 必须由对应 `styles_*.xml` 提供；不能只写 Theme 引用而不
定义目标 Style。`Animation.App.*` Style 在后续动画章节中定义。
`Theme.Material3.DayNight`、`Widget.Base.*`、`TextAppearance.Base.*` 由框架和
Material 包提供，不由应用重复声明。

### 10.1 defStyleAttr

每种 Widget 注册一个 Theme 属性作为默认 Style：

| Widget | defStyleAttr |
|---|---|
| TextView | `textViewStyle` |
| Button | `buttonStyle` |
| EditText | `editTextStyle` |
| TableView | `tableStyle` |
| TreeView | `treeViewStyle` |
| TabView | `tabStyle` |
| Dialog | `dialogStyle` |
| Scrollbar | `scrollbarStyle` |
| Card | `cardStyle` |

创建顺序：

```text
Widget 构造
  → 读取 Theme 中对应 defStyleAttr
  → 应用默认 Style
  → XML style 覆盖
  → XML 属性覆盖
```

组件代码不再直接决定默认背景色、圆角和字体。

### 10.2 Window Theme

每个 Window 使用一个 Theme：

```go
goview.New(
    goview.WithThemeStyles("Theme.App", "Theme.App"),
)
```

系统明暗切换通过 Android 风格资源限定符提供同一 Theme 的 Light/Dark 变体：

```text
values/themes.xml         Theme.App 的浅色值
values-night/themes.xml   Theme.App 的深色覆盖
```

Window 选择当前资源限定符后，所有依赖 `?attr/...` 的 View 重新解析样式。

## 11. 状态样式

Android 使用状态 selector。每个状态项按声明顺序匹配，第一个匹配项生效。

### 11.1 标准状态属性

```text
state_enabled
state_pressed
state_focused
state_hovered
state_selected
state_checked
state_activated
state_drag_hovered
```

建议补充：

```text
state_invalid
state_read_only
state_loading
```

状态属性格式为 boolean。

### 11.2 Selector 匹配规则

Android selector 的规则是“第一个匹配项生效”，不是框架固定一套状态优先级。

```text
从 selector 顶部开始逐项匹配
所有声明的状态都必须满足
第一个满足的 item 生效
建议最后一个 item 是无状态默认项
```

因此状态组合和顺序由资源作者决定，例如：

```xml
<item view:state_enabled="false" view:color="#999999" />
<item view:state_pressed="true" view:state_enabled="true" view:color="#111111" />
<item view:color="#333333" />
```

框架只负责严格匹配，不得把状态转换成单选枚举或重新排序。

### 11.3 Color State List

`res/color/button_primary_text.xml`：

```xml
<selector xmlns:view="urn:go-view">
    <item
        view:state_enabled="false"
        view:color="?attr/colorOnPrimaryDisabled" />
    <item
        view:state_pressed="true"
        view:color="?attr/colorOnPrimaryPressed" />
    <item
        view:state_focused="true"
        view:color="?attr/colorOnPrimaryFocused" />
    <item view:color="?attr/colorOnPrimary" />
</selector>
```

Style 引用：

```xml
<style name="Widget.App.Button.StatefulText" parent="Widget.App.Button.Primary">
    <item name="textColor">@color/button_primary_text</item>
</style>
```

### 11.4 Stateful Background

背景状态通过 `res/color/*.xml` 下的 Color State List 表达。

Color State List 是正式配置能力，不是过渡或降级路径。背景若需要圆角、边框和
padding 的联动，继续由 View Style 的 `radius`、`border*` 和 `padding` 属性负责，
不在颜色 selector 中重复定义几何属性。

### 11.5 运行时状态结果

公开配置源只有 Android 风格资源：

```text
ColorStateList
StateListAnimator
Style + Theme attr
```

组件内部可以使用解析后的状态结构，但不得暴露第二种可手写格式。内部结构只负责保存
ColorStateList 当前匹配颜色、drawable/background paint 和动画当前值。

如果内部使用 Surface 状态结构，它必须直接映射 Android 状态语义，不能把
`pressed + focused + selected` 等组合压成单一固定优先级。

## 12. 动画配置

动画沿用 Android 的资源组织方式，并分成四类：

```text
StateListAnimator    View 状态切换动画
Property Animator    代码触发的单次属性动画
LayoutTransition     View 增删和布局变化动画
Window Animation     窗口、Dialog 打开和关闭动画
```

### Android 与 go-view 的动画差异

资源格式参考 Android，但执行模型必须按 go-view 的 retained View、FrameScene 和
多渲染后端设计，不能直接照搬 Android API。

Android RenderNode 原生保存：

```text
translationX / translationY
scaleX / scaleY
rotation
alpha
transformOrigin
elevation
```

动画器只修改节点属性，渲染线程按节点变换统一合成。

当前 go-view 已实现：

```text
translationX / translationY
StateStyleSet 颜色、边框、圆角和 elevation 插值
FrameAnimator / AnimateFrames
ManualAnimationClock
Window 隐藏时暂停动画
Reduced Motion 最终状态提交
```

原方案中缺失、现已补齐：

```text
View 级 scaleX / scaleY
View 级 rotation / transformOrigin
View 级 alpha
FrameScene 节点变换矩阵与 alpha
Canvas / RenderNode 的统一变换能力
适配 Windows、macOS、Headless 的变换回放
```

动画实现已经具备以下前置能力，不再只停留在配置解析层：

#### 统一 View 变换

```text
ViewTransform
  translationX
  translationY
  scaleX
  scaleY
  rotation
  transformOriginX
  transformOriginY
  alpha
  elevation
```

规则：

- 变换不改变 measure/layout bounds。
- hit testing 对指针坐标应用逆变换矩阵，不在动画期间切换到另一套命中区域。
- 子 View 递归组合父级变换矩阵。
- transformOrigin 默认 View 中心。
- rotation 单位为角度。
- alpha 必须递归影响子树，并与祖先 alpha 相乘。
- elevation 的正式所有权归 ViewTransform，不再由 SurfaceStyle 同时动画。

#### FrameScene 变换

`sceneChildSnapshot` 不能只保存 `x/y`，而应保存：

```text
transform matrix
alpha
visual bounds
content clip
```

FrameScene 必须保持不可变，动画变化只生成新快照，不在渲染线程读取可变 View。

#### Canvas 与后端

统一扩展渲染能力：

```text
Save / Restore
Translate
Scale
Rotate
Transform
Alpha
ClipRect / ClipRRect
```

Windows GDI、Direct2D、macOS Metal、Cocoa Canvas、X11、Headless 和测试 Canvas
必须产生一致变换结果。不能只实现某一个桌面后端。

#### 动画器核心

在统一变换完成后实现：

```text
ValueAnimator / AnimatorSet
PropertyValuesHolder
StateListAnimator
LayoutTransition
Window / Dialog Animation
```

`StateStyleSet.Transition` 继续负责颜色和 Surface 插值；它不能替代通用属性动画。
`StateStyleSet` 不再拥有 elevation 动画；elevation 统一由 ViewTransform 和
StateListAnimator 管理。

### 12.1 资源目录

```text
res/
  animator/
    button_press.xml
    layout_change.xml

  anim/
    window_enter.xml
    window_exit.xml
    dialog_enter.xml
    dialog_exit.xml
```

- `animator/` 存放属性动画和 StateListAnimator。
- `anim/` 存放窗口级进入、退出和共享元素动画。
- 动画资源必须引用 Theme 中的 duration 和 interpolator。
- 动画资源不得直接写入与 Theme Motion 无关的任意时长。

### 12.2 StateListAnimator

Style 可以声明：

`styles.xml` 中基础 `Widget.App.Button` 增加：

```xml
<item name="stateListAnimator">@animator/button_press</item>
```

Go 中也可以单独设置声明式动画资源：

```go
button.ApplyConfig(view.ViewConfig{
    Attributes: view.Attributes{
        "stateListAnimator": "@animator/button_press",
    },
})
```

XML 单属性设置：

```xml
<Button
    style="@style/Widget.App.Button"
    view:stateListAnimator="@animator/button_press" />
```

`res/animator/button_press.xml`：

```xml
<selector xmlns:view="urn:go-view">
    <item view:state_enabled="false">
        <set>
            <objectAnimator
                view:propertyName="elevation"
                view:valueTo="0dp"
                view:valueType="dimensionType"
                view:duration="?attr/motionShort"
                view:interpolator="fastOutSlowIn" />
        </set>
    </item>
    <item view:state_pressed="true">
        <set>
            <objectAnimator
                view:propertyName="elevation"
                view:valueTo="3dp"
                view:valueType="dimensionType"
                view:duration="?attr/motionShort"
                view:interpolator="fastOutSlowIn" />
            <objectAnimator
                view:propertyName="scaleX"
                view:valueTo="0.98"
                view:duration="?attr/motionShort"
                view:interpolator="fastOutSlowIn" />
            <objectAnimator
                view:propertyName="scaleY"
                view:valueTo="0.98"
                view:duration="?attr/motionShort"
                view:interpolator="fastOutSlowIn" />
        </set>
    </item>
    <item>
        <set>
            <objectAnimator
                view:propertyName="elevation"
                view:valueTo="0dp"
                view:valueType="dimensionType"
                view:duration="?attr/motionMedium"
                view:interpolator="decelerate" />
            <objectAnimator
                view:propertyName="scaleX"
                view:valueTo="1"
                view:duration="?attr/motionMedium"
                view:interpolator="decelerate" />
            <objectAnimator
                view:propertyName="scaleY"
                view:valueTo="1"
                view:duration="?attr/motionMedium"
                view:interpolator="decelerate" />
        </set>
    </item>
</selector>
```

规则：

- StateListAnimator 按 selector 从上到下匹配，第一个匹配项生效。
- 状态动画只允许 transform 和 appearance 属性。
- 不允许通过 StateListAnimator 修改 width/height/margin 等布局属性。
- 状态样式设置最终值，StateListAnimator 负责从当前值过渡到目标值。
- 无 Theme token 引用时，动画资源加载失败。

### 12.3 属性动画

按 Android 的 `ViewPropertyAnimator`、`ObjectAnimator`、`AnimatorSet` 和
`PropertyValuesHolder` 模型实现。

ViewPropertyAnimator：

```go
button.Animate().
    TranslationY(0).
    ScaleX(1).
    ScaleY(1).
    SetDuration(160 * time.Millisecond).
    SetInterpolator(view.FastOutSlowIn).
    Start()
```

ObjectAnimator：

```go
animator := view.NewObjectAnimator(button, view.PropertyTranslationY, 8, 0)
animator.SetDuration(160 * time.Millisecond)
animator.SetInterpolator(view.FastOutSlowIn)
animator.Start()
```

AnimatorSet：

```go
set := view.NewAnimatorSet()
set.PlayTogether(
    view.NewObjectAnimator(card, view.PropertyScaleX, 0.98, 1),
    view.NewObjectAnimator(card, view.PropertyScaleY, 0.98, 1),
)
set.SetDuration(200 * time.Millisecond)
set.Start()
```

支持的核心属性：

```text
alpha
translationX
translationY
scaleX
scaleY
rotation
elevation
```

约束：

- 动画必须在 UI 线程启动。
- 同一 View、同一属性同时只能有一个动画。
- 新动画启动时，应取消旧动画并保留当前插值值作为起点。
- 动画被取消时保持当前值；正常完成时提交 `to` 值。
- View detach、隐藏、禁用时必须停止相关动画。
- Window 不可见时动画暂停，恢复后不得用错误 delta 跳跃。
- 所有属性动画由同一 ValueAnimator 核心推进，组件不能各自维护计时器。
- 配置、动画器和 FrameScene 不得在渲染线程访问可变 View 状态。
- ObjectAnimator 绑定稳定的 Android 风格属性名，不使用任意字符串反射。

实际公开 API：

```go
button.Animate().
    Alpha(1).
    ScaleX(1).
    ScaleY(1).
    SetDuration(160 * time.Millisecond).
    SetInterpolator(view.FastOutSlowIn).
    Start()

view.NewObjectAnimator(button, view.PropertyTranslationY, 8, 0).
    SetDuration(160 * time.Millisecond).
    Start()

view.NewAnimatorSet().
    PlayTogether(
        view.NewObjectAnimator(card, view.PropertyScaleX, 0.98, 1),
        view.NewObjectAnimator(card, view.PropertyScaleY, 0.98, 1),
    ).
    SetDuration(200 * time.Millisecond).
    Start()
```

`ValueAnimator`、`ObjectAnimator`、`ViewPropertyAnimator`、`AnimatorSet` 和
`StateListAnimator` 均由同一个显示帧时钟推进。取消保持当前值，正常完成和
Reduced Motion 直接提交目标值。

### 12.4 LayoutTransition

布局变化动画通过 Style 声明：

```xml
<style name="Animation.App.Layout">
    <item name="layoutTransition">@animator/layout_change</item>
</style>
```

View 或容器 Style：

```xml
<style name="Widget.App.List">
    <item name="animateLayoutChanges">true</item>
</style>
```

未在 View Style 中显式声明 `layoutTransition` 时，从 Theme 的
`layoutAnimationStyle` 获取默认 LayoutTransition。

触发范围：

- View 添加到可见树。
- View 从可见树移除。
- 可见性从 `gone` 恢复。
- bounds 发生变化且开启 layout transition。

限制：

- 布局动画不能参与最终测量和布局计算。
- 最终 bounds 必须先计算完成，再对视觉 bounds 做动画。
- 大量列表项使用 LayoutTransition 前必须启用虚拟化。
- `animateLayoutChanges=false` 时必须立即提交最终状态。

### 12.5 Window 与 Dialog 动画

Theme 引用动画 Style：

```xml
<item name="windowAnimationStyle">@style/Animation.App.Window</item>
<item name="dialogAnimationStyle">@style/Animation.App.Dialog</item>
```

动画 Style：

```xml
<style name="Animation.App.Window">
    <item name="windowEnterAnimation">@anim/window_enter</item>
    <item name="windowExitAnimation">@anim/window_exit</item>
</style>

<style name="Animation.App.Dialog">
    <item name="dialogEnterAnimation">@anim/dialog_enter</item>
    <item name="dialogExitAnimation">@anim/dialog_exit</item>
</style>
```

`res/anim/window_enter.xml`：

```xml
<set xmlns:view="urn:go-view">
    <alpha
        view:fromAlpha="0"
        view:toAlpha="1"
        view:duration="?attr/motionMedium"
        view:interpolator="fastOutSlowIn" />
    <translate
        view:fromYDelta="8dp"
        view:toYDelta="0dp"
        view:duration="?attr/motionMedium"
        view:interpolator="fastOutSlowIn" />
</set>
```

窗口动画只处理视觉属性：

```text
opacity
translation
scale
```

窗口动画不得改变：

- Window 最终尺寸。
- Window 最终位置。
- 焦点顺序。
- 模态 owner 关系。
- `transitionName` 只用于稳定共享内容身份，不参与测量和布局。

Window 层公开入口：

```go
ctx.GetWindow().AnimateWindow(true, nil)
ctx.GetWindow().AnimateWindow(false, func() {
    ctx.Finish()
})
```

`WindowController.AnimateWindow` 只播放 `windowAnimationStyle` 指向的视觉动画；
它不会修改原生 Window 的尺寸、位置、焦点或 owner 关系。

系统模态窗口已经由原生窗口负责显示和关闭；应用动画只能叠加在内容或透明度上，
不能绕过平台窗口生命周期。

### 12.6 Interpolator

第一版内置：

```text
linear
fastOutSlowIn
decelerate
accelerateDecelerate
overshoot
```

名称对应 Android 常见动画曲线语义。未知名称或非法资源引用必须在加载期报错。

Animator XML 中的 `duration`、`startDelay` 使用整数毫秒；Go Animator 使用
`time.Duration`。Style 中可以通过 Theme Motion attr 提供时长，加载时统一解析。

### 12.7 动画冲突与降级

冲突规则：

1. StateListAnimator 处理状态切换。
2. 显式 `Animate` 对其目标属性临时拥有最高优先级。
3. 显式动画结束后，StateListAnimator 接管当前状态目标值。
4. LayoutTransition 只处理布局视觉过渡，不覆盖 StateListAnimator。
5. Window animation 只处理窗口内容整体过渡。

属性所有权：

```text
background / textColor / border / radius
  -> ColorStateList / internal surface transition

translation / scale / rotation / alpha / elevation
  -> ViewTransform + StateListAnimator / ViewPropertyAnimator / ObjectAnimator
```

同一属性不能同时由 Surface Transition 和 Transform Animation 写入。

Reduced Motion：

- `Theme.Motion.Reduced=true` 时，时长按 0 处理。
- 直接提交动画最终值。
- 不做 translation、scale、rotation 或 layout transition。
- 必要的无障碍状态变化仍立即生效。

测试必须使用 ManualAnimationClock，不能依赖真实时间。

## 13. 事件配置

事件属于行为配置，不属于 Style 或 Theme。Android 的 `android:onClick` 语义通过
明确的 View 方法或 Window 级 Action Registry 实现，不使用反射查找函数名。

### 13.1 事件分类

可通过 ViewConfig/XML 声明的语义事件：

```text
onClick
onLongClick
onDoubleClick
onContextMenu
onValueChanged
onSubmit
onFocusChanged
```

只能通过 Go 绑定的底层事件：

```text
OnMouseDown
OnMouseMove
OnMouseUp
OnWheel
OnKeyDown
OnKeyUp
OnTextInput
OnComposition
OnDrag*
```

底层事件包含平台坐标、按键和 IME 细节，不进入 XML 或 Style。

### 13.2 XML 语义事件

```xml
<Button
    view:id="@+id/save"
    style="@style/Widget.App.Button.Primary"
    view:text="@string/save"
    view:onClick="saveDocument"
    view:layout_width="wrap_content"
    view:layout_height="wrap_content" />
```

```xml
<EditText
    view:id="@+id/table_name"
    style="@style/Widget.App.EditText"
    view:hint="@string/table_name_hint"
    view:onValueChanged="validateTableName"
    view:onSubmit="submitTableName" />
```

`onClick` 等属性值是稳定的 action ID，不是 Go 方法名，也不使用本地化字符串。

### 13.3 Action Registry

Action 由 Window 级注册表绑定：

```go
type ViewAction func(ctx view.Context, event *view.Event)

ctx.BindViewAction("saveDocument", func(ctx view.Context, event *view.Event) {
    // 执行保存
})

ctx.BindViewAction("validateTableName", func(ctx view.Context, event *view.Event) {
    // 校验输入
})
```

要求：

- action ID 在单个 Window 内唯一。
- 重复绑定同名 action 直接报错。
- inflation 时未知 action 直接报错。
- action 注册表属于 Window，不进入全局状态。
- Window destroy 时释放所有 action。
- action 只能在实际的 UI 事件中执行。

### 13.4 Go 事件配置

`ViewConfig` 增加 `Events`：

```go
button.ApplyConfig(view.ViewConfig{
    Style: "@style/Widget.App.Button.Primary",
    Events: view.EventConfig{
        Click:        view.Action("saveDocument"),
        LongClick:    view.Action("showSaveMenu"),
        ValueChanged: view.Handler(validateValue),
    },
})
```

`view.Action(id)` 引用 Window action；`view.Handler(fn)` 直接绑定函数。

直接绑定仍然保留为局部实现方式：

```go
button.OnClick(func(event *view.Event) {
    saveDocument()
})
```

规则：

- 同一 View、同一语义事件只能有一个主动作。
- 主动作重复配置时直接报错，不静默覆盖。
- 被动观察使用 `AddEventListener`，可以有多个。
- `Attributes` 禁止出现 `onClick` 等 `on*` key；事件统一放在 `Events`。

### 13.5 事件分发顺序

统一顺序：

```text
1. capture filters
2. Widget 内建行为
3. 当前 View 主动作
4. 当前 View 被动 listeners
5. 冒泡到父 View
6. 未 PreventDefault 时执行默认行为
```

示例：

- Button 内建行为先更新 pressed 状态，再调用 Click action。
- EditText 内建行为先更新文本和 selection，再触发 ValueChanged。
- Form 内建行为先处理 Enter，再触发 Submit。
- Disabled View 不执行主动作，也不触发悬停/点击状态动画。
- `PerformClick` 与真实指针点击经过同一条主动作路径。

事件可以：

```go
event.PreventDefault()
event.StopPropagation()
```

`StopPropagation` 只阻止祖先监听，不撤销当前 View 已经执行的主动作。

### 13.6 事件与样式边界

以下内容禁止写进 styles.xml：

```text
onClick
onLongClick
onDoubleClick
onContextMenu
onValueChanged
onSubmit
onFocusChanged
```

Style 只描述外观和动画，不能绑定业务行为。

以下属性可以放进 Style：

```text
clickable
focusable
enabled
visibility
```

它们描述 View 默认交互能力，不包含业务处理函数。

### 13.7 生命周期与线程

- Action 和 Handler 在 UI 线程执行。
- 后台工作完成后必须通过 UI 调度回到 Window。
- View detach 后不得继续调用其 action。
- Action 中 panic 必须交给 Window panic 处理器，不得静默忽略。
- Window destroy 后 action registry 不可再执行。

### 13.8 事件测试

必须覆盖：

- XML action 成功绑定。
- 未知 action 在 inflation 阶段失败。
- 重复 action 注册失败。
- 同一语义事件重复主动作失败。
- Disabled View 不执行 action。
- `PerformClick` 与真实点击结果一致。
- PreventDefault 和 StopPropagation 顺序。
- Window destroy 后 action 被释放。

## 14. 布局属性

统一采用 Android 命名：

```text
layout_width
layout_height
layout_margin
layout_marginLeft
layout_marginTop
layout_marginRight
layout_marginBottom
layout_weight
layout_gravity

layout_flexGrow
layout_flexShrink
layout_flexBasis
layout_alignSelf

layout_gridRow
layout_gridColumn
layout_gridRowSpan
layout_gridColumnSpan
```

组件内部属性仍使用非 `layout_` 前缀：

```text
padding
minWidth
minHeight
textSize
radius
borderWidth
borderColor
```

规则：

- `layout_*` 只影响父布局如何摆放 View。
- 非 `layout_*` 属性只影响 View 自身。
- `minWidth/minHeight` 与 Android 一致，不使用 `layout_` 前缀。
- `margin` 归入 LayoutParams。
- `padding` 归入 View 自身属性。
- `LayoutParams` 是布局配置解析后的结果，不再作为第二套 XML 声明。

## 15. Text Appearance

参考 Android `textAppearance`，文字样式单独复用。

```xml
<resources>
    <style name="TextAppearance.App.Body" parent="TextAppearance.Base.Body">
        <item name="textSize">?attr/textSizeBody</item>
        <item name="textColor">?attr/colorOnSurface</item>
        <item name="fontWeight">400</item>
        <item name="lineHeight">20sp</item>
    </style>

    <style name="TextAppearance.App.Label" parent="TextAppearance.Base.Label">
        <item name="textSize">?attr/textSizeLabel</item>
        <item name="fontWeight">600</item>
        <item name="letterSpacing">0.02</item>
    </style>
</resources>
```

View Style 可以声明：

```xml
<item name="textAppearance">@style/TextAppearance.App.Body</item>
```

XML 显式 `textSize`、`textColor`、`fontWeight` 会覆盖 text appearance。

## 16. Theme 属性命名

Theme attr 使用语义名称，不暴露组件实现细节：

```text
colorPrimary
colorOnPrimary
colorPrimaryContainer
colorOnPrimaryContainer
colorSecondary
colorError
colorOnError
colorErrorContainer
colorBackground
colorSurface
colorSurfaceContainer
colorOnSurface
colorOnSurfaceVariant
colorOutline
colorOutlineVariant
colorOnPrimaryDisabled
colorOnPrimaryPressed
colorOnPrimaryFocused

shapeCornerExtraSmall
shapeCornerSmall
shapeCornerMedium
shapeCornerLarge
shapeCornerExtraLarge

textSizeLabel
textSizeBody
textSizeTitle
textSizeHeadline
bodyTextAppearance

motionShort
motionMedium
motionLong
```

禁止 Theme 暴露：

```text
colorButtonBlue
colorTableHeader
colorTitleBar
```

这些属于组件专用值，应通过 Style 组合语义 Theme attr 得到。

## 17. Go 配置入口

所有控件都嵌入统一的 `View`，因此配置入口放在 `View` 方法上：

```go
button := view.NewButton(ctx, "保存")
button.ApplyConfig(view.ViewConfig{
    Style: "@style/Widget.App.Button.Primary",
    Layout: view.LayoutConfig{
        Width:  view.WrapContent,
        Height: 34,
        Margin: view.Insets{Left: 8},
    },
    Attributes: view.Attributes{
        "text":     "@string/save",
        "icon":     "@drawable/save",
        "textSize": "?attr/textSizeLabel",
    },
    Events: view.EventConfig{
        Click: view.Action("saveDocument"),
    },
})
```

同样适用于其他内置和自定义控件：

```go
table.ApplyConfig(view.ViewConfig{Style: "@style/Widget.App.TableView"})
input.ApplyConfig(view.ViewConfig{Style: "@style/Widget.App.EditText.Outlined"})
card.ApplyConfig(view.ViewConfig{Style: "@style/Widget.App.Card.Elevated"})
```

`ApplyConfig` 的语义：

- 是统一的声明式配置入口。
- 可在 View attach 前调用，也可在运行时调用。
- 合并 Theme attr、Style、Layout 和显式 Attributes。
- 合并语义事件配置，并在当前 Window 的 Action Registry 中解析。
- 多次调用时，最后一次 `ViewConfig` 是当前声明式配置基准。
- 运行时 Setter 覆盖单独保存，主题刷新不会清除 Setter 覆盖。
- 只刷新当前 View；继承属性或子 View style 变化时才刷新子树。
- XML inflation 最终也进入同一个 `ApplyConfig` 解析路径。

要求：

- `Style` 对应 XML `style`。
- `Style` 使用完整的 `@style/...` 引用，不接受裸 Style 名。
- `Layout` 是 `layout_*` 属性的唯一 Go 配置入口。
- `Attributes` 只接受非布局属性，并拒绝任何 `layout_*` key。
- `Attributes` 的非布局属性名与 XML 完全一致。
- `Events` 是语义事件的唯一 Go 配置入口。
- 代码配置可以引用资源和 Theme attr。
- 不允许代码使用另一套命名，例如 `BackgroundColor` 与 `background` 并存。
- 不提供 `view.ApplyConfig(target, config)` 全局函数入口。

建议的方法语义：

```go
func (v *View) ApplyConfig(config ViewConfig) error
```

该方法不直接绘制，只更新规范化配置、刷新解析缓存，并按需请求 layout 或
invalidate。资源、Style、Theme attr 或事件解析失败时返回明确错误。Widget 专有
属性由对应 descriptor 解析。

## 18. Widget 默认配置

每个 Widget 注册 descriptor：

```text
tag
styleable
defStyleAttr
universal attributes
widget attributes
built-in base style
```

示例：

```text
Button
  styleable: Button
  defStyleAttr: buttonStyle
  attrs:
    text
    icon
    iconGravity
```

Widget 的绘制代码只使用解析后的属性：

```text
resolvedTextStyle
resolvedBackground
resolvedBorder
resolvedPadding
resolvedState
```

删除组件中的直接 Theme 色引用和手写默认尺寸。

## 19. 主题与状态刷新

配置解析结果按来源分别缓存：

```text
resolved resource graph
resolved theme attrs
resolved style chain
resolved view config
resolved state style
```

版本变化：

| 变化 | 刷新范围 |
|---|---|
| Theme attr 颜色变化 | 依赖该 attr 的 appearance 和 state |
| Theme 尺寸/字体变化 | 依赖该 attr 的 layout 和 appearance |
| Window Theme 切换 | 当前 Window 的 View 树 |
| View style 变化 | 当前 View 子树 |
| 单个 XML/code 属性变化 | 当前 View |
| selector 状态变化 | 当前 View 的状态样式 |

禁止每帧解析 style 或查找资源。解析发生在 View attach、configuration commit、
theme change 和 style change 时。

## 20. 运行时 Setter 规则

Setter 仍可用于业务运行态，但不是视觉设计的首选入口。

规则：

- `button.SetEnabled(false)` 属于状态变化。
- `label.SetText(...)` 属于内容变化。
- `view.SetBackgroundColor(...)` 属于显式运行时覆盖。
- 显式覆盖必须记录来源，Theme 刷新后仍保留。
- 清除运行时覆盖后，应恢复 Style/Theme 计算结果。

不能由 Setter 写入一份默认值，再由 `applyTheme` 在主题切换时覆盖回去。

### 20.1 单独设置内容与状态

业务内容、输入值和运行状态继续使用对应 Widget 的明确方法：

```go
button.SetText("保存")
button.SetEnabled(false)
button.SetVisibility(view.Visible)
button.SetContentDescription("保存当前文档")

input.SetText("customers")
input.SetHint("输入表名")
input.SetEnabled(false)
```

这些属性属于运行时 View 状态，不需要构造新的 `ViewConfig`。

### 20.2 单独设置布局属性

运行期间确实需要改变尺寸或位置时，可以使用布局 Setter：

```go
button.SetWidth(120)
button.SetHeight(34)
button.SetMargins(8, 0, 0, 0)
button.SetMinimumHeight(34)
```

也可以通过完整 LayoutParams 一次修改：

```go
button.SetLayoutParams(view.LayoutParams{
    Width:   120,
    Height:  34,
    Margins: view.Insets{Left: 8},
})
```

声明式初始布局优先使用 `ApplyConfig.Layout`；运行期间再使用上述 Setter。不要在
同一个实例中同时维护两份相互矛盾的布局声明。

清除运行时布局覆盖：

```go
button.ClearLayoutOverride()
```

该方法恢复 `ApplyConfig.Layout` 计算出的结果，不修改 Style 和普通视觉属性。

### 20.3 单独设置运行时视觉覆盖

临时高亮、错误提示或主题外预览等场景，可以单独覆盖视觉属性：

```go
button.SetBackgroundColor(view.Hex("#B91C1C"))
button.SetTextColor(view.Hex("#FFFFFF"))
button.SetBorder(1, view.Hex("#FCA5A5"))
button.SetRadius(8)

button.ClearOverride("background")
button.ClearOverride("textColor")
```

这些调用是运行时覆盖，优先级高于 Style 和 Theme。清除覆盖后，View 应恢复到
`ApplyConfig` 与 Theme 计算出的结果。

统一清除入口：

```go
func (v *View) ClearOverride(name string)
```

清除只删除指定属性的运行时覆盖，不改变 `ViewConfig`、Style parent 或其他属性。
`name` 使用规范化 attr 名，例如 `background`、`textColor`，不接受
`layout_*`；布局覆盖通过 LayoutParams Setter 和 `ClearLayoutOverride` 管理。

正常业务界面不应使用这种方式重复搭建整套按钮样式。完整外观应放进 Style：

```xml
<style name="Widget.App.Button.Danger.Outlined" parent="Widget.App.Button.Danger">
    <item name="background">?attr/colorError</item>
    <item name="textColor">?attr/colorOnError</item>
    <item name="borderWidth">1dp</item>
    <item name="borderColor">?attr/colorErrorContainer</item>
    <item name="radius">?attr/shapeCornerSmall</item>
</style>
```

```go
button.ApplyConfig(view.ViewConfig{
    Style: "@style/Widget.App.Button.Danger.Outlined",
})
```

### 20.4 单独声明一个资源或 Theme attr

Go 构造时，只需要声明一个带资源引用的属性，可以只填写对应的 `Attributes`：

```go
button.ApplyConfig(view.ViewConfig{
    Style: "@style/Widget.App.Button",
    Attributes: view.Attributes{
        "text": "@string/save",
    },
})

input.ApplyConfig(view.ViewConfig{
    Style: "@style/Widget.App.EditText",
    Attributes: view.Attributes{
        "hint": "@string/table_name_hint",
    },
})

title.ApplyConfig(view.ViewConfig{
    Style: "@style/Widget.App.TextView.Title",
    Attributes: view.Attributes{
        "textColor": "?attr/colorPrimary",
    },
})
```

`ApplyConfig` 应作为该 View 的完整声明式配置基准。需要增加多个声明式属性时，在
同一个 `ViewConfig` 中一次传入，不通过连续多次 `ApplyConfig` 拼装配置。

### 20.5 XML 中单独覆盖一个属性

View 已有 Style 时，布局中只需声明与默认值不同的属性：

```xml
<Button
    view:id="@+id/save"
    style="@style/Widget.App.Button.Primary"
    view:text="@string/save"
    view:layout_width="wrap_content"
    view:layout_height="wrap_content" />
```

例如只有上下间距不同：

```xml
<Button
    style="@style/Widget.App.Button.Primary"
    view:text="@string/save"
    view:layout_marginTop="8dp"
    view:layout_marginBottom="8dp" />
```

只有文字颜色使用 Theme attr：

```xml
<TextView
    style="@style/Widget.App.TextView.Body"
    view:text="@string/description"
    view:textColor="?attr/colorOnSurfaceVariant" />
```

XML 显式属性只覆盖当前属性，Style 中未冲突的属性继续生效。

### 20.6 选择原则

| 场景 | 使用方式 |
|---|---|
| 组件初始完整外观 | `style` / `ApplyConfig.Style` |
| Go 初始的单个资源属性 | `ApplyConfig.Attributes` |
| XML 中单个属性差异 | `view:*` 显式属性 |
| 文本、输入值、启用状态变化 | Widget 专用 Setter |
| 运行期调整尺寸 | 布局 Setter 或 LayoutParams |
| 临时视觉覆盖 | 视觉 Setter |
| 可复用视觉变体 | `styles.xml` |

## 21. 错误与诊断

加载阶段直接报错：

- 未声明 attr
- Style parent 不存在
- Style 循环继承
- 资源类型不匹配
- Theme attr 未定义
- selector 没有任何默认 item
- `@+id` 与已有资源 ID 冲突
- enum/boolean/dimension 格式错误
- Style 中出现 `on*` 事件属性
- XML 引用了未注册 action
- 同一 Window 重复注册 action ID
- 同一 View 的同一语义事件配置了多个主动作

诊断至少包含：

```text
文件
资源名
Style 名
View tag
View id
属性名
属性值
继承来源
```

禁止静默回退到透明色、零尺寸或默认字体。

## 22. 代码目录

```text
view/
  config.go               ViewConfig、LayoutConfig、Attributes
  config_apply.go         统一 ApplyConfig 合并链
  config_state_apply.go   配置状态与 selector
  theme_attrs.go          Theme attr 映射和动态解析
  resources_config.go     Style、attr、declare-styleable 和格式校验
  inflate_config.go       XML Style、defStyleAttr、textAppearance
  property_animation.go   ValueAnimator / ObjectAnimator / AnimatorSet
  layout_transition.go    LayoutTransition
  window_animation.go     Window / Dialog 动画资源
  transform.go            ViewTransform 与不可变 Matrix
  inflate.go              XML View 与子节点构建
  inflate_attrs.go        按 descriptor 应用属性
  resources.go            加载 values/layout/color/animator/anim
  style.go                解析结果和状态绘制
  theme.go                语义 Theme 定义
  animation.go            帧驱动和运行时动画状态
  root_animation.go       统一 Window 动画帧调度
  render_node.go          不可变绘制命令
  scene_snapshot.go       不可变 FrameScene 节点变换
  widget_*.go             标准 Widget 与默认 Style 绑定

window/
  context_actions.go      语义 action ID 生命周期
  context_ui.go           Window 动画入口

material/
  theme.go                Material Theme attr 与 palette
  recipes.go              Material XML 配方和默认 Style
  button.go               Material Button
  textfield.go            Material TextField
  card.go                 Material Card
  switch.go               Material Switch
  slider.go               Material Slider
  stepper.go              Material Stepper
```

主要测试：

```text
view/config_test.go
view/style_test.go
view/state_test.go
view/event_test.go
view/event_subscription_test.go
view/frame_scene_test.go
view/property_animation_test.go
internal/softcanvas/canvas_test.go
internal/win32/canvas_windows_test.go
internal/win32/path_d2d_windows_test.go
app_test.go
```

## 23. 验收标准

1. Go 配置和 XML 配置生成相同的规范化 ViewConfig。
2. 所有 View 都通过同名 `ApplyConfig(view.ViewConfig)` 应用配置。
3. `style`、parent、Theme attr、XML 显式属性和 Setter 的优先级有完整测试。
4. Light/Dark/System Theme 切换后无需重建 View。
5. 所有标准状态由 selector 驱动。
6. 内置组件不存在硬编码设计颜色。
7. 同类控件的字体、圆角、间距、边框和状态表现一致。
8. 组件专有属性全部通过 attrs descriptor 注册。
9. 非法资源、未知 attr、类型错误和循环 parent 均产生明确错误。
10. Headless golden 截图覆盖 Button、EditText、Table、Tree、Tab、Dialog。
11. `?attr/...` 保持动态引用，主题切换后不会残留旧颜色。
12. StateListAnimator、属性动画、LayoutTransition 和 Window Animation 均有独立测试。
13. Reduced Motion 下所有动画直接提交最终状态。
14. 动画暂停、恢复、取消和 View detach 行为有确定性时钟测试。
15. `ClearOverride(name)` 能恢复指定属性到 Style/Theme 计算结果。
16. `ClearLayoutOverride()` 能恢复 ApplyConfig 的声明式布局。
17. XML/ViewConfig 语义事件通过 Window Action Registry 正确解析。
18. 未知、重复或冲突的 action 在加载阶段失败。
19. 事件分发顺序、Disabled 行为和 Window 销毁清理有完整测试。
20. View 变换不改变 layout bounds，并正确影响绘制、裁剪和 hit testing。
21. FrameScene 保存不可变 transform matrix 和 alpha。
22. Windows、macOS、X11、Headless 动画输出一致。

## 24. 最终结论

统一配置采用 Android View 的资源模型：

```text
declare-styleable
  + theme attr
  + defStyleAttr
  + style parent
  + XML overrides
  + Color State List
  + immutable View / FrameScene transforms
  + StateListAnimator / LayoutTransition / Window Animation
  + EventConfig / Window Action Registry
  + View.ApplyConfig
  + runtime overrides
```

不采用动态类名、组合规则或组件内部独立主题逻辑。

这套模型与 Android 开发者的既有认知一致，也能让 Go 代码、XML 布局、主题资源和
状态选择器共享同一条解析链。
