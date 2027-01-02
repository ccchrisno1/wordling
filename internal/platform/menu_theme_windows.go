//go:build windows

package platform

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

type menuColorRef uint32

type petMenuColors struct {
	Background         menuColorRef
	Text               menuColorRef
	MutedText          menuColorRef
	SelectedBackground menuColorRef
	SelectedText       menuColorRef
	Separator          menuColorRef
}

func menuRGB(r, g, b uint8) menuColorRef {
	return menuColorRef(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

var (
	lightPetMenuColors = petMenuColors{
		Background:         menuRGB(255, 253, 248),
		Text:               menuRGB(43, 39, 33),
		MutedText:          menuRGB(111, 101, 86),
		SelectedBackground: menuRGB(246, 228, 220),
		SelectedText:       menuRGB(142, 44, 28),
		Separator:          menuRGB(222, 212, 195),
	}
	darkPetMenuColors = petMenuColors{
		Background:         menuRGB(33, 29, 24),
		Text:               menuRGB(244, 237, 225),
		MutedText:          menuRGB(176, 162, 142),
		SelectedBackground: menuRGB(59, 35, 30),
		SelectedText:       menuRGB(242, 154, 130),
		Separator:          menuRGB(59, 52, 43),
	}
	menuThemePreference = "light"
)

func normalizePetMenuTheme(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "dark":
		return "dark"
	case "system":
		return "system"
	default:
		return "light"
	}
}

// SetPetMenuTheme 保存原生菜单使用的主题偏好；实际绘制时会再解析跟随系统主题。
// 参数 mode 为 light/dark/system，未知值按浅色处理。
// 返回：无。
func SetPetMenuTheme(mode string) {
	menuStateMu.Lock()
	menuThemePreference = normalizePetMenuTheme(mode)
	menuStateMu.Unlock()
}

// petMenuColorsFor 根据主题偏好和系统当前主题选择菜单配色。
// 参数 preference 为 light/dark/system，systemDark 表示跟随系统时系统当前是否为深色。
// 返回：菜单配色；浅色和深色分别对应设置页的暖纸与暖黑主题 token。
func petMenuColorsFor(preference string, systemDark bool) petMenuColors {
	switch normalizePetMenuTheme(preference) {
	case "dark":
		return darkPetMenuColors
	case "system":
		if systemDark {
			return darkPetMenuColors
		}
	}
	return lightPetMenuColors
}

// currentPetMenuColors 读取当前主题偏好并解析菜单实际配色。
// 返回：当前应使用的菜单配色；跟随系统时会读取 Windows 的 AppsUseLightTheme。
func currentPetMenuColors() petMenuColors {
	menuStateMu.Lock()
	preference := menuThemePreference
	menuStateMu.Unlock()
	return petMenuColorsFor(preference, preference == "system" && systemUsesDarkApps())
}

func systemUsesDarkApps() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false
	}
	return value == 0
}
