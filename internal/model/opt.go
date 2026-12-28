package model

// Opt is a value that a run or a paragraph may set, or leave to what it
// inherits. It is comparable, so that the writers can find the formats
// that repeat with a map.
type Opt[T comparable] struct {
	Value T
	Set   bool
}

// Some returns an Opt set to v.
func Some[T comparable](v T) Opt[T] { return Opt[T]{Value: v, Set: true} }

func over[T comparable](base, top Opt[T]) Opt[T] {
	if top.Set {
		return top
	}
	return base
}

// minus returns o, not set when it is base.
func minus[T comparable](o, base Opt[T]) Opt[T] {
	if o == base {
		return Opt[T]{}
	}
	return o
}
