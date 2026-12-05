package goldcrest

import (
	"cmp"
	"fmt"
	"iter"
	"reflect"
	"slices"
)

var (
	DefaultRegistry = make(HookRegistry)

	__USE_CACHING bool = true // used for tests
)

type hookDataFlag uint8

const (
	hdFlagInvalid         hookDataFlag = iota
	hdFlagNonZeroOrdering hookDataFlag = 1 << iota
	hdFlagCached
)

type hookData struct {
	flag   hookDataFlag
	chooks any // cached
	Hooks  []*_Hook
}

type _Hook struct {
	VFunc reflect.Value
	TFunc reflect.Type
	Order int
	Func  interface{}
	fun   interface{} // cached type- cast function
}

func (h *_Hook) FuncFor[T any](typeOfT reflect.Type) T {
	if __USE_CACHING {
		if fn, ok := h.fun.(T); ok {
			return fn
		}
	}

	switch {
	case h.TFunc == typeOfT:
		h.fun = h.VFunc.Interface().(T)

	case h.TFunc.ConvertibleTo(typeOfT):
		h.fun = h.VFunc.Convert(typeOfT).Interface().(T)

	case h.TFunc.AssignableTo(typeOfT):
		h.fun = h.VFunc.Interface().(T)

	default:
		panic(fmt.Sprintf(
			"hook %p is not of type %T but %s, cannot convert.",
			h, h.Func, typeOfT,
		))
	}

	return h.fun.(T)
}

// Create a new hook
func newHook(order int, f interface{}) *_Hook {
	if h, ok := f.(*_Hook); ok {
		return h
	}

	var (
		vFunc = reflect.ValueOf(f)
		tFunc = vFunc.Type()
	)

	if tFunc.Kind() != reflect.Func {
		panic(fmt.Sprintf("expected function, got %T", f))
	}

	return &_Hook{
		VFunc: vFunc,
		TFunc: tFunc,
		Order: order,
		Func:  f,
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
		d.Hooks = make([]*_Hook, 0)
	}

	if __USE_CACHING && len(hooks) > 0 {
		d.flag = d.flag &^ hdFlagCached
	}

	for _, hook := range hooks {
		hookVal := newHook(order, hook)

		if hookVal.Order != 0 {
			d.flag = d.flag | hdFlagNonZeroOrdering
		}

		d.Hooks = append(d.Hooks, hookVal)
	}

	h[identifier] = d
}

// Get the hooks, casting the interfaces back to functions
func (r HookRegistry) Get[T any](identifiers ...string) (h []T) {
	if len(identifiers) == 0 {
		panic("no identifiers provided")
	}

	if len(r) == 0 {
		return h
	}

	var totalLen int
	var presentIdentifierHooks int
	for _, identifier := range identifiers {
		cur := len(r[identifier].Hooks)
		totalLen += cur
		if cur > 0 {
			presentIdentifierHooks++
		}
	}

	if presentIdentifierHooks > 1 {
		h = make([]T, 0, totalLen)
	}

	for _, identifier := range identifiers {
		var hd, ok = r[identifier]
		if !ok || len(hd.Hooks) == 0 {
			continue
		}

		if __USE_CACHING && hd.flag&hdFlagCached == hdFlagCached {
			v, ok := hd.chooks.([]T)
			if ok {
				if presentIdentifierHooks == 1 {
					h = v
				} else {
					h = append(h, v...)
				}
				continue
			}
		}

		if hd.flag&hdFlagNonZeroOrdering != hdFlagNonZeroOrdering {
			goto buildHooks
		}

		// Sort the hooks by order.
		slices.SortFunc(hd.Hooks, func(i, j *_Hook) int {
			// Sort by order, the higher the order the later it is called
			return cmp.Compare(i.Order, j.Order)
		})

	buildHooks:
		// Cast the hooks back to function types
		startIdx := len(h)
		endIdx := startIdx + len(hd.Hooks)
		typeOfT := reflect.TypeFor[T]()

		if presentIdentifierHooks == 1 {
			h = make([]T, 0, len(hd.Hooks))
		}

		for _, hook := range hd.Hooks {
			h = append(h, hook.FuncFor[T](typeOfT))
		}

		if !__USE_CACHING {
			continue
		}

		hd.chooks = h[startIdx:endIdx]
		hd.flag = hd.flag | hdFlagCached
		r[identifier] = hd
	}

	return h
}

// Get the hooks, casting the interfaces back to functions
func (r HookRegistry) GetIter[T any](identifiers ...string) (int, iter.Seq[T]) {
	if len(identifiers) == 0 {
		panic("no identifiers provided")
	}

	var totalLen int
	for _, identifier := range identifiers {
		totalLen += len(r[identifier].Hooks)
	}

	return totalLen, func(yield func(T) bool) {
		for _, identifier := range identifiers {
			var hd, ok = r[identifier]
			if !ok || len(hd.Hooks) == 0 {
				continue
			}

			if __USE_CACHING && hd.flag&hdFlagCached == hdFlagCached {
				itr, ok := hd.chooks.([]T)
				if ok {
					for _, v := range itr {
						if !yield(v) {
							return
						}
					}

					continue
				}
			}

			if hd.flag&hdFlagNonZeroOrdering != hdFlagNonZeroOrdering {
				goto buildHooks
			}

			// Sort the hooks by order.
			slices.SortFunc(hd.Hooks, func(i, j *_Hook) int {
				// Sort by order, the higher the order the later it is called
				return cmp.Compare(i.Order, j.Order)
			})

		buildHooks:
			// Cast the hooks back to function types
			var cachedHooks []T
			if __USE_CACHING {
				cachedHooks = make([]T, len(hd.Hooks))
			}

			typeOfT := reflect.TypeFor[T]()
			for i, hook := range hd.Hooks {
				hookFn := hook.FuncFor[T](typeOfT)
				if __USE_CACHING {
					cachedHooks[i] = hookFn
				}
				if !yield(hookFn) {
					return
				}
			}

			if !__USE_CACHING {
				continue
			}

			hd.chooks = cachedHooks
			hd.flag = hd.flag | hdFlagCached
			r[identifier] = hd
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
func GetIter[T any](identifiers ...string) (int, iter.Seq[T]) {
	return DefaultRegistry.GetIter[T](identifiers...)
}

// Get the hooks from a registry
func GetFrom[T any](registry HookRegistry, identifiers ...string) (h []T) {
	return registry.Get[T](identifiers...)
}

// Get the hooks from a registry as an iterator
func GetIterFrom[T any](registry HookRegistry, identifiers ...string) (int, iter.Seq[T]) {
	return registry.GetIter[T](identifiers...)
}
