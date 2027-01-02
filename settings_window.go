package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"wordling/internal/logging"
	"wordling/internal/platform"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	settingsTabEnv   = "WORDLING_SETTINGS_TAB"
	settingsTabEvent = "settings:tab-requested"

	settingsTabPlan  = "plan"
	settingsTabWords = "words"
	settingsTabApp   = "app"
	settingsTabAbout = "about"

	settingsWindowReadyTimeout = 5 * time.Second
	settingsWindowReadyPoll    = 100 * time.Millisecond
)

type settingsTabRoute struct {
	tab     string
	command int
}

var settingsTabRoutes = []settingsTabRoute{
	{tab: settingsTabPlan, command: platform.PetMenuPlan},
	{tab: settingsTabWords, command: platform.PetMenuWords},
	{tab: settingsTabApp, command: platform.PetMenuSettings},
	{tab: settingsTabAbout, command: platform.PetMenuAbout},
}

// normalizeSettingsTab 校验设置标签名；未知或空值返回空字符串。
func normalizeSettingsTab(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	for _, route := range settingsTabRoutes {
		if route.tab == value {
			return value
		}
	}
	return ""
}

// settingsTabForMenuCommand 把设置相关的菜单命令 id 转换为前端标签名。
func settingsTabForMenuCommand(cmd int) (string, bool) {
	for _, route := range settingsTabRoutes {
		if route.command == cmd {
			return route.tab, true
		}
	}
	return "", false
}

// menuCommandForSettingsTab 把前端标签名转换为用于跨进程切换的菜单命令 id。
func menuCommandForSettingsTab(tab string) (int, bool) {
	value := normalizeSettingsTab(tab)
	for _, route := range settingsTabRoutes {
		if route.tab == value {
			return route.command, true
		}
	}
	return 0, false
}

