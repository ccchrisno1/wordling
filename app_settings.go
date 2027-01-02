package main

import (
	"wordling/internal/logging"
	"wordling/internal/platform"
)

// AppSettings 是“软件设置”页需要的应用级设置。
type AppSettings struct {
	Version      string         `json:"version"`
	AutoStart    bool           `json:"autoStart"`
	DoNotDisturb bool           `json:"doNotDisturb"`
	GameDetected bool           `json:"gameDetected"`
	Theme        string         `json:"theme"`
	Proxy        ProxyConfig    `json:"proxy"`
	Hotkeys      []HotkeyConfig `json:"hotkeys"`
}

// GetAppVersion 返回当前应用版本号，供设置窗口页脚常驻显示。
// 参数：无。
// 返回：wails.json 中配置的版本号。
func (a *App) GetAppVersion() string {
	return appVersion
}

// GetAppSettings 返回软件设置页所需的版本、开机自启、勿扰模式、游戏检测和全局快捷键配置。
// 参数：无。
// 返回：应用设置快照；读取开机自启或勿扰开关失败时返回对应错误。
func (a *App) GetAppSettings() (AppSettings, error) {
	settings := AppSettings{Version: appVersion}
	if configs, err := a.hotkeyConfigs(); err != nil {
		logging.Warnf("读取全局快捷键配置失败: %v", err)
	} else {
		settings.Hotkeys = configs
	}
	theme, err := a.loadThemeSetting()
	if err != nil {
		logging.Warnf("读取主题设置失败: %v", err)
		return settings, err
	}
	settings.Theme = theme
	proxy, err := a.loadProxyConfig()
	if err != nil {
		logging.Warnf("读取代理设置失败: %v", err)
		return settings, err
	}
	settings.Proxy = proxy

	enabled, err := platform.IsAutoStartEnabled()
	if err != nil {
		logging.Warnf("读取开机自启状态失败: %v", err)
		return settings, err
	}
	settings.AutoStart = enabled
	manualEnabled, err := a.loadManualDoNotDisturbSetting()
	if err != nil {
		logging.Warnf("读取勿扰模式设置失败: %v", err)
		return settings, err
	}
	gameDetected := a.detectGameProcess()
	settings.DoNotDisturb = manualEnabled || gameDetected
	settings.GameDetected = gameDetected
	return settings, nil
}

// SetAutoStart 开启或关闭当前用户的 wordling 开机自启。
// 参数 enabled 为 true 表示开启，false 表示关闭。
// 返回：写入开机自启项失败时返回错误，否则返回 nil。
func (a *App) SetAutoStart(enabled bool) error {
	if err := platform.SetAutoStart(enabled); err != nil {
		logging.Warnf("设置开机自启失败（enabled=%v）: %v", enabled, err)
		return err
	}
	if enabled {
		logging.Infof("已开启 wordling 开机自启")
	} else {
		logging.Infof("已关闭 wordling 开机自启")
	}
	return nil
}
