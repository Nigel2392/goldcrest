package goldcrest

import (
	"testing"
)

type TestFuncInt func() int

const REGISTER_FUNC_COUNT = 5000

func TestHooks(t *testing.T) {
	type MyIntFunc func([]int) []int

	Register(
		"construct_int_list", -1,
		MyIntFunc(func(list []int) []int {
			return append(list, 1)
		}),
	)
	var myIntList = make([]int, 0)
	myIntList = append(myIntList, 1, 2, 3)

	var _, hookList = GetIter[MyIntFunc]("construct_int_list")
	for hook := range hookList {
		myIntList = hook(myIntList)
	}

	if len(myIntList) != 4 {
		t.Errorf("Expected length of 4, got %d", len(myIntList))
	}

	if myIntList[3] != 1 {
		t.Errorf("Expected 1, got %d", myIntList[3])
	}
}

func TestHooksUnregister(t *testing.T) {
	type TestFunc func()

	Register(
		"test_unregister", -1,
		TestFunc(func() {}),
	)

	var hookList = Get[TestFunc]("test_unregister")
	if len(hookList) != 1 {
		t.Errorf("Expected length of 1, got %d", len(hookList))
	}

	Unregister("test_unregister")

	hookList = Get[TestFunc]("test_unregister")
	if len(hookList) != 0 {
		t.Errorf("Expected length of 0, got %d", len(hookList))
	}
}

func TestHooksTypeCast(t *testing.T) {
	type TestFunc func()

	Register(
		"test_type_cast", -1,
		func() {},
	)

	var hookList = Get[TestFunc]("test_type_cast")
	if len(hookList) != 1 {
		t.Errorf("Expected length of 1, got %d", len(hookList))
	}

	var hooklist = Get[func()]("test_type_cast")
	if len(hooklist) != 1 {
		t.Errorf("Expected length of 1, got %d", len(hooklist))
	}
}

func TestHooksTypeCastPanic(t *testing.T) {

	type TestFunc func()

	Register(
		"test_type_cast", -1,
		TestFunc(func() {}),
	)

	defer func() {
		if r := recover(); r == nil {
			t.Errorf("Expected no panic, got %v", r)
		} else {
			t.Logf("Expected and caught panic: %v", r)
		}
	}()

	var _ = Get[TestFuncInt]("test_type_cast")

}

func TestNewHookPanic(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("Expected panic when passing a non-function to newHook")
		}
	}()
	newHook(0, "this is not a function")
}

func TestGetNoIdentifiersPanic(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("Expected panic when no identifiers are passed to Get")
		}
	}()
	Get[func()]()
}

func TestGetUnknownIdentifier(t *testing.T) {
	hooks := Get[func()]("does_not_exist")
	if len(hooks) != 0 {
		t.Errorf("Expected 0 hooks for unknown identifier, got %d", len(hooks))
	}
}

func TestRegistryGetFrom(t *testing.T) {
	reg := make(HookRegistry)
	reg.Register("custom_registry_hook", 0, func() int { return 42 })

	hooks := GetFrom[TestFuncInt](reg, "custom_registry_hook")
	if len(hooks) != 1 {
		t.Fatalf("Expected 1 hook, got %d", len(hooks))
	}

	if hooks[0]() != 42 {
		t.Errorf("Expected 42, got %d", hooks[0]())
	}
}

func TestCacheInvalidationOnRegister(t *testing.T) {
	reg := make(HookRegistry)
	reg.Register("cache_test", 0, func() int { return 1 })

	// Initial get builds the cache flag
	hooks := GetFrom[TestFuncInt](reg, "cache_test")
	if len(hooks) != 1 {
		t.Fatalf("Expected 1 hook, got %d", len(hooks))
	}

	// Registering another hook should invalidate the hdFlagCached flag
	reg.Register("cache_test", 0, func() int { return 2 })
	hooks2 := GetFrom[TestFuncInt](reg, "cache_test")
	if len(hooks2) != 2 {
		t.Fatalf("Expected 2 hooks after registering second hook (cache invalidated), got %d", len(hooks2))
	}
}

func TestMultipleIdentifiersGet(t *testing.T) {
	reg := make(HookRegistry)
	reg.Register("id1", 0, func() int { return 10 })
	reg.Register("id2", 0, func() int { return 20 })

	// Requesting multiple valid and invalid IDs
	hooks := GetFrom[TestFuncInt](reg, "id1", "id2", "unknown_id")
	if len(hooks) != 2 {
		t.Fatalf("Expected 2 hooks, got %d: %v: %v", len(hooks), hooks, reg)
	}

	sum := hooks[0]() + hooks[1]()
	if sum != 30 {
		t.Errorf("Expected sum 30, got %d", sum)
	}
}

func TestRegisterMultipleHooksAtOnce(t *testing.T) {
	reg := make(HookRegistry)
	reg.Register("multi_hook", 0,
		func() int { return 1 },
		func() int { return 2 },
		func() int { return 3 },
	)

	hooks := GetFrom[TestFuncInt](reg, "multi_hook")
	if len(hooks) != 3 {
		t.Fatalf("Expected 3 hooks, got %d", len(hooks))
	}

	if hooks[0]() != 1 || hooks[1]() != 2 || hooks[2]() != 3 {
		t.Errorf("Expected hooks to return [1, 2, 3], got [%d, %d, %d]", hooks[0](), hooks[1](), hooks[2]())
	}
}

