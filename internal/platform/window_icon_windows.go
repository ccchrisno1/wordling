//go:build windows

package platform

const (
	wmSetIcon         = 0x0080
	iconSmall         = 0
	iconBig           = 1
	appIconResourceID = 3
)

// SetWindowIcon 把 exe 内嵌的应用图标同时设为窗口的大图标和小图标。
// Wails 创建窗口时只设置小图标，任务栏可能继续读取旧的图标缓存；显式设置大图标可让任务栏改用当前图标。
// 参数 hwnd 为窗口句柄；句柄无效或找不到图标资源时保持窗口原状。
// 返回：无。
func SetWindowIcon(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	instance, _, _ := procGetModuleHandleW.Call(0)
	if instance == 0 {
		return
	}
	icon, _, _ := procLoadIconW.Call(instance, appIconResourceID)
	if icon == 0 {
		return
	}
	procSendMessageW.Call(hwnd, wmSetIcon, iconBig, icon)
	procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, icon)
}
