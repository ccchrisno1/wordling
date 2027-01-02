//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	procCreateMutexW     = kernel32.NewProc("CreateMutexW")
	singleInstanceHandle uintptr
	errnoAlreadyExists   = syscall.Errno(183)
	errnoAccessDenied    = syscall.Errno(5)
)

// TryAcquireSingleInstance 尝试获取会话级命名互斥锁，确保同一用户会话只运行一个 Wordling 主进程。
// 参数 name 为互斥锁名称；不能为空。返回值 acquired 表示当前进程是否为唯一实例；返回 error 表示互斥锁创建失败。
// 调用方在 acquired 为 true 时应保证进程退出前调用 ReleaseSingleInstance，否则下一次启动会被误判为已有实例。
func TryAcquireSingleInstance(name string) (bool, error) {
	if name == "" {
		return false, fmt.Errorf("单实例互斥锁名称为空")
	}
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return false, fmt.Errorf("转换单实例互斥锁名称失败: %w", err)
	}
	handle, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if handle == 0 {
		if callErr == errnoAccessDenied {
			return false, nil
		}
		return false, fmt.Errorf("创建单实例互斥锁 %q 失败: %w", name, callErr)
	}
	if callErr == errnoAlreadyExists {
		procCloseHandle.Call(handle)
		return false, nil
	}
	singleInstanceHandle = handle
	return true, nil
}

// ReleaseSingleInstance 释放当前进程持有的单实例互斥锁。
// 参数：无。返回：无；未持有时调用无副作用。
func ReleaseSingleInstance() {
	if singleInstanceHandle == 0 {
		return
	}
	procCloseHandle.Call(singleInstanceHandle)
	singleInstanceHandle = 0
}

// PostHotkeyByTitle 向标题匹配的顶层窗口投递 WM_HOTKEY 消息。
// 参数 title 为已运行实例的主窗口标题，id 为由 hotkeyBaseID 派生的快捷键动作 ID。
// 返回：窗口不存在或消息投递失败时返回 false。
func PostHotkeyByTitle(title string, id int) bool {
	hwnd := findWindowByTitle(title)
	if hwnd == 0 {
		return false
	}
	ok, _, _ := procPostMessageW.Call(hwnd, uintptr(wmHotkey), uintptr(id), 0)
	return ok != 0
}
