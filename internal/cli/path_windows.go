package cli

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func addToPath(dir string) (bool, error) {
	return changeUserPath(registry.CURRENT_USER, "Environment", dir, true)
}
func removeFromPath(dir string) (bool, error) {
	return changeUserPath(registry.CURRENT_USER, "Environment", dir, false)
}

// changeUserPath tells whether the PATH of this user changed. Tests pass a
// key of their own.
func changeUserPath(root registry.Key, subkey, dir string, add bool) (bool, error) {
	key, err := registry.OpenKey(root, subkey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()
	old, kind, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		old, kind, err = "", registry.EXPAND_SZ, nil
	}
	if err != nil {
		return false, err
	}
	path, err := editPath(old, dir, add)
	if err != nil || path == old {
		return false, err
	}
	switch {
	case path == "":
		err = key.DeleteValue("Path")
	case kind == registry.EXPAND_SZ:
		err = key.SetExpandStringValue("Path", path)
	case kind == registry.SZ:
		err = key.SetStringValue("Path", path)
	default:
		return false, errors.New("用户 PATH 的格式不支持自动修改")
	}
	if err != nil {
		return false, err
	}
	// Terminals opened from now on see it; those running do not.
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x001a, 0x0002
	environment, _ := windows.UTF16PtrFromString("Environment")
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	_, _, _ = send.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(environment)), smtoAbortIfHung, 500, 0)
	return true, nil
}
