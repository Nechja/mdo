//go:build !linux

package git

func runningGitIn(dirs []string) bool { return true }
