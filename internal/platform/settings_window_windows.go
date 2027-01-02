//go:build windows

package platform

import (
	"sync"
	"syscall"
)

var (
	settingsTabHookMu     sync.Mutex
	settingsTabOrigProc   uintptr
	settingsTabHookSet    bool
	settingsTabCallback   func(int)
	settingsTabWndProcPtr uintptr
)

// InstallSettingsTabHook 为设置窗口安装窗口子类化，用于接收其他进程发来的标签切换请求。
// 参数 hwnd 为设置窗口句柄；onSelect 在 UI 消息到达时收到菜单命令 id，会在独立 goroutine 中调用。
// 返回：无。重复调用只会更新回调，不会重复子类化；钩子只在设置窗口进程内使用。
func InstallSettingsTabHook(hwnd uintptr, onSelect func(int)) {
	settingsTabHookMu.Lock()
	settingsTabCallback = onSelect
	if settingsTabHookSet || hwnd == 0 {
		settingsTabHookMu.Unlock()
		return
	}
	settingsTabWndProcPtr = syscall.NewCallback(settingsTabWindowProc)
	r, _, _ := procSetWindowLongPtrW.Call(hwnd, uintPtrFromInt32(gwlWndProc), settingsTabWndProcPtr)
	settingsTabOrigProc = uintptr(r)
	settingsTabHookSet = true
	settingsTabHookMu.Unlock()
	logInfof("已子类化设置窗口过程，原 WNDPROC=0x%X", uintptr(r))
}

// PostSettingsTabByPID 向指定设置子进程的窗口投递标签切换请求。
// 参数 pid 为主进程启动的设置子进程 PID，cmd 为 platform.PetMenuPlan/PetMenuWords/PetMenuSettings/PetMenuAbout 之一。
// 返回：子进程没有可用窗口、命令无效或消息投递失败时返回 false；避免升级期间按标题误发给其他 Wordling 窗口。
func PostSettingsTabByPID(pid int, cmd int) bool {
	if pid <= 0 || cmd == 0 {
		return false
	}
	hwnd := FindWindowByPID(uint32(pid))
	if hwnd == 0 {
		return false
	}
	ok, _, _ := procPostMessageW.Call(hwnd, wmSettingsTab, uintptr(cmd), 0)
	return ok != 0
}

// ActivateSettingsWindowByPID 恢复并激活指定的设置子进程窗口。
// 参数 pid 为设置子进程 PID；只操作该进程自己的顶层窗口。
// 返回：找不到窗口时返回 false；成功时窗口从最小化恢复并尝试切到前台。
func ActivateSettingsWindowByPID(pid int) bool {
	if pid <= 0 {
		return false
	}
	hwnd := FindWindowByPID(uint32(pid))
	if hwnd == 0 {
		return false
	}
	procShowWindow.Call(hwnd, swRestore)
	forceForegroundWindow(hwnd)
	return true
}

func settingsTabWindowProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	if msg == wmSettingsTab {
		settingsTabHookMu.Lock()
		cb := settingsTabCallback
		settingsTabHookMu.Unlock()
		if cb != nil {
			// 与托盘菜单一致，业务回调放到 goroutine，避免在窗口过程里调用 Wails runtime。
			go cb(int(wparam))
		}
		return 0
	}

	settingsTabHookMu.Lock()
	orig := settingsTabOrigProc
	settingsTabHookMu.Unlock()
	if orig != 0 {
		r, _, _ := procCallWindowProcW.Call(orig, hwnd, uintptr(msg), wparam, lparam)
		return r
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}
