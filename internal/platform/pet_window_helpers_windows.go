//go:build windows

package platform

import (
	"sync"
	"syscall"
	"unsafe"
)

// 这一组导出给 Go 主程序（pet 管理器）使用：操作独立桌宠窗口（Godot 子进程）的样式与几何。

var (
	procEnumWindows          = user32.NewProc("EnumWindows")
	procGetClientRect        = user32.NewProc("GetClientRect")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
)

// FindWindowByPID 返回属于 pid 的第一个顶层窗口句柄；优先选择可见、有标题且面积较大的窗口。
var (
	findWindowMu     sync.Mutex
	findWindowPID    uint32
	findWindowBest   uintptr
	findWindowAny    uintptr
	findWindowBestSz int32

	findWindowCallback = syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		var pid uint32
		procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != findWindowPID {
			return 1
		}
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		titleLen, _, _ := procGetWindowTextLengthW.Call(hwnd)
		var cr Rect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
		area := (cr.Right - cr.Left) * (cr.Bottom - cr.Top)
		if findWindowAny == 0 {
			findWindowAny = hwnd
		}
		if visible != 0 && titleLen > 0 && area > findWindowBestSz {
			findWindowBest = hwnd
			findWindowBestSz = area
		}
		return 1
	})
)

// FindWindowByPID 按进程 PID 查找主窗口；找不到返回 0。
func FindWindowByPID(pid uint32) uintptr {
	if pid == 0 {
		return 0
	}
	findWindowMu.Lock()
	defer findWindowMu.Unlock()
	findWindowPID = pid
	findWindowBest = 0
	findWindowAny = 0
	findWindowBestSz = 0
	procEnumWindows.Call(findWindowCallback, 0)
	if findWindowBest != 0 {
		return findWindowBest
	}
	return findWindowAny
}

// GetClientMetrics 返回窗口客户区尺寸与客户区原点在屏幕上的物理像素坐标。
func GetClientMetrics(hwnd uintptr) (w, h int32, originX, originY int32, ok bool) {
	if hwnd == 0 {
		return 0, 0, 0, 0, false
	}
	var cr Rect
	res, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	if res == 0 {
		return 0, 0, 0, 0, false
	}
	w = cr.Right - cr.Left
	h = cr.Bottom - cr.Top
	if w <= 0 || h <= 0 {
		return 0, 0, 0, 0, false
	}
	var origin point
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin)))
	return w, h, origin.X, origin.Y, true
}

// MakeWindowColorKeyTransparent 把卡片窗口变成按颜色键透明的分层窗口：
// WebView2 的透明像素会露出 Wails 窗口的黑色背景画刷，这里把纯黑设为透明色，
// 于是卡片/气泡之外的区域真正透明并且鼠标自动穿透。窗口内容不要使用纯黑 (#000000)。
func MakeWindowColorKeyTransparent(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle))
	ex |= uintptr(wsExLayered)
	procSetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle), ex)
	procSetLayeredWindowAttributes.Call(hwnd, 0, 255, uintptr(lwaColorKey|lwaAlpha))
}

// SetWindowTopmostAt 把窗口移动到指定屏幕坐标并保持置顶，不抢焦点、不改尺寸。
func SetWindowTopmostAt(hwnd uintptr, x, y int32) {
	if hwnd == 0 {
		return
	}
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoActivate)
}

// WorkAreaForWindow 返回窗口所在显示器的工作区（物理像素）。
func WorkAreaForWindow(hwnd uintptr) (Rect, bool) {
	return monitorWorkArea(hwnd)
}

// PetBodyRectScreen 返回最近一次上报的宠物身体矩形（屏幕物理像素）。
func PetBodyRectScreen(hwnd uintptr) (Rect, bool) {
	return petRectScreen(hwnd)
}

// IsPetSnapHidden 返回桌宠是否正处于“缩在屏幕边缘只露出一条”的状态。
func IsPetSnapHidden() bool {
	hitMu.Lock()
	defer hitMu.Unlock()
	return snapHidden
}
