// Package defaults holds the resources published by the unified bootstrap.
package defaults

import "sync/atomic"

type Resources map[string]any

var current atomic.Pointer[Resources]

func Get[T any](key string) (T, bool) {
	if resources := current.Load(); resources != nil {
		value, ok := (*resources)[key].(T)
		return value, ok
	}
	var zero T
	return zero, false
}

func Publish(resources *Resources) {
	current.Store(resources)
}
