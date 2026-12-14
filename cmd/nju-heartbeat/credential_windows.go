package main

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const appName = "NJU-Heartbeat"

var (
	advapi     = windows.NewLazySystemDLL("advapi32.dll")
	readCred   = advapi.NewProc("CredReadW")
	writeCred  = advapi.NewProc("CredWriteW")
	freeCred   = advapi.NewProc("CredFree")
	deleteCred = advapi.NewProc("CredDeleteW")
	prompt     = windows.NewLazySystemDLL("credui.dll").NewProc("CredUIPromptForCredentialsW")
)

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

// Win32 CREDENTIALW. Generic credentials use an application-defined blob.
type credential struct {
	Flags, Kind     uint32
	Target, Comment *uint16
	Modified        windows.Filetime
	Size            uint32
	Blob            *uint16
	Persist, Count  uint32
	Attributes      uintptr
	Alias, Username *uint16
}

func loadAccount() (account, error) {
	var c *credential
	ok, _, err := readCred.Call(uintptr(unsafe.Pointer(wide(appName))), 1, 0, uintptr(unsafe.Pointer(&c)))
	if ok == 0 {
		return account{}, err
	}
	defer freeCred.Call(uintptr(unsafe.Pointer(c)))
	if c.Size == 0 || c.Size%2 != 0 || c.Blob == nil || c.Username == nil {
		return account{}, windows.ERROR_INVALID_DATA
	}
	return account{windows.UTF16PtrToString(c.Username), windows.UTF16ToString(unsafe.Slice(c.Blob, c.Size/2))}, nil
}

func removeAccount() error {
	ok, _, err := deleteCred.Call(uintptr(unsafe.Pointer(wide(appName))), 1, 0)
	if ok == 0 {
		return err
	}
	return nil
}

type promptInfo struct {
	Size             uint32
	Parent           uintptr
	Message, Caption *uint16
	Banner           uintptr
}

func editAccount(hwnd uintptr, name string) (bool, error) {
	var user [514]uint16
	var password [257]uint16
	defer clear(password[:])
	initial, _ := windows.UTF16FromString(name)
	copy(user[:], initial)
	info := promptInfo{Parent: hwnd, Message: wide("请输入学号和统一认证密码，将保存到此 Windows 用户的凭据管理器。"), Caption: wide("南大校园网 · 账号设置")}
	info.Size = uint32(unsafe.Sizeof(info))
	var save int32
	// GENERIC_CREDENTIALS | ALWAYS_SHOW_UI | DO_NOT_PERSIST
	rc, _, _ := prompt.Call(uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(wide(appName))), 0, 0, uintptr(unsafe.Pointer(&user[0])), uintptr(len(user)), uintptr(unsafe.Pointer(&password[0])), uintptr(len(password)), uintptr(unsafe.Pointer(&save)), 0x40082)
	if rc == 1223 {
		return false, nil
	}
	if rc != 0 {
		return false, windows.Errno(rc)
	}
	name = strings.TrimSpace(windows.UTF16ToString(user[:]))
	n := 0
	for n < len(password) && password[n] != 0 {
		n++
	}
	if name == "" || n == 0 {
		return false, windows.ERROR_INVALID_PARAMETER
	}
	c := credential{Kind: 1, Target: wide(appName), Username: wide(name), Blob: &password[0], Size: uint32(n * 2), Persist: 2}
	ok, _, err := writeCred.Call(uintptr(unsafe.Pointer(&c)), 0)
	if ok == 0 {
		return false, err
	}
	return true, nil
}
