package dbwrappers

import (
	"fmt"
	"strings"
)

// CopyMode is when a BIN is copied to the process temp directory, and so which file lookups read.
// Empty is CopyDeferred for a dated catalog file, and no copy for an operator path.
type CopyMode string

const (
	// CopyNone opens the file where it is and never copies it.
	CopyNone CopyMode = "none"
	// CopyFirst copies the file before it is opened, so construction waits for the copy.
	CopyFirst CopyMode = "copy"
	// CopyDeferred opens the file where it is and changes to a copy once that is written.
	CopyDeferred CopyMode = "deferred"
)

// ParseCopyMode is value as a CopyMode, trimmed and lowercased. Empty stays empty.
func ParseCopyMode(value string) (CopyMode, error) {
	mode := CopyMode(strings.ToLower(strings.TrimSpace(value)))
	switch mode {
	case "", CopyNone, CopyFirst, CopyDeferred:
		return mode, nil
	default:
		return "", fmt.Errorf("unknown copy %q (%s, %s, %s)", value, CopyNone, CopyFirst, CopyDeferred)
	}
}
