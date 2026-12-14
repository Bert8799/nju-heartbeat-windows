package main

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	started      = time.Now()
	history      []entry
	details      bool
	follow       = true
	moveMemory   = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")
	sendMsg      = user32.NewProc("SendMessageW")
	createWindow = user32.NewProc("CreateWindowExW")
	view         struct {
		atom, window, header, edit, auto, debug, check, copy, clear uintptr
		visible, compact                                            bool
		caption                                                     string
	}
)

// Win32 CHARFORMATW
type charFormat struct {
	Size, Mask, Effects uint32
	Height, Offset      int32
	Color               uint32
	Charset, Pitch      byte
	Face                [32]uint16
}

var logColors = map[string]uint32{ // COLORREF (BGR)
	"DEBUG": 0x75695f, "INFO": 0x493728, "WARN": 0x0060a6, "ERROR": 0x2626bc, "OK": 0x497b08,
}

// Resource 101 is the same icon group Explorer uses for the executable.
const appIconID = 101

func openLogs() error {
	if view.atom == 0 {
		if err := windows.NewLazySystemDLL("msftedit.dll").Load(); err != nil {
			return err
		}
		cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
		icon, _, _ := user32.NewProc("LoadIconW").Call(instance, appIconID)
		wc := windowClass{Proc: windows.NewCallback(logProc), Instance: instance, Icon: icon, Cursor: cursor, Background: 16, Name: wide("NJUHeartbeatLog")}
		atom, _, err := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			return err
		}
		view.atom = atom
	}
	if view.window == 0 {
		w, _, err := createWindow.Call(0, view.atom, uintptr(unsafe.Pointer(wide("NJU Heartbeat · 运行日志"))), 0x00cf0000, 0x80000000, 0, 820, 520, 0, 0, instance, 0)
		if w == 0 {
			return err
		}
		view.window = w
		// Load each size directly from the ICO group for the lifetime of the log window.
		for kind, metric := range []uintptr{49, 11} { // SM_CXSMICON, SM_CXICON
			size, _, _ := user32.NewProc("GetSystemMetrics").Call(metric)
			icon, _, _ := user32.NewProc("LoadImageW").Call(instance, appIconID, 1, size, size, 0)
			if icon != 0 {
				sendMsg.Call(w, 0x80, uintptr(kind), icon) // WM_SETICON, ICON_SMALL / ICON_BIG
			}
		}
		font, _, _ := windows.NewLazySystemDLL("gdi32.dll").NewProc("GetStockObject").Call(17)
		child := func(class, text string, style, id uintptr) uintptr {
			h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(text))), 0x50000000|style, 0, 0, 0, 0, w, id, instance, 0)
			sendMsg.Call(h, 0x30, font, 1)
			return h
		}
		view.header = child("STATIC", "", 0, 0)
		// Read-only multiline RichEdit with both scrollbars.
		view.edit = child("RICHEDIT50W", "", 0x003008c4, 0)
		view.auto = child("BUTTON", "自动滚动", 3, 1)
		view.debug = child("BUTTON", "详细日志", 3, 2)
		view.check = child("BUTTON", "立即检测", 0, 3)
		view.copy = child("BUTTON", "复制", 0, 4)
		view.clear = child("BUTTON", "清空", 0, 5)
		for _, h := range []uintptr{view.header, view.edit, view.auto, view.debug, view.check, view.copy, view.clear} {
			if h == 0 {
				user32.NewProc("DestroyWindow").Call(w)
				view.window = 0
				return windows.ERROR_INVALID_WINDOW_HANDLE
			}
		}
		var rect [4]int32
		user32.NewProc("GetClientRect").Call(w, uintptr(unsafe.Pointer(&rect)))
		layoutLog(int(rect[2]), int(rect[3]))
		sendMsg.Call(view.auto, 0xf1, 1, 0)
		sendMsg.Call(view.edit, 0x435, 0, 1000000) // EM_EXLIMITTEXT
	}
	if !view.visible {
		view.visible = true
		redrawLog()
		refreshStats()
	}
	user32.NewProc("ShowWindow").Call(view.window, 9)
	user32.NewProc("SetForegroundWindow").Call(view.window)
	return nil
}

func refreshStats() {
	if !view.visible {
		return
	}
	caption := app.stats.caption(time.Now(), started, app.next, app.results != nil, view.compact)
	if caption != view.caption {
		user32.NewProc("SetWindowTextW").Call(view.header, uintptr(unsafe.Pointer(wide(caption))))
		view.caption = caption
	}
	enabled := uintptr(1)
	if app.paused || app.blocked || app.results != nil {
		enabled = 0
	}
	user32.NewProc("EnableWindow").Call(view.check, enabled)
}

