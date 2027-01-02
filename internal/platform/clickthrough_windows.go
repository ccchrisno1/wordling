//go:build windows

package platform

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	tapMoveSlop    = 4  // 按下到松开位移小于该值算点击，否则算拖动
	interactPollMs = 16 // 交互轮询间隔（毫秒）
)

var (
	hitMu         sync.Mutex
	origProc      uintptr
	subclassed    bool // 主窗口（卡片窗口）是否已安装子类化，用于接收托盘/热键/菜单消息
	petRect       Rect
	rectValid     bool
	clickCb       func()
	contextMenuCb func()
	dragStartCb   func()
	dragEndCb     func()

	lastTransparent bool // 上一次穿透状态，避免重复 SetWindowLong
	interactHwnd    uintptr
	interactStop    chan struct{}
	interactDone    chan struct{}
	interactRunning bool

	// 拖动/点击状态，只在轮询 goroutine 内读写。
	pressArmed   bool
	dragActive   bool
	rightPressed bool
	pressStart   point
	dragLastCur  point
)

// ensurePetSubclass 给主窗口（卡片窗口）安装一次子类化窗口过程。
// 托盘、右键菜单和全局快捷键都依赖它接收原生窗口消息。
func ensurePetSubclass(hwnd uintptr) {
	if hwnd == 0 {
		hwnd = MainWindowHandle()
	}
	if hwnd == 0 {
		logWarnf("安装主窗口子类化失败: 找不到窗口")
		return
	}

	hitMu.Lock()
	defer hitMu.Unlock()
	if subclassed {
		return
	}
	cb := syscall.NewCallback(petWndProc)
	r, _, _ := procSetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlWndProc), cb)
	origProc = uintptr(r)
	subclassed = true
	logInfof("已子类化主窗口过程，原 WNDPROC=0x%X", uintptr(r))
}

// InstallPetWindowHook 只安装窗口子类化。主窗口启动时提前调用，确保托盘消息和全局快捷键消息不会丢失。
func InstallPetWindowHook(hwnd uintptr) {
	ensurePetSubclass(hwnd)
}

// EnablePetWindowWatcher 为独立的桌宠窗口（Godot 子进程窗口）开启闲置态交互：
// 透明区穿透、身体区域可点/可拖、右键回调；缩在边缘时左键点击露出的身体会滑出。
// 不子类化目标窗口（跨进程无法替换窗口过程）；托盘/热键/菜单消息仍由主窗口（卡片窗口）处理。
func EnablePetWindowWatcher(hwnd uintptr, onClick, onContextMenu, onDragStart, onDragEnd func()) {
	if hwnd == 0 {
		return
	}
	hitMu.Lock()
	clickCb = onClick
	contextMenuCb = onContextMenu
	dragStartCb = onDragStart
	dragEndCb = onDragEnd
	rightPressed = false
	pressArmed = false
	dragActive = false
	hitMu.Unlock()

	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle))
	ex |= uintptr(wsExLayered | wsExTransparent)
	procSetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle), ex)
	hitMu.Lock()
	lastTransparent = true
	hitMu.Unlock()

	startInteractWatcher(hwnd)
}

// DisablePetWindowWatcher 停止桌宠窗口轮询并清理样式与回调（重启/退出时调用）。
func DisablePetWindowWatcher() {
	stopInteractWatcher()
	hitMu.Lock()
	hwnd := interactHwnd
	interactHwnd = 0
	clickCb = nil
	contextMenuCb = nil
	dragStartCb = nil
	dragEndCb = nil
	rectValid = false
	pressArmed = false
	dragActive = false
	rightPressed = false
	lastTransparent = false
	hitMu.Unlock()
	if hwnd != 0 {
		ex, _, _ := procGetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle))
		ex &^= uintptr(wsExTransparent)
		procSetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle), ex)
	}
}

// UpdatePetRect 接收桌宠窗口上报的身体矩形（相对其客户区的物理像素）。
func UpdatePetRect(r Rect) {
	hitMu.Lock()
	petRect = r
	rectValid = true
	hitMu.Unlock()
}

// petRectScreen 把宠物在客户区内的矩形换算成屏幕坐标。
func petRectScreen(hwnd uintptr) (Rect, bool) {
	hitMu.Lock()
	valid := rectValid
	pr := petRect
	hitMu.Unlock()
	if !valid {
		return Rect{}, false
	}
	var origin point
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin)))
	return Rect{
		Left:   pr.Left + origin.X,
		Top:    pr.Top + origin.Y,
		Right:  pr.Right + origin.X,
		Bottom: pr.Bottom + origin.Y,
	}, true
}

// inPetScreen 判断屏幕坐标是否落在宠物矩形内（含 6px 容差）。
func inPetScreen(sx, sy int32, pr Rect) bool {
	const pad int32 = 6
	return sx >= pr.Left-pad && sx <= pr.Right+pad && sy >= pr.Top-pad && sy <= pr.Bottom+pad
}

func setTransparent(hwnd uintptr, transparent bool) bool {
	if hwnd == 0 || transparent == lastTransparent {
		return false
	}
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle))
	if transparent {
		ex |= uintptr(wsExLayered | wsExTransparent)
	} else {
		ex &^= uintptr(wsExTransparent)
	}
	procSetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlExStyle), ex)
	lastTransparent = transparent
	return true
}

