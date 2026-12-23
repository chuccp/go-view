# 资源、XML 与 i18n

## 资源目录

```text
res/
  layout/
    main.xml
  values/
    strings.xml
    colors.xml
    dimens.xml
  drawable/
    logo.png
    avatar.jpg
```

从目录：

```go
goview.New(goview.WithResourceDir("./res"))
```

从 `embed.FS`：

```go
//go:embed res
var resFS embed.FS

resources, err := fs.Sub(resFS, "res")
if err != nil {
	return err
}

goview.New(goview.WithResourceFS(resources))
```

## Values

```xml
<resources>
    <string name="app_title">My App</string>
    <color name="accent">#2563EB</color>
    <dimen name="page_padding">24dp</dimen>
</resources>
```

在 XML 中引用：

```xml
<TextView
    text="@string/app_title"
    textColor="@color/accent"
    padding="@dimen/page_padding" />
```

## Layout XML

```xml
<LinearLayout
    orientation="vertical"
    width="match_parent"
    height="match_parent"
    padding="24dp">

    <TextView
        id="title"
        text="Hello"
        textSize="22sp"
        bold="true"
        width="wrap_content"
        height="wrap_content" />

    <Button
        id="save"
        text="Save"
        width="wrap_content"
        height="wrap_content" />
</LinearLayout>
```

Inflate：

```go
root, err := ctx.InflateLayout("main")
if err != nil {
	return
}
ctx.SetContentView(root)
```

查找：

```go
title, ok := ctx.FindViewById[view.TextView]("title")
```

也可使用：

- `FindViewByName`
- `FindViewByTag`
- `GetContentViewLayout`

## 自定义 XML 标签

```go
view.RegisterViewTag("ChartCard", func(ctx view.Context) view.ViewRef {
	return NewChartCard(ctx)
})
```

自定义属性：

```go
func (c *ChartCard) SetXMLAttribute(
	name, value string,
	resources *view.Resources,
) error {
	switch name {
	case "title":
		c.SetTitle(value)
		return nil
	default:
		return fmt.Errorf("unknown attribute %s", name)
	}
}
```

自定义容器实现：

```go
func (c *ChartCard) XMLContainer() *view.ViewGroup {
	return c.Body
}
```

## Drawable

支持的静态格式：

- PNG
- JPEG
- GIF 首帧

```go
resource := ctx.Resources()
image, ok := resource.Image("logo")
```

运行时动态图片优先使用 `view.ImageLoader`。

## i18n Catalog

每个语言一个 JSON 文件：

```json
{
  "@@locale": "zh-Hans",
  "hello": "你好 {name}",
  "saved": "{count, plural, =0 {没有连接} one {# 个连接} other {# 个连接}}"
}
```

加载：

```go
//go:embed locale
var localeFS embed.FS

catalogs, err := fs.Sub(localeFS, "locale")
if err != nil {
	return err
}

catalog, err := i18n.NewCatalog(catalogs, "zh-Hans")
if err != nil {
	return err
}
i18n.Register(catalog)
```

语言标签必须是合法 BCP 47：

```text
zh-Hans
en-US
pt-BR
```

不接受旧式：

```text
zh_CN
en_US
```

## 翻译

```go
text := i18n.T("hello", "name", "Ada")

text = i18n.Format("en-US", "saved",
	i18n.Args("count", 3))
```

切换语言：

```go
i18n.SetLocale("en-US")
```

非法标签不会改变当前 Locale。

监听：

```go
cancel := i18n.OnLocaleChanged(func(locale string) {
	// 刷新使用 translated text 的 UI
})
defer cancel()
```

语言菜单：

```go
for _, tag := range i18n.Languages() {
	label := i18n.Autonym(tag)
	// add menu item
}
```

`Autonym` 使用 `x/text/language/display`，不依赖手写语言名称表。

## Window Locale

```go
goview.New(goview.WithLocale("zh-Hans"))

ctx.GetWindow().SetLocale("en-US")
```

Window Configuration 会收到规范化后的 BCP 47 tag。应用负责重新加载与 Locale 相关的资源
和文案。

## 资源错误

加载阶段应直接失败：

- XML 结构错误
- 未知 View tag
- 重复资源名
- 非法颜色或尺寸
- 不支持的 drawable 格式

不要以默认值静默掩盖布局资源损坏。
