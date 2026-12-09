package plugin

type Options struct {
	get func(key string) (any, bool)
}

func NewOptions(get func(key string) (any, bool)) Options { return Options{get: get} }

func (o Options) Value(key string) (any, bool) {
	if o.get == nil {
		return nil, false
	}
	return o.get(key)
}

func (o Options) Bool(key string, def bool) bool {
	if v, ok := o.Value(key); ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func (o Options) Int(key string, def int) int {
	if v, ok := o.Value(key); ok {
		if n, ok := AsInt(v); ok {
			return n
		}
	}
	return def
}

func AsInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func (o Options) String(key, def string) string {
	if v, ok := o.Value(key); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return def
}

func (o Options) Strings(key string, def []string) []string {
	v, ok := o.Value(key)
	if !ok {
		return def
	}
	switch l := v.(type) {
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return def
}
