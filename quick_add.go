package main

import (
	"strings"
	"unicode"

	"wordling/internal/logging"
	"wordling/internal/platform"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// QuickAddPayload 是桌宠窗口打开快速添加卡片时收到的数据。
type QuickAddPayload struct {
	Word string `json:"word"`
}

// quickAddFromClipboard 读取剪贴板文本并尝试打开快速添加卡片。
// 参数：无。
// 返回：无；设置窗口模式、正在复习或读取失败时会通过桌宠气泡提示。
func (a *App) quickAddFromClipboard() {
	if a.settingsOnly || a.store == nil {
		return
	}
	if a.currentCard() != nil {
		a.emitPetNotice("先完成当前复习再添加单词")
		return
	}
	if a.ctx == nil {
		return
	}
	text, err := runtime.ClipboardGetText(a.ctx)
	if err != nil {
		logging.Warnf("读取剪贴板失败: %v", err)
		a.emitPetNotice("读取剪贴板失败，请先复制一个单词")
		return
	}
	a.startQuickAdd(text)
}

// startQuickAdd 打开桌宠窗口里的快速添加卡片，并在需要时让桌宠滑出。
// 参数 raw 为调用方提供的原始单词文本。
// 返回：成功打开时为 true；无可用单词、正在复习或数据库未就绪时返回 false。
func (a *App) startQuickAdd(raw string) bool {
	if a.settingsOnly || a.store == nil {
		return false
	}
	word := normalizeClipboardWord(raw)
	if word == "" {
		a.emitPetNotice("剪贴板里没有可添加的单词")
		return false
	}
	a.mu.Lock()
	if a.session != nil {
		a.mu.Unlock()
		a.emitPetNotice("先完成当前复习再添加单词")
		return false
	}
	a.quickAddOpen = true
	a.mu.Unlock()

	if hwnd := a.petWindowHandle(); hwnd != 0 {
		platform.ShowPetForQuiz(hwnd)
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "quickadd:show", QuickAddPayload{Word: word})
	}
	logging.Infof("打开快速添加卡片: %s", word)
	return true
}

// QuickAddDismissed 在快速添加卡片关闭后清除进行中状态，并在没有复习卡片时收起桌宠。
// 参数：无。
// 返回：无。
func (a *App) QuickAddDismissed() {
	a.mu.Lock()
	a.quickAddOpen = false
	a.mu.Unlock()
	if a.currentCard() != nil {
		return
	}
	if hwnd := a.petWindowHandle(); hwnd != 0 {
		platform.HidePetAfterQuiz(hwnd)
	}
}

// isQuickAddOpen 判断快速添加卡片是否正在显示。
// 参数：无。
// 返回：正在显示时为 true。
func (a *App) isQuickAddOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.quickAddOpen
}

// emitPetNotice 通过前端事件让桌宠显示一条提示气泡。
// 参数 text 为气泡文案。
// 返回：无；前端上下文尚未就绪时不发送。
func (a *App) emitPetNotice(text string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "pet:notice", text)
	}
}

// normalizeClipboardWord 清理剪贴板里常见的空白、引号和句末标点。
// 网页里双击或拖选单词时经常把旁边的标点一起复制进来，这里只清理首尾，不改单词内部。
func normalizeClipboardWord(raw string) string {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "\ufeff")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, "\"'“”‘’`.,;:!?，。；：！？()[]{}<>（）【】《》")
	s = strings.TrimSpace(s)
	if s == "" || strings.IndexFunc(s, unicode.IsLetter) < 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 80 {
		s = strings.TrimSpace(string(runes[:80]))
	}
	return s
}
