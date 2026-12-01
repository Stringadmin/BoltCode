//go:build windows

package workbench

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Stringadmin/BoltCode/internal/subprocess"
	"golang.org/x/sys/windows"
)

const managedPreviewAvailable = true

var tcpListeners = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
var processInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

type previewProcess struct {
	mu  sync.Mutex
	job windows.Handle
	cmd *exec.Cmd
}

func launchPreview(dir, command string, env []string, out io.Writer) (*previewProcess, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	shell := filepath.Join(system, "cmd.exe")
	cmd := exec.Command(shell, "/d", "/q", "/v:off")
	subprocess.HideConsole(cmd)
	cmd.Dir = dir
	cmd.Env = append(append([]string{}, env...), "BOLTCODE_PREVIEW_COMMAND="+command, "BOLTCODE_PREVIEW_SHELL="+shell)
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = out, out, time.Second
	proc := &previewProcess{job: job, cmd: cmd}
	input, err := cmd.StdinPipe()
	if err != nil {
		proc.stop()
		return nil, err
	}
	defer input.Close()
	if err = cmd.Start(); err != nil {
		proc.stop()
		return nil, err
	}
	// This shell has autorun disabled and no command to execute until it is
	// contained. Closing the writer before assignment also makes it exit on EOF.
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	if err == nil {
		// Only ASCII crosses the console pipe. The nested shell receives the
		// original Unicode command line, including its normal cmd.exe quoting.
		_, err = io.WriteString(input, "@\"%BOLTCODE_PREVIEW_SHELL%\" /d /v:off /s /c \"%BOLTCODE_PREVIEW_COMMAND%\"\r\n@exit /b %errorlevel%\r\n")
	}
	if err != nil {
		proc.stop()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	return proc, nil
}

func (p *previewProcess) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job != 0 {
		windows.CloseHandle(p.job)
		p.job = 0
	}
}

func (p *previewProcess) wait() error { return p.cmd.Wait() }

// Look up the IPv4 listener on the exact address used by the HTTP probe.
// The port field uses network byte order inside a DWORD.
func (p *previewProcess) ownsListener(port int) (bool, error) {
	var size uint32
	const ownerPIDListeners = 3
	for attempt := 0; attempt < 4; attempt++ {
		buf := make([]byte, max(4, size))
		ret, _, _ := tcpListeners.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, ownerPIDListeners, 0)
		if ret == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			continue
		}
		if ret != 0 {
			return false, syscall.Errno(ret)
		}
		count := int(binary.LittleEndian.Uint32(buf))
		if count > (len(buf)-4)/24 {
			return false, errors.New("无法读取本地监听端口")
		}
		for i := 0; i < count; i++ {
			row := buf[4+i*24:]
			if int(binary.BigEndian.Uint16(row[8:10])) != port {
				continue
			}
			addr := binary.LittleEndian.Uint32(row[4:8])
			if addr == 0 {
				return false, errors.New("预览需要绑定到 127.0.0.1，请检查服务的 host 参数")
			}
			if addr != 0x0100007f {
				continue
			}
			handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, binary.LittleEndian.Uint32(row[20:24]))
			if err != nil {
				return false, err
			}
			defer windows.CloseHandle(handle)
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.job == 0 {
				return false, errors.New("预览已停止")
			}
			var member int32
			ok, _, e := processInJob.Call(uintptr(handle), uintptr(p.job), uintptr(unsafe.Pointer(&member)))
			if ok == 0 {
				return false, e
			}
			if member == 0 {
				return false, fmt.Errorf("端口 %d 属于其他进程", port)
			}
			return true, nil
		}
		return false, nil
	}
	return false, errors.New("本机端口列表正在变化，请重试")
}
