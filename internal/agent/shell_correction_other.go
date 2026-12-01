//go:build !windows

package agent

func correctedPowerShellCommand(dir, original string) string { return "" }