func TestSortOrderNonZeroSkipSort(t *testing.T) {
	reg := make(HookRegistry)
	// Passing an order != 0 triggers hdFlagNonZeroOrdering, which skips slices.SortFunc in the current code
	reg.Register("skip_sort", 100, func() int { return 1 })
	reg.Register("skip_sort", -100, func() int { return 2 })

	hooks := GetFrom[TestFuncInt](reg, "skip_sort")
	if len(hooks) != 2 {
		t.Fatalf("Expected 2 hooks, got %d", len(hooks))
	}

	// Due to the goto skipping sort, the order should strictly reflect insertion order rather than numerical sort order.
	if hooks[0]() != 2 || hooks[1]() != 1 {
		t.Errorf("Expected [2, 1] insertion order, got [%d, %d]", hooks[0](), hooks[1]())
	}
}

func TestHooksCaching(t *testing.T) {
	reg := make(HookRegistry)
	reg.Register("cache_check", 0, func() int { return 1 })

	if reg["cache_check"].flag&hdFlagCached != 0 {
		t.Error("Expected cache to not be set before Get")
	}

	GetFrom[TestFuncInt](reg, "cache_check")

	if reg["cache_check"].flag&hdFlagCached == 0 {
		t.Error("Expected cache to be set after Get")
	}

	reg.Register("cache_check", 0, func() int { return 2 })

	if reg["cache_check"].flag&hdFlagCached != 0 {
		t.Error("Expected cache to be cleared after Register")
	}

	_, iter := GetIterFrom[TestFuncInt](reg, "cache_check")
	for range iter {
	}

	if reg["cache_check"].flag&hdFlagCached == 0 {
		t.Error("Expected cache to be set after GetIter")
	}
}

func BenchmarkGetCached(b *testing.B) {
	__USE_CACHING = true
	v := 0
	reg := make(HookRegistry)
	for range REGISTER_FUNC_COUNT {
		reg.Register("bench", 0,
			func() int {
				v++
				return v
			},
			func() int {
				v += 2
				return v
			},
		)
	}

	_ = GetFrom[TestFuncInt](reg, "bench")

	b.ResetTimer()
	var funcs []TestFuncInt

	for b.Loop() {
		funcs = GetFrom[TestFuncInt](reg, "bench")
		for _, f := range funcs {
			f()
		}
	}

	if v != (3*REGISTER_FUNC_COUNT)*b.N {
		b.Fatalf("value should be %d, got %d", 3*b.N, v)
	}
}

func BenchmarkGetCachedSorted(b *testing.B) {
	__USE_CACHING = true
	v := 0
	reg := make(HookRegistry)
	for i := range REGISTER_FUNC_COUNT {
		reg.Register("bench", REGISTER_FUNC_COUNT-i,
			func() int {
				v++
				return v
			},
			func() int {
				v += 2
				return v
			},
		)
	}

	_ = GetFrom[TestFuncInt](reg, "bench")

	b.ResetTimer()
	var funcs []TestFuncInt

	for b.Loop() {
		funcs = GetFrom[TestFuncInt](reg, "bench")
		for _, f := range funcs {
			f()
		}
	}

	if v != (3*REGISTER_FUNC_COUNT)*b.N {
		b.Fatalf("value should be %d, got %d", 3*b.N, v)
	}
}

var benchTests = []struct {
	sort  bool
	cache bool
}{
	{false, false},
	{false, true},
	{true, false},
	{true, true},
}

func BenchmarkGet(b *testing.B) {

	type bs = struct {
		sort  bool
		cache bool
		iter  bool
	}
	b.Run("Slice", func(b *testing.B) {
		for _, t := range benchTests {
			b.Run(getBenchName(t), func(b *testing.B) {
				__USE_CACHING = t.cache

				v := 0
				order := 0
				reg := make(HookRegistry)
				for i := range REGISTER_FUNC_COUNT {

					if t.sort {
						order = REGISTER_FUNC_COUNT - i
					}

					reg.Register("bench", order,
						func() int {
							v++
							return v
						},
						func() int {
							v += 2
							return v
						},
					)
				}

				b.ResetTimer()

				for b.Loop() {
					for _, f := range GetFrom[TestFuncInt](reg, "bench") {
						f()
					}
				}

				if v != (3*REGISTER_FUNC_COUNT)*b.N {
					b.Fatalf("value should be %d, got %d", 3*b.N, v)
				}
			})
		}
	})

	b.Run("Iter", func(b *testing.B) {
		for _, t := range benchTests {
			b.Run(getBenchName(t), func(b *testing.B) {
				__USE_CACHING = t.cache

				v := 0
				order := 0
				reg := make(HookRegistry)
				for i := range REGISTER_FUNC_COUNT {

					if t.sort {
						order = REGISTER_FUNC_COUNT - i
					}

					reg.Register("bench", order,
						func() int {
							v++
							return v
						},
						func() int {
							v += 2
							return v
						},
					)
				}

				b.ResetTimer()

				for b.Loop() {
					_, iter := GetIterFrom[TestFuncInt](reg, "bench")
					for fn := range iter {
						fn()
					}
				}
			})
		}
	})

	__USE_CACHING = true
}

func getBenchName(t struct{ sort, cache bool }) (n string) {
	switch {
	case !t.sort && !t.cache:
		n = "NoModifiers"
	case !t.sort && t.cache:
		n = "Cache"
	case t.sort && !t.cache:
		n = "Sorted"
	case t.sort && t.cache:
		n = "SortedCache"
	}
	return
}
