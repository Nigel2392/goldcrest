package goldcrest

import (
	"fmt"
	"iter"
	"reflect"
	"slices"
)

var DefaultRegistry = make(HookRegistry)

type hookDataFlag uint8

const (
	hdFlagInvalid         hookDataFlag = iota
	hdFlagNonZeroOrdering hookDataFlag = 1 << iota
	hdFlagCached
)

type hookData struct {
	flag   hookDataFlag
	hooks  []*_Hook
	chooks any // cached
}

type _Hook struct {
	NumArgs  int
	Variadic bool
	VFunc    reflect.Value
	TFunc    reflect.Type
	Order    int
	Func     interface{}
}

// Create a new hook
func newHook(order int, f interface{}) *_Hook {
	if h, ok := f.(*_Hook); ok {
		return h
	}

	if h, ok := f.(_Hook); ok {
		return &h
	}

	var (
		vFunc = reflect.ValueOf(f)
		tFunc = vFunc.Type()
	)

	if tFunc.Kind() != reflect.Func {
		panic(fmt.Sprintf("expected function, got %T", f))
	}

	return &_Hook{
		NumArgs:  tFunc.NumIn(),
		Variadic: tFunc.IsVariadic(),
		VFunc:    vFunc,
		TFunc:    tFunc,
		Order:    order,
		Func:     f,
	}
}

type HookRegistry map[string]hookData

func (r HookRegistry) Connect[T any](hookName string) Hook[T] {
	if _, ok := r[hookName]; ok {
		panic("hook cannot be connected multiple times")
	}

	return &hook[T]{
		name:     hookName,
		registry: r,
	}
}

func (h HookRegistry) Register(identifier string, order int, hooks ...interface{}) {
	var d, ok = h[identifier]
	if !ok {
		d.hooks = make([]*_Hook, 0)
	}

	if len(hooks) > 0 {
		d.flag = d.flag &^ hdFlagCached
	}

	for _, hook := range hooks {
		hookVal := newHook(order, hook)

		if hookVal.Order != 0 {
			d.flag = d.flag | hdFlagNonZeroOrdering
		}

		d.hooks = append(d.hooks, hookVal)
	}

	h[identifier] = d
}

// Get the hooks, casting the interfaces back to functions
func (r HookRegistry) Get[T any](identifiers ...string) (h []T) {
	if len(identifiers) == 0 {
		panic("no identifiers provided")
	}

	if len(r) == 0 {
		return nil
	}

	var hookList = make([]T, 0)
	for _, identifier := range identifiers {
		var hd, ok = r[identifier]
		if !ok {
			continue
		}

		if hd.flag&hdFlagCached == hdFlagCached {
			v, ok := hd.chooks.([]T)
			if ok {
				hookList = append(hookList, v...)
				continue
			}
		}

		if hd.flag&hdFlagNonZeroOrdering != hdFlagNonZeroOrdering {
			goto buildHooks
		}

		// Sort the hooks by order.
		slices.SortFunc(hd.hooks, func(i, j *_Hook) int {
			// Sort by order, the higher the order the later it is called
			if i.Order < j.Order {
				return -1
			} else if i.Order > j.Order {
				return 1
			}
			return 0
		})

	buildHooks:
		// Cast the hooks back to function types
		cachedHooks := make([]T, len(hd.hooks))
		typeOfT := reflect.TypeFor[T]()

		for i, hook := range hd.hooks {
			if hook.TFunc.ConvertibleTo(typeOfT) {
				cachedHooks[i] = hook.VFunc.Convert(typeOfT).Interface().(T)
			} else {
				panic(fmt.Sprintf("hook %d is not of type %T but %s, cannot convert.", i, hook.Func, typeOfT))
			}
		}

		hd.chooks = cachedHooks
		hd.flag = hd.flag | hdFlagCached
		hookList = append(hookList, cachedHooks...)
	}

	return hookList
}

// Get the hooks, casting the interfaces back to functions
func (r HookRegistry) GetIter[T any](identifiers ...string) iter.Seq[T] {
	if len(identifiers) == 0 {
		panic("no identifiers provided")
	}

	var zero T
	return func(yield func(T) bool) {
		for _, identifier := range identifiers {
			var hd, ok = r[identifier]
			if !ok {
				yield(zero)
				return
			}

			if hd.flag&hdFlagCached == hdFlagCached {
				v, ok := hd.chooks.([]T)
				if ok {
					slices.Values(v)(yield)
					continue
				}
			}

			if hd.flag&hdFlagNonZeroOrdering != hdFlagNonZeroOrdering {
				goto buildHooks
			}

			// Sort the hooks by order.
			slices.SortFunc(hd.hooks, func(i, j *_Hook) int {
				// Sort by order, the higher the order the later it is called
				if i.Order < j.Order {
					return -1
				} else if i.Order > j.Order {
					return 1
				}
				return 0
			})

		buildHooks:
			// Cast the hooks back to function types
			typeOfT := reflect.TypeFor[T]()
			for _, hook := range hd.hooks {
				if !hook.TFunc.ConvertibleTo(typeOfT) {
					panic(fmt.Sprintf(
						"hook %p is not of type %T but %s, cannot convert.",
						hook, hook.Func, typeOfT,
					))
				}

				if !yield(hook.VFunc.Convert(typeOfT).Interface().(T)) {
					return
				}
			}
		}
	}
}

// Unregister a hook
func (h HookRegistry) Unregister(identifier string) {
	delete(h, identifier)
}

// Register a new hook
func Register(identifier string, order int, hooks ...interface{}) {
	DefaultRegistry.Register(identifier, order, hooks...)
}

// Unregister a hook
func Unregister(identifier string) {
	DefaultRegistry.Unregister(identifier)
}

// Get the hooks
func Get[T any](identifiers ...string) (h []T) {
	return DefaultRegistry.Get[T](identifiers...)
}

func Connect[T any](hookName string) Hook[T] {
	return DefaultRegistry.Connect[T](hookName)
}

// Get the hooks as an iterator
func GetIter[T any](identifiers ...string) iter.Seq[T] {
	return DefaultRegistry.GetIter[T](identifiers...)
}

// Get the hooks from a registry
func GetFrom[T any](registry HookRegistry, identifiers ...string) (h []T) {
	return registry.Get[T](identifiers...)
}

// Get the hooks from a registry as an iterator
func GetIterFrom[T any](registry HookRegistry, identifiers ...string) iter.Seq[T] {
	return registry.GetIter[T](identifiers...)
}
