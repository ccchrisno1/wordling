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

// showCard 在卡片显示时让吸附的桌宠滑入卡片位置，并激活卡片窗口。
// 参数 kind 为卡片类型（quiz/quickadd/chat）。
// 返回：无。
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

// hideCard 在所有卡片隐藏后解除测验保持，并在桌宠吸附边缘时收起。
// 参数：无。
// 返回：无。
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

// onPetMenuRequested 在弹出的原生菜单中取得用户命令并交给 App 处理。
// 参数：无。
// 返回：无；卡片窗口不可用时直接返回。
func (m *petManager) onPetMenuRequested() {
	cardHwnd := platform.MainWindowHandle()
	if cardHwnd == 0 {
		return
	}
	cmd := platform.ShowPetContextMenu(cardHwnd)
	logging.Infof("桌宠右键菜单选择: %d", cmd)
	m.app.handlePetMenuCommand(cmd)
}

// onPetDragStart 记录拖拽前的基础状态并切换到 drag 状态。
// 参数：无。
// 返回：无。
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

// onPetDragEnd 结束拖拽并恢复拖拽前的基础状态。
// 参数：无。
// 返回：无；没有可恢复状态时回到 idle。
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

// runOverlayLoop 以 16 毫秒节拍让卡片窗口跟随桌宠身体，并控制其鼠标穿透和显示位置。
// 参数：无。
// 返回：无；收到停止信号或桌宠进入停止流程时退出。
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
		if hwnd == 0 || !activated || platform.IsPetDndConcealed() || (platform.IsPetSnapHidden() && !cardVisible) {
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

// SetPetState 将桌宠前端上报的业务状态转发给桌宠。
// 参数 state 为业务状态名（idle/excited/review/happy/sad 等），未知值按 idle 处理。
// 返回：无；桌宠尚未启动时不执行。
func (a *App) SetPetState(state string) {
	if a.pet != nil {
		a.pet.setBase(state)
	}
}

// ShowPetCard 在卡片显示时让桌宠滑入，并让卡片窗口跟随到桌宠上方。
// 参数 kind 为卡片类型（quiz/quickadd/chat）。
// 返回：无。
func (a *App) ShowPetCard(kind string) {
	if a.pet != nil {
		a.pet.showCard(kind)
	}
}

// HidePetCard 在所有卡片隐藏后解除测验保持，并在需要时缩回桌宠。
// 参数：无。
// 返回：无。
func (a *App) HidePetCard() {
	if a.pet != nil {
		a.pet.hideCard()
	}
}

// ChatSend 把用户输入交给本地“提示词 → 动作”生成器，让桌宠播放动作并返回回复。
// 参数 text 为用户输入的对话文本。
// 返回：包含回复、心情、命中意图和动作数的对话结果；桌宠未启动时返回兜底回复。
func (a *App) ChatSend(text string) PetChatReply {
	if a.pet == nil {
		return PetChatReply{Reply: "团子还没准备好…"}
	}
	return a.pet.chatSend(text)
}

// onPetTapped 在桌宠被左键点击时向前端发送 pet:tapped 事件。
// 参数：无。
// 返回：无；前端上下文不存在或设置窗口模式下不发送。
func (a *App) onPetTapped() {
	if a.ctx != nil && !a.settingsOnly {
		runtime.EventsEmit(a.ctx, "pet:tapped")
	}
}

// openChatDialog 响应托盘或右键菜单的“对话”，向前端发送 chat:open 事件。
// 参数：无。
// 返回：无；有复习或快速添加卡片时不会打开，并向桌宠提示原因。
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

// petWindowHandle 返回当前桌宠窗口句柄。
// 参数：无。
// 返回：桌宠窗口句柄；桌宠未启动或未就绪时返回 0。
func (a *App) petWindowHandle() uintptr {
	if a.pet == nil {
		return 0
	}
	return a.pet.currentHWND()
}
