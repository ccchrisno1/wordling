package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"wordling/internal/logging"
	"wordling/internal/platform"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	doNotDisturbSettingKey   = "do_not_disturb"
	doNotDisturbPollInterval = time.Second
)

type doNotDisturbState struct {
	manualEnabled bool
	gameDetected  bool
	active        bool
}

func parseSettingBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

// loadManualDoNotDisturbSetting 从设置库读取用户手动设置的勿扰开关。
// 参数：无。
// 返回：是否手动开启；数据库未就绪时返回 false 和 nil，读取失败时返回错误。
func (a *App) loadManualDoNotDisturbSetting() (bool, error) {
	if a.store == nil {
		return false, nil
	}
	value, err := a.store.GetSetting(doNotDisturbSettingKey)
	if err != nil {
		return false, err
	}
	return parseSettingBool(value), nil
}

// currentDoNotDisturbState 返回当前勿扰状态的受锁快照。
// 参数：无。
// 返回：包含手动、游戏检测和实际生效状态的副本。
func (a *App) currentDoNotDisturbState() doNotDisturbState {
	a.doNotDisturbMu.Lock()
	defer a.doNotDisturbMu.Unlock()
	return a.doNotDisturb
}

// isDoNotDisturbActive 判断当前是否处于勿扰状态。
// 参数：无。
// 返回：手动开启或检测到游戏时为 true。
func (a *App) isDoNotDisturbActive() bool {
	return a.currentDoNotDisturbState().active
}

// detectGameProcess 检测当前是否有游戏进程在运行。
// 参数：无。
// 返回：检测到游戏时为 true；检测失败时记录警告并返回 false。
func (a *App) detectGameProcess() bool {
	gameDetected, err := platform.IsGameRunning()
	if err != nil {
		logging.Warnf("检测游戏进程失败: %v", err)
	}
	return gameDetected
}

// refreshDoNotDisturbState 从设置库读取手动开关并重新检测游戏，然后应用最新勿扰状态。
// 参数：无。
// 返回：无；读取设置失败时记录警告并保持原状态。
func (a *App) refreshDoNotDisturbState() {
	manualEnabled, err := a.loadManualDoNotDisturbSetting()
	if err != nil {
		logging.Warnf("读取勿扰模式设置失败: %v", err)
		return
	}
	a.applyDoNotDisturbState(manualEnabled, a.detectGameProcess())
}

// applyDoNotDisturbState 根据手动开关和游戏检测结果计算并应用勿扰状态。
// 参数 manualEnabled 表示用户是否手动开启；gameDetected 表示是否检测到游戏。
// 返回：无。状态变化时同步菜单和桌宠，并在开启时取消当前答题卡。
func (a *App) applyDoNotDisturbState(manualEnabled, gameDetected bool) {
	nextState := doNotDisturbState{
		manualEnabled: manualEnabled,
		gameDetected:  gameDetected,
		active:        manualEnabled || gameDetected,
	}
	a.doNotDisturbMu.Lock()
	changed := a.doNotDisturb != nextState
	a.doNotDisturb = nextState
	a.doNotDisturbMu.Unlock()
	if !changed || a.settingsOnly {
		return
	}

	platform.SetDoNotDisturbMenuState(nextState.active, nextState.gameDetected)
	platform.SetDoNotDisturb(a.petWindowHandle(), nextState.active)
	if nextState.active {
		a.mu.Lock()
		hadSession := a.session != nil
		a.session = nil
		a.mu.Unlock()
		if hadSession && a.ctx != nil {
			runtime.EventsEmit(a.ctx, "quiz:cancel")
		}
		logging.Infof("勿扰模式已开启（手动=%v，检测到游戏=%v）",
			nextState.manualEnabled, nextState.gameDetected)
		return
	}
	logging.Infof("勿扰模式已关闭")
}

// watchDoNotDisturb 每秒刷新一次勿扰状态，直到上下文结束。
// 参数 ctx 用于在应用退出时结束监听循环。
// 返回：无；ctx 结束时阻塞返回。
func (a *App) watchDoNotDisturb(ctx context.Context) {
	if a.settingsOnly {
		return
	}
	ticker := time.NewTicker(doNotDisturbPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.refreshDoNotDisturbState()
		}
	}
}

// SetDoNotDisturb 保存并应用用户手动勿扰开关；检测到游戏时仍保持自动勿扰。
// 参数 enabled 为 true 表示开启，false 表示关闭。
// 返回：数据库未就绪或写入设置失败时返回错误，否则返回 nil。
func (a *App) SetDoNotDisturb(enabled bool) error {
	if a.store == nil {
		return fmt.Errorf("数据库尚未就绪")
	}
	value := "0"
	if enabled {
		value = "1"
	}
	if err := a.store.SetSetting(doNotDisturbSettingKey, value); err != nil {
		logging.Warnf("写入勿扰模式设置失败: %v", err)
		return err
	}
	logging.Infof("用户设置勿扰模式: %v", enabled)
	a.refreshDoNotDisturbState()
	return nil
}

// toggleDoNotDisturb 供托盘/右键菜单切换勿扰模式；自动勿扰期间不可手动关闭。
// 参数：无。
// 返回：无。
func (a *App) toggleDoNotDisturb() {
	state := a.currentDoNotDisturbState()
	if state.gameDetected {
		logging.Infof("检测到游戏正在运行，勿扰模式保持自动开启")
		return
	}
	if err := a.SetDoNotDisturb(!state.manualEnabled); err != nil {
		logging.Warnf("切换勿扰模式失败: %v", err)
	}
}
