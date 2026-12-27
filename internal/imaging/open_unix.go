//go:build unix

package imaging

import "syscall"

const nonblockingOpen = syscall.O_NONBLOCK
