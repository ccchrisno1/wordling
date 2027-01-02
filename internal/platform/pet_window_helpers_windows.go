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

type accentPolicy struct {
	AccentState   uint32
	AccentFlags   uint32
	GradientColor uint32
	AnimationID   uint32
}

type windowCompositionAttribData struct {
	Attrib uint32
	PvData unsafe.Pointer
	CbData uint32
}

// ClearWindowBackdrop 清除 Wails WindowIsTranslucent 在 Windows 10 上附加的亚克力模糊。
// 窗口创建时已带 WS_EX_NOREDIRECTIONBITMAP（因此仍正常参与命中测试，卡片可点击），
// 这里把 accent 置为 disabled 后，WebView2 的透明像素就会直接露出桌面而不是模糊背景。
func ClearWindowBackdrop(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	accent := accentPolicy{AccentState: accentDisabled}
	data := windowCompositionAttribData{
		Attrib: wcaAccentPolicy,
		PvData: unsafe.Pointer(&accent),
		CbData: uint32(unsafe.Sizeof(accent)),
	}
	procSetWindowCompositionAttribute.Call(hwnd, uintptr(unsafe.Pointer(&data)))
}

var (
	passThroughHwnd  uintptr
	passThroughValue bool
	passThroughValid bool
)

// SetWindowPassThrough 切换卡片窗口的鼠标穿透。
// 没有卡片时把窗口变成“分层 + 鼠标穿透”，让整扇透明窗口（含 WebView2 子窗口）都不拦住桌面点击；
// 卡片/对话显示时则去掉分层，恢复普通可交互窗口（此前实测分层窗口会让 WebView2 无法命中）。
// 状态不变时不重复调 Win32。
func SetWindowPassThrough(hwnd uintptr, passThrough bool) {
	if hwnd == 0 {
		return
	}
	hitMu.Lock()
	if passThroughValid && passThroughHwnd == hwnd && passThroughValue == passThrough {
		hitMu.Unlock()
		return
	}
	hitMu.Unlock()
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle))
	if passThrough {
		ex |= uintptr(wsExLayered | wsExTransparent)
	} else {
		ex &^= uintptr(wsExLayered | wsExTransparent)
	}
	procSetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle), ex)
	if passThrough {
		procSetLayeredWindowAttributes.Call(hwnd, 0, 255, lwaAlpha)
	}
	// 样式切换后让窗口框架重新生效，确保 WebView2 立即重绘。
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	hitMu.Lock()
	passThroughHwnd = hwnd
	passThroughValue = passThrough
	passThroughValid = true
	hitMu.Unlock()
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

// IsPetDndConcealed 返回桌宠是否因勿扰模式被完全隐藏。
func IsPetDndConcealed() bool {
	hitMu.Lock()
	defer hitMu.Unlock()
	return dndConcealed
}