// resyncCursor 把光标重新定位到当前位置，促使系统按新的命中窗口发送光标形状。
func resyncCursor(cp point) {
	procSetCursorPos.Call(uintptr(cp.X), uintptr(cp.Y))
}

// leftButtonDown 读取左键当前是否按下。
func leftButtonDown() bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vkLButton))
	return (r & 0x8000) != 0
}

// rightButtonDown 读取右键当前是否按下。
func rightButtonDown() bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vkRButton))
	return (r & 0x8000) != 0
}

// startInteractWatcher 启动轮询：透明区切换、拖动、点击（露出的桌宠点击滑出）、右键菜单。
func startInteractWatcher(hwnd uintptr) {
	hitMu.Lock()
	if interactRunning {
		hitMu.Unlock()
		return
	}
	interactRunning = true
	interactHwnd = hwnd
	interactStop = make(chan struct{})
	stop := interactStop
	done := make(chan struct{})
	interactDone = done
	pressArmed = false
	dragActive = false
	hitMu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(interactPollMs * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				tickInteract(hwnd)
			}
		}
	}()
}

func tickInteract(hwnd uintptr) {
	var cp point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cp)))
	prs, ok := petRectScreen(hwnd)
	over := ok && inPetScreen(cp.X, cp.Y, prs)
	down := leftButtonDown()
	snappedThisTick := false

	// 右键：在身体上按下并松开后触发回调（弹原生菜单）。
	if rightButtonDown() {
		if !rightPressed && over {
			hitMu.Lock()
			rightPressed = true
			hitMu.Unlock()
		}
	} else if rightPressed {
		hitMu.Lock()
		rightPressed = false
		cb := contextMenuCb
		hitMu.Unlock()
		if over && cb != nil {
			go cb()
		}
	}

	if down {
		if !pressArmed {
			if over {
				pressArmed = true
				dragActive = false
				pressStart = cp
				dragLastCur = cp
			}
		} else {
			if !dragActive {
				dx := cp.X - pressStart.X
				dy := cp.Y - pressStart.Y
				if abs32(dx) > tapMoveSlop || abs32(dy) > tapMoveSlop {
					dragActive = true
					clearSnapForDrag()
					setTransparent(hwnd, false)
					hitMu.Lock()
					cb := dragStartCb
					hitMu.Unlock()
					if cb != nil {
						go cb()
					}
					logf("拖动开始: 位移超阈值 %d,%d", dx, dy)
				}
			}
			if dragActive {
				wr := GetWindowBounds(hwnd)
				moveWindowTo(hwnd, wr.Left+cp.X-dragLastCur.X, wr.Top+cp.Y-dragLastCur.Y)
				dragLastCur = cp
			}
		}
	} else {
		wasDragging := false
		if pressArmed {
			if dragActive {
				wasDragging = true
				snapAfterDrag(hwnd)
				snappedThisTick = true
			} else {
				dx := cp.X - pressStart.X
				dy := cp.Y - pressStart.Y
				if abs32(dx) <= tapMoveSlop && abs32(dy) <= tapMoveSlop {
					// 缩在边缘时，左键点击露出的身体只负责把桌宠滑出来，不额外触发表情；
					// 完整显示时的左键点击才当作摸头/互动。
					hitMu.Lock()
					revealOnClick := snapHidden
					cb := clickCb
					hitMu.Unlock()
					if revealOnClick {
						revealSnapEdge(hwnd)
					} else if cb != nil {
						cb()
					}
				}
			}
		}
		pressArmed = false
		dragActive = false
		if wasDragging {
			hitMu.Lock()
			cb := dragEndCb
			hitMu.Unlock()
			if cb != nil {
				go cb()
			}
		}
	}

	if !snappedThisTick {
		updateSnapAutoHide(hwnd, cp, dragActive)
	}
	if !dragActive {
		if setTransparent(hwnd, !over) {
			resyncCursor(cp)
		}
	}
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func stopInteractWatcher() {
	hitMu.Lock()
	stop := interactStop
	done := interactDone
	interactRunning = false
	interactStop = nil
	interactDone = nil
	interactHwnd = 0
	hitMu.Unlock()
	if stop != nil {
		close(stop)
	}
	if done != nil {
		<-done
	}
}

func petWndProc(hwnd uintptr, msg uint32, wparam uintptr, lparam unsafe.Pointer) uintptr {
	if msg == wmPetContextMenu {
		return uintptr(showPetContextMenuOnUIThread(hwnd))
	}
	if ret, handled := handlePetMenuOwnerDrawMessage(hwnd, msg, lparam); handled {
		return ret
	}
	lparamValue := uintptr(lparam)
	if ret, handled := handleActivationWindowMessage(hwnd, msg); handled {
		return ret
	}
	if ret, handled := handleHotkeyWindowMessage(hwnd, msg, wparam); handled {
		return ret
	}
	if ret, handled := handleTrayWindowMessage(hwnd, msg, lparamValue); handled {
		return ret
	}

	hitMu.Lock()
	op := origProc
	hitMu.Unlock()
	if op != 0 {
		r, _, _ := procCallWindowProcW.Call(op, hwnd, uintptr(msg), wparam, lparamValue)
		return r
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparamValue)
	return r
}
