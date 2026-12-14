package main

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	notify                    = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	icons                     [len(trayResources)]uintptr
	iconPresent, iconDeferred bool
	iconData                  notifyIcon
)

type notifyIcon struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                windows.GUID
	BalloonIcon         uintptr
}

// Resource IDs in assets/heartbeat.rc. Purple uses the application's icon.
var trayResources = [...]uintptr{purple: appIconID, green: 102, yellow: 103, red: 104, grey: 105}

func createIcons() bool {
	size, _, _ := user32.NewProc("GetSystemMetrics").Call(49) // SM_CXSMICON
	load := user32.NewProc("LoadImageW")
	for i, id := range trayResources {
		icons[i], _, _ = load.Call(instance, id, 1, size, size, 0)
		if icons[i] == 0 {
			return false
		}
	}
	return true
}

func updateIcon() {
	// TrackPopupMenu runs a nested message loop that can dispatch WM_TIMER.
	if trackingMenu {
		iconDeferred = true
		return
	}
	iconDeferred = false
	iconData = notifyIcon{Window: hwnd, ID: 1, Flags: 7, Callback: trayEvent, Icon: icons[app.color]}
	iconData.Size = uint32(unsafe.Sizeof(iconData))
	text := "NJU Heartbeat · " + app.status
	if app.color == green && app.stats.latency > 0 {
		text += fmt.Sprintf(" · 延迟 %dms", max(1, app.stats.latency.Milliseconds()))
	}
	tip, _ := windows.UTF16FromString(text)
	copy(iconData.Tip[:], tip)
	op := uintptr(0) // NIM_ADD
	if iconPresent {
		op = 1
	} // NIM_MODIFY
	ok, _, _ := notify.Call(op, uintptr(unsafe.Pointer(&iconData)))
	iconPresent = ok != 0
}

func showMenu() {
	create := user32.NewProc("CreatePopupMenu")
	menu, _, _ := create.Call()
	if menu == 0 {
		return
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	add := func(parent, flags, id uintptr, text string) {
		user32.NewProc("AppendMenuW").Call(parent, flags, id, uintptr(unsafe.Pointer(wide(text))))
	}
	checked := func(ok bool) uintptr {
		if ok {
			return 8
		}
		return 0
	}
	disabled := func(ok bool) uintptr {
		if ok {
			return 1
		}
		return 0
	}
	add(menu, 1, 0, app.status)
	if app.last != "" {
		add(menu, 1, 0, "上次检测  "+app.last)
	}
	add(menu, 0x800, 0, "")
	add(menu, disabled(app.paused || app.blocked || app.results != nil), 1, "立即检测")
	pause := "暂停监控"
	if app.paused {
		pause = "恢复监控"
	}
	add(menu, disabled(app.blocked), 2, pause)
	add(menu, 0, 3, "账号设置…")
	add(menu, 0, 4, "删除账号…")
	sub, _, _ := create.Call()
	for i, n := range intervals {
		add(sub, checked(n == app.interval), uintptr(10+i), fmt.Sprintf("%d 秒", n))
	}
	add(menu, 0x10, sub, fmt.Sprintf("检测间隔（%d 秒）", app.interval))
	add(menu, 0, 5, "查看运行日志…")
	add(menu, 0, 8, "打开日志目录")
	enabled := autoStart()
	add(menu, checked(enabled), 6, "开机自启")
	add(menu, 0x800, 0, "")
	add(menu, 0, 7, "退出")
	var p point
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
	active, _, _ := user32.NewProc("SetForegroundWindow").Call(hwnd)
	if active == 0 {
		writeLog("DEBUG", "Windows 未授予托盘菜单前台焦点")
	}
	trackingMenu = true
	cmd, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(p.X), uintptr(p.Y), 0, hwnd, 0)
	trackingMenu = false
	user32.NewProc("PostMessageW").Call(hwnd, 0, 0, 0)
	if iconDeferred {
		updateIcon()
	}
	if err := command(cmd, enabled); err != nil {
		windows.MessageBox(windows.HWND(hwnd), wide("操作失败："+err.Error()), wide(appName), 0x10)
	}
}

func command(cmd uintptr, enabled bool) error {
	switch cmd {
	case 1:
		app.start()
	case 2:
		if app.blocked {
			return nil
		}
		if app.paused {
			record("恢复监控")
			app.paused = false
			app.start()
		} else {
			app.stop()
			app.paused = true
			app.show(grey, "已暂停")
		}
	case 3:
		a, _ := loadAccount()
		changed, err := editAccount(hwnd, a.Username)
		if changed {
			app.reset()
		}
		return err
	case 4:
		answer, _ := windows.MessageBox(windows.HWND(hwnd), wide("从 Windows 凭据管理器删除保存的校园网账号？"), wide(appName), 0x124)
		if answer == 6 {
			if err := removeAccount(); err != nil && err != windows.ERROR_NOT_FOUND {
				return err
			}
			app.reset()
		}
	case 5:
		return openLogs()
	case 8:
		if logPath == "" {
			return windows.ERROR_PATH_NOT_FOUND
		}
		return windows.ShellExecute(windows.Handle(hwnd), nil, wide(dir), nil, nil, 1)
	case 6:
		return setAutoStart(!enabled)
	case 7:
		user32.NewProc("PostQuitMessage").Call(0)
	default:
		if cmd >= 10 && cmd < 10+uintptr(len(intervals)) {
			n := intervals[cmd-10]
			if err := saveInterval(n); err != nil {
				return err
			}
			app.interval = n
			if !app.next.IsZero() {
				app.next = time.Now().Add(time.Duration(n) * time.Second)
			}
		}
	}
	return nil
}
