package plugin

type sharer interface {
	Shared(key string, create func() any) any
}

type deactivateHost interface {
	sharer
	AddDeactivateHook(h func())
}

func sharedOf[T any](h sharer, key string, init func() *T) *T {
	return h.Shared(key, func() any { return init() }).(*T)
}
