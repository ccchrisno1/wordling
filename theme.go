package main

import (
	"context"
	"fmt"
	"strings"

	"wordling/internal/logging"
	"wordling/internal/platform"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	themeLight        = "light"
	themeDark         = "dark"
	themeSystem       = "system"
	defaultTheme      = themeLight
	themeSettingKey   = "theme"
	themeChangedEvent = "theme:changed"
)

// normalizeThemeMode 校验主题偏好值并返回标准写法。
// 参数 raw 为 light/dark/system（忽略大小写与首尾空白）。
// 返回：标准主题值；空值或未知值返回错误。
func normalizeThemeMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case themeLight:
		return themeLight, nil
	case themeDark:
		return themeDark, nil
	case themeSystem:
		return themeSystem, nil
	default:
		return "", fmt.Errorf("不支持的主题选项: %q", raw)
	}
}

// loadThemeSetting 从设置库读取主题偏好；未设置或值无效时使用浅色。
// 参数：无。
// 返回：light/dark/system；数据库读取失败时返回错误。
func (a *App) loadThemeSetting() (string, error) {
	if a.store == nil {
		return defaultTheme, nil
	}
	raw, err := a.store.GetSetting(themeSettingKey)
	if err != nil {
		return "", fmt.Errorf("读取主题设置失败: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return defaultTheme, nil
	}
	mode, err := normalizeThemeMode(raw)
	if err != nil {
		logging.Warnf("设置库中的主题值无效，已使用浅色: %v", err)
		return defaultTheme, nil
	}
	return mode, nil
}

// GetTheme 返回当前保存的主题偏好，供设置窗口和桌宠窗口初始化页面主题。
// 参数：无。
// 返回：light/dark/system；读取设置库失败时返回错误。
func (a *App) GetTheme() (string, error) {
	return a.loadThemeSetting()
}

// SetTheme 保存主题偏好，并立即应用到当前窗口及其原生标题栏。
// 参数 mode 为 light/dark/system。
// 返回：选项无效、数据库未就绪或写入失败时返回错误；桌宠主进程保存时会额外通知其前端。
func (a *App) SetTheme(mode string) error {
	normalized, err := normalizeThemeMode(mode)
	if err != nil {
		return err
	}
	if a.store == nil {
		return fmt.Errorf("数据库尚未就绪，无法保存主题")
	}
	if err := a.store.SetSetting(themeSettingKey, normalized); err != nil {
		return fmt.Errorf("保存主题设置失败: %w", err)
	}
	a.applyWindowTheme(normalized)
	a.setAppliedTheme(normalized)
	if !a.settingsOnly && a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, themeChangedEvent, normalized)
	}
	logging.Infof("主题设置已保存: %s", normalized)
	return nil
}

// initTheme 在窗口启动时读取并应用主题偏好；失败时会记录日志并回退浅色。
func (a *App) initTheme() {
	mode, err := a.loadThemeSetting()
	if err != nil {
		logging.Warnf("读取主题设置失败，已使用浅色: %v", err)
		mode = defaultTheme
	}
	a.applyWindowTheme(mode)
	a.setAppliedTheme(mode)
}

// syncThemeFromStore 检查设置库中的主题变化，并在桌宠主进程同步原生主题与前端事件。
// 参数 ctx 用于向桌宠窗口前端发送主题事件；主进程的心跳线程每 500 毫秒调用一次。
// 返回：无；只有主题偏好发生变化时才触发窗口更新和事件。
func (a *App) syncThemeFromStore(ctx context.Context) {
	mode, err := a.loadThemeSetting()
	if err != nil {
		logging.Warnf("同步主题设置失败: %v", err)
		return
	}
	a.themeMu.Lock()
	changed := a.appliedTheme != mode
	a.themeMu.Unlock()
	if !changed {
		return
	}
	a.applyWindowTheme(mode)
	a.setAppliedTheme(mode)
	if ctx != nil {
		wailsruntime.EventsEmit(ctx, themeChangedEvent, mode)
	}
	logging.Infof("主题设置已同步: %s", mode)
}

// applyWindowTheme 更新 Wails 窗口的原生主题（主要是设置窗口的标题栏）。
// 参数 mode 为 light/dark/system；系统模式下由 Wails 跟随 Windows 主题变化。
func (a *App) applyWindowTheme(mode string) {
	platform.SetPetMenuTheme(mode)
	if a.ctx == nil {
		return
	}
	switch mode {
	case themeDark:
		wailsruntime.WindowSetDarkTheme(a.ctx)
	case themeSystem:
		wailsruntime.WindowSetSystemDefaultTheme(a.ctx)
	default:
		wailsruntime.WindowSetLightTheme(a.ctx)
	}
}

// setAppliedTheme 记录当前进程已经应用的主题，避免心跳线程重复广播。
func (a *App) setAppliedTheme(mode string) {
	a.themeMu.Lock()
	a.appliedTheme = mode
	a.themeMu.Unlock()
}
