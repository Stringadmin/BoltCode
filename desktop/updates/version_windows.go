package updates

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func syncInstalledVersion(version string) {
	const path = `Software\Microsoft\Windows\CurrentVersion\Uninstall\BoltCode.Desktop`
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE|registry.SET_VALUE|registry.WOW64_32KEY)
	if err != nil {
		return
	}
	defer key.Close()
	installDir, _, err := key.GetStringValue("InstallLocation")
	if err != nil || installDir == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Clean(exe), filepath.Join(installDir, "BoltCode.exe")) {
		return
	}
	if installed, _, _ := key.GetStringValue("DisplayVersion"); installed != version {
		_ = key.SetStringValue("DisplayVersion", version)
	}
}
