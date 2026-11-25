package automation

import "golang.org/x/sys/windows/registry"

func Available() bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\NET Framework Setup\NDP\v4\Full`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err != nil {
		return false
	}
	defer key.Close()
	version, _, err := key.GetIntegerValue("Release")
	return err == nil && version >= 528040
}
