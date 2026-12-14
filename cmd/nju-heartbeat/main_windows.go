package main

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	defWindow      = user32.NewProc("DefWindowProcW")
	taskbarCreated uintptr
	hwnd, instance uintptr
	app            monitor
)

type windowClass struct {
	Style                              uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
}
type point struct{ X, Y int32 }
type message struct {
	Window         uintptr
	ID             uint32
	WParam, LParam uintptr
	Time           uint32
	Point          point
	Private        uint32
}

func main() {
	runtime.LockOSThread()
	mutex, err := windows.CreateMutex(nil, false, wide(`Local\NJU-Heartbeat`))
	if err != nil {
		return
	}
	defer windows.CloseHandle(mutex)
	app.interval = initFiles()
	record("程序启动")
	if !runWindow() {
		record("初始化托盘或消息循环失败")
	}
}

func runWindow() bool {
	instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	taskbarCreated, _, _ = user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	wc := windowClass{Proc: windows.NewCallback(windowProc), Instance: instance, Name: wide(appName)}
	atom, _, _ := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return false
	}
	// An invisible top-level window receives Explorer and power broadcasts.
	hwnd, _, _ = user32.NewProc("CreateWindowExW").Call(0, atom, 0, 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		return false
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	if !createIcons() {
		return false
	}
	defer func() {
		app.stop()
		notify.Call(2, uintptr(unsafe.Pointer(&iconData)))
		for _, icon := range icons {
			user32.NewProc("DestroyIcon").Call(icon)
		}
		record("程序退出")
	}()
	timer, _, _ := user32.NewProc("SetTimer").Call(hwnd, 1, 500, 0)
	if timer == 0 {
		return false
	}
	app.start()
	var msg message
	get := user32.NewProc("GetMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	for {
		rc, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(rc) <= 0 {
			return rc == 0
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

const trayEvent = 0x8001

const showTrayMenu = trayEvent + 1

var menuActive, trackingMenu bool

func windowProc(w uintptr, id uint32, wp, lp uintptr) uintptr {
	switch id {
	case trayEvent:
		if !menuActive && (lp == 0x205 || lp == 0x202) {
			// Return to Explorer before starting a modal menu loop.
			posted, _, _ := user32.NewProc("PostMessageW").Call(w, showTrayMenu, 0, 0)
			menuActive = posted != 0
		}
		return 0
	case showTrayMenu:
		if menuActive && !trackingMenu {
			showMenu()
			menuActive = false
		}
		return 0
	case 0x113: // WM_TIMER
		app.tick()
		refreshStats()
		if !iconPresent {
			updateIcon()
		}
		return 0
	case 0x218: // WM_POWERBROADCAST
		if wp == 18 {
			app.wake()
		} // PBT_APMRESUMEAUTOMATIC
		return 1
	case 0x10: // WM_CLOSE
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	if id != 0 && uintptr(id) == taskbarCreated && hwnd != 0 {
		iconPresent = false
		updateIcon()
		return 0
	}
	r, _, _ := defWindow.Call(w, uintptr(id), wp, lp)
	return r
}
