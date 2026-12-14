//go:build !unix && !windows

package config

func lockFile(string) (unlock func(), err error) { return func() {}, nil }
