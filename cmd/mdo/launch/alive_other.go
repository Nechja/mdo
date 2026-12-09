//go:build !unix

package launch

func processAlive(pid int) bool { return pid > 0 }
