package subprocess

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

// SetCommandPromptLine keeps cmd.exe's shell syntax intact. The argument
// escaping used for Windows executables would otherwise escape its quotes.
func SetCommandPromptLine(cmd *exec.Cmd, command string) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = `"` + cmd.Path + `" /d /s /c "` + command + `"`
}

// CancelCommandTree stops the shell and the build/test processes it started.
func CancelCommandTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		taskkill := filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
		stop := exec.CommandContext(ctx, taskkill, "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
		HideConsole(stop)
		if stop.Run() == nil {
			return nil
		}
		return cmd.Process.Kill()
	}
}

// HideConsole prevents a console subprocess from opening a new console window.
func HideConsole(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}

// CommandText accepts native UTF-8 output and falls back to the Windows shell
// code page for redirected console diagnostics such as cmd.exe error messages.
func CommandText(data []byte) string {
	if utf8.Valid(data) || len(data) > math.MaxInt32 {
		return string(data)
	}
	cp, err := windows.GetConsoleOutputCP()
	if err != nil || cp == 0 {
		cp = 1
	} // CP_OEMCP for a windowless process
	return decodeCommandText(data, cp)
}
func decodeCommandText(data []byte, cp uint32) string {
	buf := make([]uint16, len(data))
	n, err := windows.MultiByteToWideChar(cp, 0, &data[0], int32(len(data)), &buf[0], int32(len(buf)))
	if err != nil {
		return string(data)
	}
	return string(utf16.Decode(buf[:n]))
}
