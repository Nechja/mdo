//go:build !linux

package osfs

func copyXattrs(string, string) {}
