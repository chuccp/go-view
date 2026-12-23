package material

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/chuccp/go-view/view"
)

var namedRecipes = struct {
	sync.RWMutex
	items map[string][]xmlRecipeAttribute
}{items: make(map[string][]xmlRecipeAttribute)}

type xmlRecipeAttribute struct {
	name  string
	value string
}

// RegisterRecipe installs a narrow named XML recipe. Recipes are flat
// attribute sets and cannot reference another recipe, avoiding selector and
// inheritance complexity.
func RegisterRecipe(name string, attributes map[string]string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, " \t\r\n") {
		return fmt.Errorf("invalid Material recipe name %q", name)
	}
	if len(attributes) == 0 {
		return fmt.Errorf("Material recipe %q has no attributes", name)
	}
	ordered := make([]xmlRecipeAttribute, 0, len(attributes))
	for key, value := range attributes {
		if key == "style" {
			return fmt.Errorf("Material recipe %q cannot reference style", name)
		}
		ordered = append(ordered, xmlRecipeAttribute{name: key, value: value})
	}
	namedRecipes.Lock()
	defer namedRecipes.Unlock()
	if _, exists := namedRecipes.items[name]; exists {
		return fmt.Errorf("Material recipe %q already exists", name)
	}
	namedRecipes.items[name] = ordered
	return nil
}

// UnregisterRecipe removes a named XML recipe.
func UnregisterRecipe(name string) bool {
	namedRecipes.Lock()
	defer namedRecipes.Unlock()
	_, exists := namedRecipes.items[name]
	delete(namedRecipes.items, name)
	return exists
}

func applyRecipe(
	name string,
	resources *view.Resources,
	setter view.XMLAttributeSetter,
) error {
	namedRecipes.RLock()
	attributes, ok := namedRecipes.items[name]
	namedRecipes.RUnlock()
	if !ok {
		return fmt.Errorf("Material recipe %q not found", name)
	}
	for _, attr := range attributes {
		if err := setter.SetXMLAttribute(attr.name, attr.value, resources); err != nil {
			return err
		}
	}
	return nil
}

// RegisterXML installs the initial Material XML tags. Registration is
// explicit, matching the framework's no-init rule.
func RegisterXML() error {
	registered := make([]string, 0, 8)
	register := func(name string, factory func(view.Context) view.ViewRef) error {
		if err := view.RegisterViewTag(name, factory); err != nil {
			for _, installed := range registered {
				view.UnregisterViewTag(installed)
			}
			return err
		}
		registered = append(registered, name)
		return nil
	}
	if err := register("MaterialButton", func(ctx view.Context) view.ViewRef {
		button := NewButton(ctx, "")
		button.SetXMLAttributeSetter(&buttonXMLSetter{
			button: button,
			size:   ButtonMedium,
		})
		return button
	}); err != nil {
		return err
	}
	if err := register("MaterialTextField", func(ctx view.Context) view.ViewRef {
		return NewTextField(ctx, "")
	}); err != nil {
		return err
	}
	if err := register("MaterialCard", func(ctx view.Context) view.ViewRef {
		card := NewCard(ctx)
		card.SetXMLAttributeSetter(card)
		return card
	}); err != nil {
		return err
	}
	if err := register("MaterialSwitch", func(ctx view.Context) view.ViewRef {
		return NewSwitch(ctx)
	}); err != nil {
		return err
	}
	if err := register("MaterialSlider", func(ctx view.Context) view.ViewRef {
		return NewSlider(ctx)
	}); err != nil {
		return err
	}
	if err := register("MaterialIconButton", func(ctx view.Context) view.ViewRef {
		button := view.NewButton(ctx)
		StyleIconButton(button, Text)
		button.SetXMLAttributeSetter(&buttonXMLSetter{
			button: button, variant: Text, size: ButtonSmall,
		})
		return button
	}); err != nil {
		return err
	}
	if err := register("MaterialDivider", func(ctx view.Context) view.ViewRef {
		return NewDivider(ctx)
	}); err != nil {
		return err
	}
	if err := register("MaterialStepper", func(ctx view.Context) view.ViewRef {
		return NewStepper(ctx)
	}); err != nil {
		return err
	}
	return nil
}

