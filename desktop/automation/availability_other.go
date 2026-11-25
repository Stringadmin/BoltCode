//go:build !windows

package automation

func Available() bool { return false }
