package window

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
)

const injectTag = "inject"

var (
	errNilDependencyRegistry = errors.New("goview: nil DependencyRegistry")
	errNilDependencyTarget   = errors.New("goview: nil dependency target")
)

// DependencyProvider lets an Application register application-scoped
// dependencies during startup.
type DependencyProvider interface {
	ProvideDependencies(*DependencyRegistry)
}

// DependencyRegistry stores application-scoped values by their type. A value
// is identified by reflect.Type only; there are no names.
type DependencyRegistry struct {
	mu        sync.Mutex
	values    map[reflect.Type]any
	factories map[reflect.Type]func(Application) any
	order     []reflect.Type
}

// NewDependencyRegistry returns an empty dependency registry.
func NewDependencyRegistry() *DependencyRegistry {
	return &DependencyRegistry{
		values:    make(map[reflect.Type]any),
		factories: make(map[reflect.Type]func(Application) any),
	}
}

// Inject registers or replaces value under reflect.TypeOf(value). Replacing a
// value keeps its original position in the assignable-lookup order.
func (r *DependencyRegistry) Inject(value any) error {
	if r == nil {
		return errNilDependencyRegistry
	}
	if isNilValue(value) {
		return fmt.Errorf("goview: nil dependency %s", reflect.TypeOf(value))
	}
	typ := reflect.TypeOf(value)
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, hasValue := r.values[typ]; !hasValue {
		if _, hasFactory := r.factories[typ]; !hasFactory {
			r.order = append(r.order, typ)
		}
	}
	r.values[typ] = value
	delete(r.factories, typ)
	return nil
}

// InjectFactory registers or replaces a dependency factory keyed by T. The
// factory runs once during startup, after Application.OnCreate and
// ProvideDependencies, before the root Window is created.
func (r *DependencyRegistry) InjectFactory[T any](factory func(Application) T) error {
	if r == nil {
		return errNilDependencyRegistry
	}
	if factory == nil {
		return fmt.Errorf("goview: dependency %s factory is nil", reflect.TypeFor[T]())
	}
	typ := reflect.TypeFor[T]()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, hasValue := r.values[typ]; !hasValue {
		if _, hasFactory := r.factories[typ]; !hasFactory {
			r.order = append(r.order, typ)
		}
	}
	delete(r.values, typ)
	r.factories[typ] = func(app Application) any {
		return factory(app)
	}
	return nil
}

// Dependency returns the dependency assignable to T. It first looks for an
// exact type match, then checks registered values in registration order for
// the first assignable type, so interface lookups work.
func (r *DependencyRegistry) Dependency[T any]() (T, bool) {
	var zero T
	value, ok := r.find(reflect.TypeFor[T]())
	if !ok {
		return zero, false
	}
	typed, ok := value.(T)
	return typed, ok
}

func (r *DependencyRegistry) find(typ reflect.Type) (any, bool) {
	if r == nil || typ == nil {
		return nil, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if value, ok := r.values[typ]; ok {
		return value, true
	}
	for _, key := range r.order {
		value := r.values[key]
		if value == nil {
			continue
		}
		if reflect.TypeOf(value).AssignableTo(typ) {
			return value, true
		}
	}
	return nil, false
}

// Resolve creates every registered dependency factory. It is called during
// startup and is intentionally eager so failures happen before a Window is
// created.
func (r *DependencyRegistry) Resolve(app Application) error {
	if r == nil {
		return errNilDependencyRegistry
	}
	for {
		r.mu.Lock()
		types := make([]reflect.Type, 0, len(r.factories))
		for typ := range r.factories {
			types = append(types, typ)
		}
		r.mu.Unlock()
		if len(types) == 0 {
			return nil
		}
		slices.SortFunc(types, func(a, b reflect.Type) int { return cmp.Compare(a.String(), b.String()) })
		for _, typ := range types {
			r.mu.Lock()
			factory := r.factories[typ]
			r.mu.Unlock()
			if factory == nil {
				continue
			}
			value, err := callDependencyFactory(typ, factory, app)
			if err != nil {
				return err
			}
			r.mu.Lock()
			delete(r.factories, typ)
			if _, exists := r.values[typ]; !exists {
				r.order = append(r.order, typ)
			}
			r.values[typ] = value
			r.mu.Unlock()
		}
	}
}

func callDependencyFactory(typ reflect.Type, factory func(Application) any, app Application) (value any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("goview: dependency %s factory panic: %v", typ, recovered)
		}
	}()
	value = factory(app)
	if isNilValue(value) {
		return nil, fmt.Errorf("goview: dependency %s factory returned nil", typ)
	}
	return value, nil
}

// InjectInto fills exported struct fields tagged with `inject:""`. The field
// type is the lookup key; tag values are ignored except "-", which skips the
// field. Missing dependencies and incompatible field types are reported.
func (r *DependencyRegistry) InjectInto(target any) error {
	if r == nil {
		return errNilDependencyRegistry
	}
	if target == nil {
		return errNilDependencyTarget
	}
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return errors.New("goview: dependency target must be a non-nil pointer")
	}
	return r.injectStruct(value.Elem(), true)
}

func (r *DependencyRegistry) injectAvailableInto(target any) error {
	if r == nil {
		return errNilDependencyRegistry
	}
	if target == nil {
		return errNilDependencyTarget
	}
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return errors.New("goview: dependency target must be a non-nil pointer")
	}
	return r.injectStruct(value.Elem(), false)
}

func (r *DependencyRegistry) injectStruct(value reflect.Value, requireAll bool) error {
	if value.Kind() != reflect.Struct {
		return nil
	}
	typ := value.Type()
	for i := 0; i < value.NumField(); i++ {
		fieldType := typ.Field(i)
		field := value.Field(i)
		tag, tagged := fieldType.Tag.Lookup(injectTag)
		if tagged {
			if tag == "-" {
				continue
			}
			if fieldType.PkgPath != "" {
				return fmt.Errorf("goview: cannot inject unexported field %s.%s", typ, fieldType.Name)
			}
			if !field.CanSet() {
				return fmt.Errorf("goview: cannot set dependency field %s.%s", typ, fieldType.Name)
			}
			dependency, ok := r.find(field.Type())
			if !ok {
				if !requireAll {
					continue
				}
				return fmt.Errorf("goview: dependency %s required by %s.%s is not registered", field.Type(), typ, fieldType.Name)
			}
			dependencyValue := reflect.ValueOf(dependency)
			if !dependencyValue.Type().AssignableTo(field.Type()) {
				return fmt.Errorf(
					"goview: dependency %s has type %s, field %s.%s requires %s",
					field.Type(),
					dependencyValue.Type(),
					typ,
					fieldType.Name,
					field.Type(),
				)
			}
			field.Set(dependencyValue)
			continue
		}
		if !fieldType.Anonymous {
			continue
		}
		switch field.Kind() {
		case reflect.Struct:
			if err := r.injectStruct(field, requireAll); err != nil {
				return err
			}
		}
	}
	return nil
}

func isNilValue(value any) bool {
	if value == nil {
		return true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Pointer, reflect.Slice:
		return rv.IsNil()
	default:
		return false
	}
}