// UnregisterXML removes tags installed by RegisterXML.
func UnregisterXML() {
	view.UnregisterViewTag("MaterialButton")
	view.UnregisterViewTag("MaterialTextField")
	view.UnregisterViewTag("MaterialCard")
	view.UnregisterViewTag("MaterialSwitch")
	view.UnregisterViewTag("MaterialSlider")
	view.UnregisterViewTag("MaterialIconButton")
	view.UnregisterViewTag("MaterialDivider")
	view.UnregisterViewTag("MaterialStepper")
}

type buttonXMLSetter struct {
	button  *view.Button
	variant ButtonVariant
	size    ButtonSize
}

func (s *buttonXMLSetter) SetXMLAttribute(
	name, value string,
	resources *view.Resources,
) error {
	switch name {
	case "style":
		return applyRecipe(value, resources, s)
	case "text":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		s.button.SetText(text)
	case "variant":
		variant, err := parseButtonVariant(value)
		if err != nil {
			return err
		}
		s.variant = variant
		StyleButton(s.button, variant)
		SetButtonSize(s.button, s.size)
	case "size":
		size, err := parseButtonSize(value)
		if err != nil {
			return err
		}
		s.size = size
		SetButtonSize(s.button, size)
	default:
		return fmt.Errorf("unknown attribute %q on <MaterialButton>", name)
	}
	return nil
}

func (f *TextField) SetXMLAttribute(
	name, value string,
	resources *view.Resources,
) error {
	switch name {
	case "style":
		return applyRecipe(value, resources, f)
	case "text":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		f.SetText(text)
	case "label":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		f.SetLabel(text)
	case "hint":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		f.SetHint(text)
	case "supportingText":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		f.SetSupportingText(text)
	case "error":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		f.SetError(text)
	case "variant":
		variant, err := parseTextFieldVariant(value)
		if err != nil {
			return err
		}
		f.Variant = variant
		f.Edit.RefreshStateStyle()
		f.syncAppearance()
	default:
		return fmt.Errorf("unknown attribute %q on <MaterialTextField>", name)
	}
	return nil
}

func (c *Card) SetXMLAttribute(
	name, value string,
	resources *view.Resources,
) error {
	switch name {
	case "style":
		return applyRecipe(value, resources, c)
	case "variant":
		variant, err := parseCardVariant(value)
		if err != nil {
			return err
		}
		c.Variant = variant
		elevation := c.Elevation
		if variant == CardElevated && elevation <= 0 {
			elevation = 1
		}
		c.Elevation = elevation
		c.SetStateStyleProvider(&cardStyleProvider{variant: variant, elevation: elevation})
	case "shape":
		shape, err := parseShape(value)
		if err != nil {
			return err
		}
		shapes := shapesOf(c.Theme())
		var radius float32
		switch shape {
		case "extraSmall":
			radius = shapes.XS
		case "small":
			radius = shapes.S
		case "medium":
			radius = shapes.M
		case "large":
			radius = shapes.L
		case "extraLarge":
			radius = shapes.XL
		case "full":
			radius = shapes.Full
		}
		c.SetRadius(radius)
	case "elevation":
		elevation, err := strconv.ParseFloat(value, 32)
		if err != nil || elevation < 0 || elevation > 5 {
			return fmt.Errorf("invalid elevation %q", value)
		}
		c.Elevation = float32(elevation)
		c.SetStateStyleProvider(&cardStyleProvider{
			variant: c.Variant, elevation: c.Elevation,
		})
	default:
		return fmt.Errorf("unknown attribute %q on <MaterialCard>", name)
	}
	return nil
}

