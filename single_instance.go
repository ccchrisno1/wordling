package main

import (
	"wordling/internal/logging"
	"wordling/internal/platform"
)

// notifyRunningInstance 请求已经运行的 Wordling 打开设置窗口，用于第二个实例退出前的用户反馈。
// 参数：无。
// 返回：无；找不到已运行主窗口或投递失败时只记录警告，不阻止第二个实例退出。
func notifyRunningInstance() {
	id, ok := hotkeyIDForAction(hotkeyOpenSettings)
	if !ok {
		logging.Warnf("未找到打开设置窗口的快捷键动作")
		return
	}
	if !platform.PostHotkeyByTitle(petWindowTitle, id) {
		logging.Warnf("已有 Wordling 实例在运行，但未能通知它打开设置窗口")
	}
}
