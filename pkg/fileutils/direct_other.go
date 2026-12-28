//go:build !linux
// +build !linux

// Both constraint lines are needed: Yaegi v1 reads only the older second form.

package fileutils

// openDirect is 0 where the open flag does not exist: every copy is buffered.
const openDirect = 0
