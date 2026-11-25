//go:build !windows

package subprocess

import "os/exec"

func HideConsole(*exec.Cmd) {}

func SetCommandPromptLine(*exec.Cmd, string) {}

func CancelCommandTree(*exec.Cmd) {}
