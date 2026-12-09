//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package rig

import "golang.org/x/sys/unix"

const ioctlGetTermios = unix.TIOCGETA