// QuitApp 请求退出桌宠进程；shutdown 阶段会同时结束设置窗口子进程。
// 参数：无。
// 返回：无；设置窗口模式下不执行退出。
func (a *App) QuitApp() {
	if a.settingsOnly {
		return
	}
	logging.Infof("用户选择退出 wordling")
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

// handlePetMenuCommand 统一执行桌宠右键菜单或托盘菜单返回的命令。
// 参数 cmd 为 platform.PetMenu* 命令 id。
// 返回：无；未知命令会被忽略。
func (a *App) handlePetMenuCommand(cmd int) {
	switch cmd {
	case platform.PetMenuStartReview:
		a.StartReview()
	case platform.PetMenuChat:
		a.openChatDialog()
	case platform.PetMenuToggleDoNotDisturb:
		a.toggleDoNotDisturb()
	case platform.PetMenuPlan, platform.PetMenuWords, platform.PetMenuSettings, platform.PetMenuAbout:
		a.openSettingsForMenuCommand(cmd)
	case platform.PetMenuExit:
		a.QuitApp()
	}
}

// openSettingsForMenuCommand 把菜单命令对应的标签打开到设置窗口，并记录失败原因。
func (a *App) openSettingsForMenuCommand(cmd int) {
	tab, ok := settingsTabForMenuCommand(cmd)
	if !ok {
		logging.Warnf("忽略未知的设置菜单命令: %d", cmd)
		return
	}
	if err := a.openSettingsTab(tab); err != nil {
		logging.Errorf("打开设置窗口失败（标签=%s）: %v", tab, err)
	}
}

// OpenSettings 打开设置窗口的“设置”标签；已经打开时切换标签并带到前台。
// 参数：无。
// 返回：获取程序路径或启动子进程失败时返回错误，否则返回 nil。
func (a *App) OpenSettings() error {
	return a.openSettingsTab(settingsTabApp)
}

// openSettingsTab 启动独立的设置窗口子进程，或在窗口已打开时把对应标签置前。
// 参数 tab 为 plan/words/app/about；非法标签或窗口启动失败时返回错误。
// 返回：无副作用之外的错误；新窗口通过 WORDLING_SETTINGS_TAB 环境变量接收初始标签。
func (a *App) openSettingsTab(tab string) error {
	if a.settingsOnly {
		return nil
	}
	rawTab := tab
	tab = normalizeSettingsTab(tab)
	if tab == "" {
		return fmt.Errorf("不支持的设置标签: %q", rawTab)
	}

	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()

	if a.settingsProc != nil {
		return a.activateSettingsTab(a.settingsProc.Pid, tab)
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	cmd := exec.Command(exe)
	cmd.Env = settingsChildEnv(tab)
	if err := cmd.Start(); err != nil {
		logging.Errorf("启动设置窗口失败: %v", err)
		return fmt.Errorf("启动设置窗口失败: %w", err)
	}
	proc := cmd.Process
	a.settingsProc = proc
	logging.Infof("已打开设置窗口，pid=%d，标签=%s", proc.Pid, tab)

	go func() {
		_ = cmd.Wait()
		a.settingsMu.Lock()
		if a.settingsProc == proc {
			a.settingsProc = nil
		}
		a.settingsMu.Unlock()
		logging.Infof("设置窗口已关闭")
	}()
	return nil
}

// activateSettingsTab 通知已打开的设置窗口切换标签，再把窗口恢复到前台。
// 参数 pid 为设置子进程 PID，tab 为合法标签名；窗口正在创建时会在限定时间内重试投递。
// 返回：找不到设置窗口或等待超时时返回错误；消息投递成功后无额外错误。
func (a *App) activateSettingsTab(pid int, tab string) error {
	cmd, ok := menuCommandForSettingsTab(tab)
	if !ok {
		return fmt.Errorf("不支持的设置标签: %q", tab)
	}
	deadline := time.Now().Add(settingsWindowReadyTimeout)
	for {
		if platform.PostSettingsTabByPID(pid, cmd) {
			platform.ActivateSettingsWindowByPID(pid)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("设置窗口尚未就绪，无法切换到 %q 标签", tab)
		}
		time.Sleep(settingsWindowReadyPoll)
	}
}

// installSettingsTabHook 在设置窗口进程里安装跨进程切换标签的消息钩子。
func (a *App) installSettingsTabHook() {
	if !a.settingsOnly {
		return
	}
	if hwnd := platform.MainWindowHandle(); hwnd != 0 {
		platform.InstallSettingsTabHook(hwnd, a.handleSettingsTabCommand)
	}
}

// handleSettingsTabCommand 接收其他进程发来的标签切换请求，记录待切换标签并通知前端。
// 参数 cmd 为 platform.PetMenuPlan/PetMenuWords/PetMenuSettings/PetMenuAbout。
// 返回：无；前端未监听时请求会保留到下一次 ConsumeSettingsTab 调用。
func (a *App) handleSettingsTabCommand(cmd int) {
	tab, ok := settingsTabForMenuCommand(cmd)
	if !ok {
		logging.Warnf("忽略未知的设置标签命令: %d", cmd)
		return
	}
	a.queueSettingsTab(tab)
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, settingsTabEvent)
	}
}

// queueSettingsTab 记录最近一次期望的设置标签；未知或空标签直接忽略。
func (a *App) queueSettingsTab(tab string) {
	tab = normalizeSettingsTab(tab)
	if tab == "" {
		return
	}
	a.settingsTabMu.Lock()
	a.pendingSettingsTab = tab
	a.settingsTabMu.Unlock()
}

// ConsumeSettingsTab 取出并清除待切换的标签，供设置页挂载时补处理监听注册前到达的请求。
// 参数：无。
// 返回：plan/words/app/about 之一；没有待处理请求时返回空字符串。
func (a *App) ConsumeSettingsTab() string {
	if !a.settingsOnly {
		return ""
	}
	a.settingsTabMu.Lock()
	defer a.settingsTabMu.Unlock()
	tab := a.pendingSettingsTab
	a.pendingSettingsTab = ""
	return tab
}

// settingsChildEnv 构造设置子进程的环境变量，移除开发服务器和模式相关变量。
// 参数 tab 为子进程首次显示的标签；调用方需先完成校验。
// 返回：包含模式、父进程 PID 和目标标签的环境变量切片。
func settingsChildEnv(tab string) []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+3)
	for _, kv := range env {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		switch strings.ToUpper(key) {
		case "DEVSERVER", "WORDLING_MODE", "WORDLING_PARENT_PID", settingsTabEnv:
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "WORDLING_MODE=settings", "WORDLING_PARENT_PID="+strconv.Itoa(os.Getpid()), settingsTabEnv+"="+tab)
	return out
}
