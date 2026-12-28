//go:build linux

package fileutils

import "syscall"

// openDirect is the open flag that makes reads and writes skip the page cache.
const openDirect = syscall.O_DIRECT
