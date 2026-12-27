package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"wordling/internal/logging"
	"wordling/internal/platform"
)

const (
	hotkeySettingKey = "hotkey_settings"
	hotkeyStatusKey  = "hotkey_registration_status"
	hotkeyBaseID     = 0x5700
	hotkeyRetryDelay = 5 * time.Second

	hotkeyQuickAdd           = "quickAdd"
	hotkeyStartReview        = "startReview"
	hotkeyOpenSettings       = "openSettings"
	hotkeyToggleDoNotDisturb = "toggleDoNotDisturb"
)

// HotkeyConfig 是设置页“全局快捷键”模块展示的一项配置。
type HotkeyConfig struct {
	Action             string `json:"action"`
	Label              string `json:"label"`
	Description        string `json:"description"`
	Accelerator        string `json:"accelerator"`
	DefaultAccelerator string `json:"defaultAccelerator"`
	Registered         bool   `json:"registered"`
	Error              string `json:"error"`
}

type hotkeyDefinition struct {
	action             string
	label              string
	description        string
	defaultAccelerator string
}

var hotkeyDefinitions = []hotkeyDefinition{
	{
		action:             hotkeyQuickAdd,
		label:              "快速添加单词",
		description:        "复制网页或文档里的单词后按下，自动读取剪贴板并打开添加卡片。",
		defaultAccelerator: "Ctrl+Alt+Shift+W",
	},
	{
		action:             hotkeyStartReview,
		label:              "开始复习",
		description:        "立即开始一组复习；没有到期单词时会提前复习最近的一组。",
		defaultAccelerator: "Ctrl+Alt+Shift+R",
	},
	{
		action:             hotkeyOpenSettings,
		label:              "打开软件设置",
		description:        "打开或激活设置窗口。",
		defaultAccelerator: "Ctrl+Alt+Shift+S",
	},
	{
		action:             hotkeyToggleDoNotDisturb,
		label:              "切换勿扰模式",
		description:        "临时开启或关闭勿扰模式，避免被到点抽查打断。",
		defaultAccelerator: "Ctrl+Alt+Shift+D",
	},
}

type hotkeyRegistrationStatus struct {
	Accelerator string `json:"accelerator"`
	Registered  bool   `json:"registered"`
	Error       string `json:"error,omitempty"`
}

type parsedHotkey struct {
	modifiers  uint32
	virtualKey uint32
	text       string
}

// 所有已配置的快捷键都使用固定的动作 ID，设置页只负责保存文本，
// 实际注册由常驻桌宠进程在 UI 线程完成。
func hotkeyIDForIndex(index int) int {
	return hotkeyBaseID + index
}

func hotkeyDefinitionForAction(action string) (hotkeyDefinition, bool) {
	for _, def := range hotkeyDefinitions {
		if def.action == action {
			return def, true
		}
	}
	return hotkeyDefinition{}, false
}

func hotkeyActionForID(id int) string {
	index := id - hotkeyBaseID
	if index < 0 || index >= len(hotkeyDefinitions) {
		return ""
	}
	return hotkeyDefinitions[index].action
}

func defaultHotkeyBindings() map[string]string {
	bindings := make(map[string]string, len(hotkeyDefinitions))
	for _, def := range hotkeyDefinitions {
		bindings[def.action] = def.defaultAccelerator
	}
	return bindings
}

// loadHotkeyBindings 读取各动作的快捷键文本；未保存或解析失败时回退到默认值。
// 参数：无。
// 返回：动作名到快捷键文本的映射；读取设置失败时返回错误。
func (a *App) loadHotkeyBindings() (map[string]string, error) {
	bindings := defaultHotkeyBindings()
	if a.store == nil {
		return bindings, nil
	}
	raw, err := a.store.GetSetting(hotkeySettingKey)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return bindings, nil
	}
	var stored map[string]string
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		logging.Warnf("解析快捷键设置失败，回退到默认快捷键: %v", err)
		return bindings, nil
	}
	for _, def := range hotkeyDefinitions {
		if value, ok := stored[def.action]; ok {
			bindings[def.action] = strings.TrimSpace(value)
		}
	}
	return bindings, nil
}

