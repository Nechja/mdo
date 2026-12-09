//go:build !unix

package config

func lockFile(string) (unlock func()) { return func() {} }
