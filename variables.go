package goldcrest

import "iter"

type Hook[T any] interface {
	Get(identifiers ...string) (h []T)
	GetIter(identifiers ...string) iter.Seq[T]
	Register(order int, fn T)
}

type hook[T any] struct {
	name     string
	registry HookRegistry
}

func (t *hook[T]) Get(identifiers ...string) (h []T) {
	return t.registry.Get[T](identifiers...)
}

func (t *hook[T]) GetIter(identifiers ...string) iter.Seq[T] {
	_, i := t.registry.GetIter[T](identifiers...)
	return i
}

func (t *hook[T]) Register(order int, fn T) {
	t.registry.Register(t.name, order, fn)
}
