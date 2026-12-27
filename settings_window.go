package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"wordling/internal/logging"
	"wordling/internal/platform"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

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
	case platform.PetMenuSettings:
		if err := a.OpenSettings(); err != nil {
			logging.Errorf("打开设置窗口失败: %v", err)
		}
	case platform.PetMenuExit:
		a.QuitApp()
	}
}

// OpenSettings 启动独立的设置窗口子进程；已经打开时将其带到前台。
// 参数：无。
// 返回：获取程序路径或启动子进程失败时返回错误，否则返回 nil。
func (a *App) OpenSettings() error {
	if a.settingsOnly {
		return nil
	}

	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()

	if a.settingsProc != nil {
		platform.ActivateWindowByTitle(settingsWindowTitle)
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	cmd := exec.Command(exe)
	cmd.Env = settingsChildEnv()
	if err := cmd.Start(); err != nil {
		logging.Errorf("启动设置窗口失败: %v", err)
		return fmt.Errorf("启动设置窗口失败: %w", err)
	}
	proc := cmd.Process
	a.settingsProc = proc
	logging.Infof("已打开设置窗口，pid=%d", proc.Pid)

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

// settingsChildEnv 构造设置子进程的环境变量，移除开发服务器和模式相关变量。
func settingsChildEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		switch strings.ToUpper(key) {
		case "DEVSERVER", "WORDLING_MODE", "WORDLING_PARENT_PID":
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "WORDLING_MODE=settings", "WORDLING_PARENT_PID="+strconv.Itoa(os.Getpid()))
	return out
}