// saveHotkeyBindings 将快捷键文本规范化后写入设置库。
// 参数 bindings 为动作名到快捷键文本的映射。
// 返回：数据库未就绪或写入失败时返回错误，否则返回 nil。
func (a *App) saveHotkeyBindings(bindings map[string]string) error {
	if a.store == nil {
		return fmt.Errorf("数据库尚未就绪")
	}
	normalized := make(map[string]string, len(hotkeyDefinitions))
	for _, def := range hotkeyDefinitions {
		normalized[def.action] = strings.TrimSpace(bindings[def.action])
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	return a.store.SetSetting(hotkeySettingKey, string(raw))
}

// loadHotkeyStatuses 读取上次上报的快捷键注册状态，供设置页展示未生效原因。
// 参数：无。
// 返回：动作名到注册状态的映射；读取或解析失败时返回空映射。
func (a *App) loadHotkeyStatuses() map[string]hotkeyRegistrationStatus {
	statuses := make(map[string]hotkeyRegistrationStatus)
	if a.store == nil {
		return statuses
	}
	raw, err := a.store.GetSetting(hotkeyStatusKey)
	if err != nil {
		logging.Warnf("读取快捷键生效状态失败: %v", err)
		return statuses
	}
	if strings.TrimSpace(raw) == "" {
		return statuses
	}
	if err := json.Unmarshal([]byte(raw), &statuses); err != nil {
		logging.Warnf("解析快捷键生效状态失败: %v", err)
		return make(map[string]hotkeyRegistrationStatus)
	}
	return statuses
}

// saveHotkeyStatuses 将快捷键注册状态写入设置库。
// 参数 statuses 为动作名到注册状态的映射。
// 返回：无；数据库未就绪或写入失败时仅记录日志。
func (a *App) saveHotkeyStatuses(statuses map[string]hotkeyRegistrationStatus) {
	if a.store == nil {
		return
	}
	raw, err := json.Marshal(statuses)
	if err != nil {
		logging.Warnf("序列化快捷键生效状态失败: %v", err)
		return
	}
	if err := a.store.SetSetting(hotkeyStatusKey, string(raw)); err != nil {
		logging.Warnf("保存快捷键生效状态失败: %v", err)
	}
}

// hotkeyConfigs 组装设置页展示的快捷键配置列表（文本、默认值和生效状态）。
// 参数：无。
// 返回：按内置顺序排列的配置；读取快捷键绑定失败时返回错误。
func (a *App) hotkeyConfigs() ([]HotkeyConfig, error) {
	bindings, err := a.loadHotkeyBindings()
	if err != nil {
		return nil, err
	}
	statuses := a.loadHotkeyStatuses()
	configs := make([]HotkeyConfig, 0, len(hotkeyDefinitions))
	for _, def := range hotkeyDefinitions {
		accelerator := bindings[def.action]
		config := HotkeyConfig{
			Action:             def.action,
			Label:              def.label,
			Description:        def.description,
			Accelerator:        accelerator,
			DefaultAccelerator: def.defaultAccelerator,
		}
		if accelerator != "" {
			if status, ok := statuses[def.action]; ok && status.Accelerator == accelerator {
				config.Registered = status.Registered
				config.Error = status.Error
			}
		}
		configs = append(configs, config)
	}
	return configs, nil
}

// SetHotkey 修改一个动作的全局快捷键；accelerator 为空表示停用该动作。
// 设置窗口只保存配置，实际注册由常驻桌宠进程轮询设置库后完成。
// 参数 action 为动作 id，accelerator 为新的快捷键文本。
// 返回：数据库未就绪、动作未知、格式非法、与其他快捷键冲突或保存失败时返回错误，否则返回 nil。
func (a *App) SetHotkey(action, accelerator string) error {
	if a.store == nil {
		return fmt.Errorf("数据库尚未就绪")
	}
	if _, ok := hotkeyDefinitionForAction(action); !ok {
		return fmt.Errorf("未知的快捷键动作：%s", action)
	}
	normalized, err := normalizeAccelerator(accelerator)
	if err != nil {
		return err
	}
	bindings, err := a.loadHotkeyBindings()
	if err != nil {
		return err
	}
	if normalized != "" {
		for _, def := range hotkeyDefinitions {
			if def.action == action {
				continue
			}
			other, err := normalizeAccelerator(bindings[def.action])
			if err != nil || other == "" {
				continue
			}
			if other == normalized {
				return fmt.Errorf("快捷键 %s 已被「%s」使用", normalized, def.label)
			}
		}
	}
	bindings[action] = normalized
	if err := a.saveHotkeyBindings(bindings); err != nil {
		logging.Warnf("保存快捷键设置失败: %v", err)
		return err
	}
	if normalized == "" {
		logging.Infof("已停用快捷键: %s", action)
	} else {
		logging.Infof("已设置快捷键: %s = %s", action, normalized)
	}
	return nil
}

// ResetHotkeys 把所有全局快捷键恢复为默认组合。
// 参数：无。
// 返回：保存默认配置失败时返回错误，否则返回 nil。
func (a *App) ResetHotkeys() error {
	if err := a.saveHotkeyBindings(defaultHotkeyBindings()); err != nil {
		logging.Warnf("恢复默认快捷键失败: %v", err)
		return err
	}
	logging.Infof("已恢复默认快捷键")
	return nil
}

// syncGlobalHotkeys 检查设置库中的快捷键配置，有变化或到重试时间时重新注册。
// 参数：无。
// 返回：无。注册结果写入设置库，注册失败的项会周期性重试。
func (a *App) syncGlobalHotkeys() {
	if a.settingsOnly || a.store == nil {
		return
	}
	a.hotkeySyncMu.Lock()
	defer a.hotkeySyncMu.Unlock()

	bindings, err := a.loadHotkeyBindings()
	if err != nil {
		logging.Warnf("读取快捷键设置失败: %v", err)
		return
	}
	now := time.Now()
	snapshot := hotkeySnapshot(bindings)
	changed := snapshot != a.hotkeySnapshot
	if snapshot == a.hotkeySnapshot {
		if a.hotkeyRetryAt.IsZero() || now.Before(a.hotkeyRetryAt) {
			return
		}
	}

	hwnd := platform.MainWindowHandle()
	if hwnd == 0 {
		logging.Warnf("桌宠窗口尚未就绪，暂时无法注册全局快捷键")
		return
	}

	bindingsToRegister := make([]platform.HotkeyBinding, 0, len(hotkeyDefinitions))
	parseErrors := make(map[string]string)
	parsedByAction := make(map[string]parsedHotkey)
	for index, def := range hotkeyDefinitions {
		accelerator := bindings[def.action]
		if accelerator == "" {
			continue
		}
		parsed, err := parseAccelerator(accelerator)
		if err != nil {
			parseErrors[def.action] = err.Error()
			continue
		}
		parsedByAction[def.action] = parsed
		bindingsToRegister = append(bindingsToRegister, platform.HotkeyBinding{
			ID:         hotkeyIDForIndex(index),
			Modifiers:  parsed.modifiers,
			VirtualKey: parsed.virtualKey,
			Activate:   def.action != hotkeyToggleDoNotDisturb,
		})
	}

	failures := platform.ReplaceGlobalHotkeys(hwnd, bindingsToRegister)
	statuses := make(map[string]hotkeyRegistrationStatus, len(hotkeyDefinitions))
	retry := false
	for index, def := range hotkeyDefinitions {
		accelerator := bindings[def.action]
		status := hotkeyRegistrationStatus{Accelerator: accelerator}
		switch {
		case accelerator == "":
		case parseErrors[def.action] != "":
			status.Error = parseErrors[def.action]
			if changed {
				logging.Warnf("全局快捷键格式无效: %s = %s: %s", def.label, accelerator, status.Error)
			}
		case failures[hotkeyIDForIndex(index)] != "":
			status.Error = failures[hotkeyIDForIndex(index)]
			retry = true
			if changed {
				logging.Warnf("注册全局快捷键失败: %s = %s: %s", def.label, accelerator, status.Error)
			} else {
				logging.Debugf("重试注册全局快捷键仍失败: %s = %s: %s", def.label, accelerator, status.Error)
			}
		default:
			if parsed, ok := parsedByAction[def.action]; ok {
				status.Registered = true
				if changed {
					logging.Infof("已注册全局快捷键: %s = %s", def.label, parsed.text)
				}
			}
		}
		statuses[def.action] = status
	}
	a.saveHotkeyStatuses(statuses)

	a.hotkeySnapshot = snapshot
	if retry {
		a.hotkeyRetryAt = now.Add(hotkeyRetryDelay)
	} else {
		a.hotkeyRetryAt = time.Time{}
	}
}

func hotkeySnapshot(bindings map[string]string) string {
	parts := make([]string, 0, len(hotkeyDefinitions))
	for _, def := range hotkeyDefinitions {
		parts = append(parts, def.action+"="+bindings[def.action])
	}
	return strings.Join(parts, "\n")
}

// handleGlobalHotkey 把全局快捷键 id 分派给对应的业务动作。
// 参数 id 为注册时使用的快捷键 ID（由 hotkeyBaseID 和动作定义生成）。
// 返回：无。
func (a *App) handleGlobalHotkey(id int) {
	action := hotkeyActionForID(id)
	switch action {
	case hotkeyQuickAdd:
		a.quickAddFromClipboard()
	case hotkeyStartReview:
		if a.isDoNotDisturbActive() {
			a.emitPetNotice("勿扰模式已开启，先关闭后再开始复习")
			return
		}
		a.StartReview()
	case hotkeyOpenSettings:
		if err := a.OpenSettings(); err != nil {
			logging.Errorf("打开设置窗口失败: %v", err)
		}
	case hotkeyToggleDoNotDisturb:
		a.toggleDoNotDisturb()
	}
}

func normalizeAccelerator(input string) (string, error) {
	parsed, err := parseAccelerator(input)
	if err != nil {
		if strings.TrimSpace(input) == "" {
			return "", nil
		}
		return "", err
	}
	return parsed.text, nil
}

func parseAccelerator(input string) (parsedHotkey, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return parsedHotkey{}, nil
	}
	parts := strings.Split(raw, "+")
	if len(parts) < 2 {
		return parsedHotkey{}, fmt.Errorf("快捷键至少需要包含 Ctrl、Alt、Shift 或 Win 之一，并带一个按键")
	}

	var modifiers uint32
	keyToken := ""
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			return parsedHotkey{}, fmt.Errorf("快捷键格式无效：%s", input)
		}
		switch strings.ToLower(token) {
		case "ctrl", "control":
			modifiers |= platform.HotkeyModCtrl
			continue
		case "alt":
			modifiers |= platform.HotkeyModAlt
			continue
		case "shift":
			modifiers |= platform.HotkeyModShift
			continue
		case "win", "windows", "meta":
			modifiers |= platform.HotkeyModWin
			continue
		}
		if keyToken != "" {
			return parsedHotkey{}, fmt.Errorf("快捷键只能包含一个主键：%s", input)
		}
		keyToken = token
	}
	if keyToken == "" {
		return parsedHotkey{}, fmt.Errorf("快捷键缺少主键：%s", input)
	}
	keyDef, ok := hotkeyKeyDefinitions[strings.ToUpper(keyToken)]
	if !ok {
		if def, found := hotkeyKeyDefinitions[keyToken]; found {
			keyDef, ok = def, true
		}
	}
	if !ok {
		return parsedHotkey{}, fmt.Errorf("不支持的按键：%s", keyToken)
	}
	if modifiers == 0 {
		return parsedHotkey{}, fmt.Errorf("快捷键至少需要包含 Ctrl、Alt、Shift 或 Win 之一")
	}

	modifierParts := make([]string, 0, 4)
	if modifiers&platform.HotkeyModCtrl != 0 {
		modifierParts = append(modifierParts, "Ctrl")
	}
	if modifiers&platform.HotkeyModAlt != 0 {
		modifierParts = append(modifierParts, "Alt")
	}
	if modifiers&platform.HotkeyModShift != 0 {
		modifierParts = append(modifierParts, "Shift")
	}
	if modifiers&platform.HotkeyModWin != 0 {
		modifierParts = append(modifierParts, "Win")
	}
	modifierParts = append(modifierParts, keyDef.display)
	return parsedHotkey{
		modifiers:  modifiers,
		virtualKey: keyDef.virtualKey,
		text:       strings.Join(modifierParts, "+"),
	}, nil
}

