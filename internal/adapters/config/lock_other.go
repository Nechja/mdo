//go:build !unix

package config

func lockFile(string) (unlock func(), err error) { return func() {}, nil }