func (s *Switch) SetXMLAttribute(
	name, value string,
	resources *view.Resources,
) error {
	switch name {
	case "style":
		return applyRecipe(value, resources, s)
	case "checked":
		checked, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("invalid checked value %q", value)
		}
		s.SetChecked(checked)
	case "label":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		s.SetContentDescription(text)
	default:
		return fmt.Errorf("unknown attribute %q on <MaterialSwitch>", name)
	}
	return nil
}

func (s *Slider) SetXMLAttribute(
	name, value string,
	resources *view.Resources,
) error {
	switch name {
	case "style":
		return applyRecipe(value, resources, s)
	case "min":
		minimum, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid minimum %q", value)
		}
		s.SetRange(float32(minimum), s.max, s.step)
	case "max":
		maximum, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid maximum %q", value)
		}
		s.SetRange(s.min, float32(maximum), s.step)
	case "step":
		step, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid step %q", value)
		}
		s.SetRange(s.min, s.max, float32(step))
	case "value":
		number, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid value %q", value)
		}
		s.SetValue(float32(number))
	case "label":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		s.SetContentDescription(text)
	default:
		return fmt.Errorf("unknown attribute %q on <MaterialSlider>", name)
	}
	return nil
}

func (s *Stepper) SetXMLAttribute(
	name, value string,
	resources *view.Resources,
) error {
	switch name {
	case "style":
		return applyRecipe(value, resources, s)
	case "min":
		minimum, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid minimum %q", value)
		}
		s.SetRange(float32(minimum), s.max, s.step)
	case "max":
		maximum, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid maximum %q", value)
		}
		s.SetRange(s.min, float32(maximum), s.step)
	case "step":
		step, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid step %q", value)
		}
		s.SetRange(s.min, s.max, float32(step))
	case "value":
		number, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return fmt.Errorf("invalid value %q", value)
		}
		s.SetValue(float32(number))
	case "label":
		text, err := xmlString(value, resources)
		if err != nil {
			return err
		}
		s.SetContentDescription(text)
	default:
		return fmt.Errorf("unknown attribute %q on <MaterialStepper>", name)
	}
	return nil
}

func xmlString(value string, resources *view.Resources) (string, error) {
	if strings.HasPrefix(value, "@string/") {
		name := strings.TrimPrefix(value, "@string/")
		text, ok := resources.String(name)
		if !ok {
			return "", fmt.Errorf("string resource %q not found", name)
		}
		return text, nil
	}
	return value, nil
}

func parseButtonVariant(value string) (ButtonVariant, error) {
	switch value {
	case "filled":
		return Filled, nil
	case "tonal":
		return Tonal, nil
	case "outlined":
		return Outlined, nil
	case "text":
		return Text, nil
	case "elevated":
		return Elevated, nil
	default:
		return Filled, fmt.Errorf("invalid button variant %q", value)
	}
}

func parseButtonSize(value string) (ButtonSize, error) {
	switch value {
	case "small":
		return ButtonSmall, nil
	case "medium":
		return ButtonMedium, nil
	case "large":
		return ButtonLarge, nil
	default:
		return ButtonMedium, fmt.Errorf("invalid button size %q", value)
	}
}

func parseTextFieldVariant(value string) (TextFieldVariant, error) {
	switch value {
	case "filled":
		return TextFieldFilled, nil
	case "outlined":
		return TextFieldOutlined, nil
	default:
		return TextFieldFilled, fmt.Errorf("invalid text field variant %q", value)
	}
}

func parseCardVariant(value string) (CardVariant, error) {
	switch value {
	case "elevated":
		return CardElevated, nil
	case "filled":
		return CardFilled, nil
	case "outlined":
		return CardOutlined, nil
	default:
		return CardElevated, fmt.Errorf("invalid card variant %q", value)
	}
}

func parseShape(value string) (string, error) {
	switch value {
	case "extraSmall", "small", "medium", "large", "extraLarge", "full":
		return value, nil
	default:
		return "", fmt.Errorf("invalid shape %q", value)
	}
}