type hotkeyKeyDefinition struct {
	display    string
	virtualKey uint32
}

var hotkeyKeyDefinitions = buildHotkeyKeyDefinitions()

func buildHotkeyKeyDefinitions() map[string]hotkeyKeyDefinition {
	defs := make(map[string]hotkeyKeyDefinition, 80)
	add := func(tokens []string, display string, virtualKey uint32) {
		def := hotkeyKeyDefinition{display: display, virtualKey: virtualKey}
		for _, token := range tokens {
			defs[strings.ToUpper(token)] = def
		}
		defs[strings.ToUpper(display)] = def
	}
	for ch := 'A'; ch <= 'Z'; ch++ {
		add([]string{string(ch)}, string(ch), uint32(ch))
	}
	for digit := '0'; digit <= '9'; digit++ {
		add([]string{string(digit)}, string(digit), uint32(digit))
	}
	for i := 1; i <= 12; i++ {
		add([]string{fmt.Sprintf("F%d", i)}, fmt.Sprintf("F%d", i), uint32(0x70+i-1))
	}
	add([]string{"Space"}, "Space", 0x20)
	add([]string{"Enter", "Return"}, "Enter", 0x0D)
	add([]string{"Tab"}, "Tab", 0x09)
	add([]string{"Esc", "Escape"}, "Esc", 0x1B)
	add([]string{"Backspace"}, "Backspace", 0x08)
	add([]string{"Delete", "Del"}, "Delete", 0x2E)
	add([]string{"Insert"}, "Insert", 0x2D)
	add([]string{"Home"}, "Home", 0x24)
	add([]string{"End"}, "End", 0x23)
	add([]string{"PageUp"}, "PageUp", 0x21)
	add([]string{"PageDown"}, "PageDown", 0x22)
	add([]string{"Up"}, "Up", 0x26)
	add([]string{"Down"}, "Down", 0x28)
	add([]string{"Left"}, "Left", 0x25)
	add([]string{"Right"}, "Right", 0x27)
	add([]string{"Comma", ","}, ",", 0xBC)
	add([]string{"Period", "."}, ".", 0xBE)
	add([]string{"Slash", "/"}, "/", 0xBF)
	add([]string{"Semicolon", ";"}, ";", 0xBA)
	add([]string{"Quote", "'"}, "'", 0xDE)
	add([]string{"BracketLeft", "["}, "[", 0xDB)
	add([]string{"BracketRight", "]"}, "]", 0xDD)
	add([]string{"Backslash", "\\"}, "\\", 0xDC)
	add([]string{"Minus", "-"}, "-", 0xBD)
	add([]string{"Equal", "="}, "=", 0xBB)
	add([]string{"Backquote", "`"}, "`", 0xC0)
	return defs
}
