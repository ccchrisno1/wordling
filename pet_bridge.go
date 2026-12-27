package main

import (
	"math"
	"time"

	"wordling/internal/logging"
	"wordling/internal/platform"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// 本文件是 petManager 与 Wails/前端之间的桥：卡片窗口跟随、桌宠交互回调、App 绑定方法。

// ---------------------------------------------------------------- 卡片窗口（跟随桌宠）

func (m *petManager) showCard(kind string) {
	m.mu.Lock()
	m.cardVisible = true
	m.cardKind = kind
	hwnd := m.hwnd
	activated := m.activated
	m.mu.Unlock()
	if hwnd != 0 && activated {
		platform.ShowPetForQuiz(hwnd)
	}
	if cardHwnd := platform.MainWindowHandle(); cardHwnd != 0 {
		go platform.ActivateWindow(cardHwnd)
	}
}

func (m *petManager) hideCard() {
	m.mu.Lock()
	m.cardVisible = false
	m.cardKind = ""
	hwnd := m.hwnd
	activated := m.activated
	m.mu.Unlock()
	if hwnd != 0 && activated {
		platform.HidePetAfterQuiz(hwnd)
	}
}

func (m *petManager) onPetMenuRequested() {
	cardHwnd := platform.MainWindowHandle()
	if cardHwnd == 0 {
		return
	}
	cmd := platform.ShowPetContextMenu(cardHwnd)
	logging.Infof("桌宠右键菜单选择: %d", cmd)
	m.app.handlePetMenuCommand(cmd)
}

func (m *petManager) onPetDragStart() {
	m.mu.Lock()
	if m.baseState != "drag" {
		m.dragPrev = m.baseState
		m.baseState = "drag"
	}
	conn := m.conn
	m.mu.Unlock()
	if conn != nil {
		m.sendTo(conn, "state.base", map[string]any{"state": "drag"})
	}
}

func (m *petManager) onPetDragEnd() {
	m.mu.Lock()
	prev := m.dragPrev
	if prev == "" || prev == "drag" {
		prev = "idle"
	}
	m.dragPrev = ""
	m.baseState = prev
	conn := m.conn
	m.mu.Unlock()
	if conn != nil {
		m.sendTo(conn, "state.base", map[string]any{"state": prev})
	}
}

// runOverlayLoop 每 16ms 把 Wails 卡片窗口放到桌宠身体正上方：
// 水平以身体中心对齐、底部贴在身体顶部上方一点，并始终压在置顶的桌宠窗口之上。
// 桌宠缩在屏幕边缘时把卡片窗口移到屏幕外；没有卡片时整扇窗口鼠标穿透，
// 只有卡片/对话显示期间才恢复可交互，避免透明留白挡住桌面操作。
func (m *petManager) runOverlayLoop() {
	defer close(m.overlayDone)
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	const offscreen = -20000
	cardHwnd := platform.MainWindowHandle()
	if cardHwnd == 0 {
		for i := 0; i < 50 && cardHwnd == 0; i++ {
			time.Sleep(100 * time.Millisecond)
			cardHwnd = platform.MainWindowHandle()
		}
	}
	if cardHwnd == 0 {
		logging.Warnf("卡片窗口句柄不可用，跳过窗口跟随")
		return
	}
	platform.MoveWindowToPosition(cardHwnd, offscreen, offscreen)
	platform.SetWindowPassThrough(cardHwnd, true)
	ticks := 0

	for {
		select {
		case <-m.overlayStop:
			return
		case <-ticker.C:
		}
		ticks++
		if ticks%30 == 0 {
			m.refreshWindowHandle()
		}
		m.mu.Lock()
		hwnd := m.hwnd
		activated := m.activated
		cardVisible := m.cardVisible
		stopping := m.stopping
		m.mu.Unlock()
		if stopping {
			return
		}
		if hwnd == 0 || !activated || (platform.IsPetSnapHidden() && !cardVisible) {
			platform.SetWindowPassThrough(cardHwnd, true)
			platform.MoveWindowToPosition(cardHwnd, offscreen, offscreen)
			continue
		}
		platform.SetWindowPassThrough(cardHwnd, !cardVisible)
		body, ok := platform.PetBodyRectScreen(hwnd)
		if !ok {
			continue
		}
		cardRect := platform.GetWindowBounds(cardHwnd)
		cw := cardRect.Right - cardRect.Left
		ch := cardRect.Bottom - cardRect.Top
		if cw <= 0 || ch <= 0 {
			continue
		}
		dpi := platform.GetDPIScale(cardHwnd)
		if dpi <= 0 {
			dpi = 1
		}
		gap := int32(math.Round(2 * dpi))
		x := body.Left + (body.Right-body.Left)/2 - cw/2
		y := body.Top - gap - ch
		if work, ok := platform.WorkAreaForWindow(hwnd); ok {
			margin := int32(math.Round(6 * dpi))
			if x < work.Left+margin {
				x = work.Left + margin
			}
			if x+cw > work.Right-margin {
				x = work.Right - margin - cw
			}
			if y < work.Top+margin {
				y = work.Top + margin
			}
		}
		platform.SetWindowTopmostAt(cardHwnd, x, y)
	}
}

// ---------------------------------------------------------------- App 绑定方法

// SetPetState 桌宠前端上报业务状态（idle/excited/review/happy/sad 等）。
func (a *App) SetPetState(state string) {
	if a.pet != nil {
		a.pet.setBase(state)
	}
}

// ShowPetCard 前端显示卡片（quiz/quickadd/chat）时调用：桌宠滑入工作区，卡片窗口显示在桌宠上方。
func (a *App) ShowPetCard(kind string) {
	if a.pet != nil {
		a.pet.showCard(kind)
	}
}

// HidePetCard 前端隐藏所有卡片后调用。
func (a *App) HidePetCard() {
	if a.pet != nil {
		a.pet.hideCard()
	}
}

// ChatSend 对话：把用户输入交给本地提示词动作生成器，宠物播放对应动作并返回回复文本。
func (a *App) ChatSend(text string) PetChatReply {
	if a.pet == nil {
		return PetChatReply{Reply: "团子还没准备好…"}
	}
	return a.pet.chatSend(text)
}

// onPetTapped 桌宠被左键点击时触发（由 platform 的轮询回调）。
func (a *App) onPetTapped() {
	if a.ctx != nil && !a.settingsOnly {
		runtime.EventsEmit(a.ctx, "pet:tapped")
	}
}

// openChatDialog 打开对话面板（右键菜单/托盘菜单“对话”）。
func (a *App) openChatDialog() {
	if a.settingsOnly || a.ctx == nil {
		return
	}
	if a.currentCard() != nil || a.isQuickAddOpen() {
		a.emitPetNotice("先完成当前复习再对话~")
		return
	}
	runtime.EventsEmit(a.ctx, "chat:open")
}

// petWindowHandle 返回当前桌宠窗口句柄；未就绪或设置子进程时返回 0。
func (a *App) petWindowHandle() uintptr {
	if a.pet == nil {
		return 0
	}
	return a.pet.currentHWND()
}