func layoutLog(width, height int) {
	move := func(h uintptr, x, y, w, d int) {
		user32.NewProc("MoveWindow").Call(h, uintptr(x), uintptr(y), uintptr(w), uintptr(d), 1)
	}
	move(view.header, 16, 12, width-32, 22)
	if compact := width < 750; compact != view.compact {
		view.compact = compact
		refreshStats()
	}
	move(view.edit, 12, 38, width-24, height-94)
	move(view.auto, 16, height-42, 100, 28)
	move(view.debug, 120, height-42, 100, 28)
	move(view.check, width-284, height-44, 96, 30)
	move(view.copy, width-180, height-44, 80, 30)
	move(view.clear, width-92, height-44, 80, 30)
}

func logProc(w uintptr, id uint32, wp, lp uintptr) uintptr {
	switch id {
	case 5: // WM_SIZE
		if wp != 1 && view.edit != 0 {
			layoutLog(int(lp&65535), int(lp>>16&65535))
		}
		return 0
	case 0x24: // WM_GETMINMAXINFO
		// MINMAXINFO.ptMinTrackSize is the fourth POINT.
		size := point{620, 260}
		moveMemory.Call(lp+3*unsafe.Sizeof(size), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size))
		return 0
	case 0x10:
		view.visible = false
		user32.NewProc("ShowWindow").Call(w, 0)
		return 0
	case 0x111: // WM_COMMAND
		switch wp {
		case 1:
			follow = !follow
			if follow {
				scrollEnd()
			}
		case 2:
			details = !details
			redrawLog()
		case 3:
			app.start()
			refreshStats()
		case 4:
			start, end := selection()
			if start == end {
				selectText(0, -1)
			}
			sendMsg.Call(view.edit, 0x301, 0, 0) // WM_COPY
			selectText(start, end)
		case 5:
			history = nil
			redrawLog()
		}
		return 0
	}
	r, _, _ := defWindow.Call(w, uintptr(id), wp, lp)
	return r
}

func selection() (int32, int32) {
	var a, b int32
	sendMsg.Call(view.edit, 0xb0, uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)))
	return a, b
}

func selectText(a, b int32) { sendMsg.Call(view.edit, 0xb1, uintptr(a), uintptr(b)) }
func scrollEnd() {
	selectText(0x7fffffff, 0x7fffffff)
	sendMsg.Call(view.edit, 0xb7, 0, 0)
}

func redrawLog() {
	sendMsg.Call(view.edit, 0xcf, 0, 0) // EM_SETREADONLY
	defer sendMsg.Call(view.edit, 0xcf, 1, 0)
	sendMsg.Call(view.edit, 0xb, 0, 0) // WM_SETREDRAW
	user32.NewProc("SetWindowTextW").Call(view.edit, uintptr(unsafe.Pointer(wide(""))))
	for _, e := range history {
		if details || e.level != "DEBUG" {
			insertLine(e)
		}
	}
	sendMsg.Call(view.edit, 0xb, 1, 0)
	if follow {
		scrollEnd()
	}
	user32.NewProc("InvalidateRect").Call(view.edit, 0, 1)
}

func insertLine(e entry) {
	format := charFormat{Mask: 0x40000000, Color: logColors[e.level]}
	format.Size = uint32(unsafe.Sizeof(format))
	sendMsg.Call(view.edit, 0x444, 1, uintptr(unsafe.Pointer(&format))) // EM_SETCHARFORMAT
	line := fmt.Sprintf("  %s    %-5s    %s\r", e.at.Format("15:04:05"), e.level, e.text)
	sendMsg.Call(view.edit, 0xc2, 0, uintptr(unsafe.Pointer(wide(line)))) // EM_REPLACESEL
}

func displayEntry(e entry) {
	if !view.visible || (!details && e.level == "DEBUG") {
		return
	}
	start, end := selection()
	sendMsg.Call(view.edit, 0xcf, 0, 0)
	defer sendMsg.Call(view.edit, 0xcf, 1, 0)
	var pos point
	sendMsg.Call(view.edit, 0x4dd, 0, uintptr(unsafe.Pointer(&pos))) // EM_GETSCROLLPOS
	selectText(0x7fffffff, 0x7fffffff)
	insertLine(e)
	lines, _, _ := sendMsg.Call(view.edit, 0xba, 0, 0)
	if lines > 1001 {
		cut, _, _ := sendMsg.Call(view.edit, 0xbb, lines-1001, 0)
		selectText(0, int32(cut))
		sendMsg.Call(view.edit, 0xc2, 0, uintptr(unsafe.Pointer(wide(""))))
		start = max(0, start-int32(cut))
		end = max(0, end-int32(cut))
	}
	if follow && start == end {
		scrollEnd()
		return
	}
	selectText(start, end)
	sendMsg.Call(view.edit, 0x4de, 0, uintptr(unsafe.Pointer(&pos))) // EM_SETSCROLLPOS
}
