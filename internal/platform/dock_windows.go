//go:build windows

package platform

import (
	"math"
	"time"
	"unsafe"
)

// ==================== 桌宠屏幕边缘吸附 ====================
//
// 状态机：
//   - snapEdge == edgeNone：桌宠自由停留在桌面某处，完整显示；
//   - snapEdge != edgeNone && snapHidden：吸附在对应屏幕边缘，只露出一小条身体；
//   - snapEdge != edgeNone && !snapHidden：完整显示（左键点击露出条展开，或正在测验）。
//
// 拖动结束后若桌宠靠近某条工作区边缘，会自动吸附到最近的边并完整显示；
// 之后只有左键点击露出的身体才会用平滑动画从边缘滑出；鼠标离开后缓缓缩回。
// 所有位置计算都基于“宠物本体”的矩形，而不是 320x400 的透明窗口矩形，
// 所以宠物滑出后会紧贴屏幕边缘，不会被窗口的透明留白顶到桌面中间。

var (
	snapEdge            int
	snapHidden          bool
	holdVisible         bool // 弹测验卡期间保持完整显示，不因鼠标离开而缩回
	hoverHoldRect       Rect
	hoverHoldValid      bool
	hoverOutTicks       int
	animGen             uint64 // 窗口移动动画的代号；递增即可取消旧动画
	doNotDisturbEnabled bool
	dndConcealed        bool
	dndRestoreX         int32
	dndRestoreY         int32
	dndRestoreValid     bool
)

const (
	dndConcealX = -20000
	dndConcealY = -20000
)

// SetDoNotDisturb 开启或关闭勿扰模式。开启时完全隐藏空闲桌宠；卡片还在显示时等卡片结束后再隐藏，
// 关闭时恢复到隐藏前的位置。
// 参数 hwnd 为桌宠窗口句柄，enabled 为 true 表示开启勿扰模式。
// 返回：无。
func SetDoNotDisturb(hwnd uintptr, enabled bool) {
	hitMu.Lock()
	doNotDisturbEnabled = enabled
	if enabled {
		hoverHoldValid = false
		hoverOutTicks = 0
	}
	hold := holdVisible
	concealed := dndConcealed
	hitMu.Unlock()
	if hwnd == 0 {
		return
	}
	if enabled {
		if !hold {
			concealPetForDND(hwnd)
		}
		return
	}
	if concealed {
		restorePetFromDND(hwnd)
	}
}

func petAtDNDConcealSpot(hwnd uintptr) bool {
	wr := GetWindowBounds(hwnd)
	return wr.Left == dndConcealX && wr.Top == dndConcealY
}

// concealPetForDND 记住桌宠当前窗口位置并把它移到屏幕外，保证完全不露出。
func concealPetForDND(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	wr := GetWindowBounds(hwnd)
	if wr.Left == dndConcealX && wr.Top == dndConcealY {
		hitMu.Lock()
		dndConcealed = true
		hitMu.Unlock()
		return
	}
	hitMu.Lock()
	dndRestoreX = wr.Left
	dndRestoreY = wr.Top
	dndRestoreValid = true
	dndConcealed = true
	hitMu.Unlock()
	cancelWindowAnimation()
	MoveWindowToPosition(hwnd, dndConcealX, dndConcealY)
	logInfof("勿扰模式：桌宠已完全隐藏: x=%d y=%d", dndConcealX, dndConcealY)
}

// restorePetFromDND 把因勿扰模式隐藏的桌宠恢复到隐藏前的位置；没有保存位置时回退到默认停靠。
func restorePetFromDND(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	hitMu.Lock()
	concealed := dndConcealed
	x, y, valid := dndRestoreX, dndRestoreY, dndRestoreValid
	dndConcealed = false
	dndRestoreValid = false
	hitMu.Unlock()
	if !concealed {
		return
	}
	cancelWindowAnimation()
	if !valid {
		DockPetToRightEdge(hwnd)
		return
	}
	MoveWindowToPosition(hwnd, x, y)
	logInfof("勿扰模式：桌宠恢复显示: x=%d y=%d", x, y)
}

// startWindowAnimation 用 easeOutCubic 缓动把窗口移动到目标位置。
// 每次调用递增 animGen 取消之前的动画；新动画总是从窗口当前位置开始。
func startWindowAnimation(hwnd uintptr, targetX, targetY int32, durationMs int) {
	if hwnd == 0 {
		return
	}
	wr := GetWindowBounds(hwnd)
	startX, startY := wr.Left, wr.Top
	if startX == targetX && startY == targetY {
		// 即使位置相同也递增代号，取消可能还在运行的旧动画。
		hitMu.Lock()
		animGen++
		hitMu.Unlock()
		return
	}
	hitMu.Lock()
	animGen++
	gen := animGen
	hitMu.Unlock()

	frames := durationMs / animFrameMs
	if frames < 1 {
		frames = 1
	}
	go func() {
		ticker := time.NewTicker(animFrameMs * time.Millisecond)
		defer ticker.Stop()
		for i := 1; i <= frames; i++ {
			<-ticker.C
			hitMu.Lock()
			stale := animGen != gen
			hitMu.Unlock()
			if stale {
				return
			}
			t := float64(i) / float64(frames)
			eased := 1 - math.Pow(1-t, 3) // easeOutCubic：先快后慢，滑出更自然
			x := startX + int32(float64(targetX-startX)*eased)
			y := startY + int32(float64(targetY-startY)*eased)
			MoveWindowToPosition(hwnd, x, y)
		}
		hitMu.Lock()
		ok := animGen == gen
		hitMu.Unlock()
		if ok {
			MoveWindowToPosition(hwnd, targetX, targetY)
		}
	}()
}

// cancelWindowAnimation 取消正在进行的窗口移动动画（例如用户开始拖动时）。
func cancelWindowAnimation() {
	hitMu.Lock()
	animGen++
	hitMu.Unlock()
}

// DockPetToRightEdge 启动时的默认停靠：直接放到右下角并缩到右边缘，露出约 28 DIP。
func DockPetToRightEdge(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	work, ok := monitorWorkArea(hwnd)
	if !ok {
		return false
	}
	wr := GetWindowBounds(hwnd)
	winW := wr.Right - wr.Left
	winH := wr.Bottom - wr.Top
	if winW <= 0 || winH <= 0 {
		return false
	}
	pr, scale := effectivePetRect(hwnd, winW)
	margin := int32(float64(dockMarginDip) * scale)

	// 用一个“右下角完整显示”的虚拟窗口矩形来计算隐藏位置，启动时不需要播放动画。
	virtual := Rect{Left: work.Right - winW - margin, Top: work.Bottom - winH - margin, Right: work.Right - margin, Bottom: work.Bottom - margin}
	x, y, ok := hiddenTarget(edgeRight, virtual, work, pr, scale)
	if !ok {
		return false
	}
	cancelWindowAnimation()
	MoveWindowToPosition(hwnd, x, y)
	hitMu.Lock()
	snapEdge = edgeRight
	snapHidden = true
	holdVisible = false
	hoverHoldValid = false
	hoverOutTicks = 0
	dndConcealed = false
	dndRestoreValid = false
	hitMu.Unlock()
	logInfof("桌宠已停靠右边缘: x=%d y=%d", x, y)
	return true
}

// snapAfterDrag 在用户松开拖动时调用：离哪条工作区边缘最近且足够近，就吸附到哪条边。
// 吸附后先平滑移到“展开”位置（宠物靠近边缘）；只有鼠标离开后才会缩回边缘。
func snapAfterDrag(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	work, ok := monitorWorkArea(hwnd)
	if !ok {
		return false
	}
	prs, ok := petRectScreen(hwnd)
	if !ok {
		return false
	}
	scale := GetDPIScale(hwnd)
	if scale <= 0 {
		scale = 1
	}
	threshold := int32(float64(snapDistanceDip) * scale)

	candidates := []struct {
		edge int
		dist int32
	}{
		{edgeLeft, prs.Left - work.Left},
		{edgeRight, work.Right - prs.Right},
		{edgeTop, prs.Top - work.Top},
		{edgeBottom, work.Bottom - prs.Bottom},
	}
	bestEdge := edgeNone
	bestDist := threshold + 1
	for _, c := range candidates {
		if c.dist <= threshold && c.dist < bestDist {
			bestDist = c.dist
			bestEdge = c.edge
		}
	}

	if bestEdge == edgeNone {
		hitMu.Lock()
		snapEdge = edgeNone
		snapHidden = false
		holdVisible = false
		hoverHoldValid = false
		hoverOutTicks = 0
		hitMu.Unlock()
		logInfof("拖动结束：未靠近屏幕边缘，桌宠保持自由显示")
		return false
	}

	hitMu.Lock()
	snapEdge = bestEdge
	snapHidden = false
	holdVisible = false
	hoverOutTicks = 0
	hitMu.Unlock()
	logInfof("拖动结束：靠近%s边缘（距离 %.0f DIP），吸附到边缘", edgeName(bestEdge), float64(bestDist)/scale)
	return snapToHoverShown(hwnd)
}

// snapToHoverShown 把当前吸附的宠物平滑移动到“展开”的位置（宠物本体贴近边缘）。
func snapToHoverShown(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	hitMu.Lock()
	edge := snapEdge
	hitMu.Unlock()
	if edge == edgeNone {
		return false
	}
	work, ok := monitorWorkArea(hwnd)
	if !ok {
		return false
	}
	wr := GetWindowBounds(hwnd)
	pr, scale := effectivePetRect(hwnd, wr.Right-wr.Left)
	tx, ty, ok := hoverShownTarget(edge, wr, work, pr, scale)
	if !ok {
		return false
	}
	hr, hrOK := computeHoverHoldRect(tx, ty, pr, edge, work, scale)
	hitMu.Lock()
	snapHidden = false
	hoverHoldRect = hr
	hoverHoldValid = hrOK
	hoverOutTicks = 0
	hitMu.Unlock()
	startWindowAnimation(hwnd, tx, ty, snapAnimMs)
	logInfof("桌宠吸附到%s边缘的展开位置: x=%d y=%d", edgeName(edge), tx, ty)
	return true
}

// retractSnapEdge 把当前吸附的桌宠用动画缩回屏幕边缘，只露出一小条。
func retractSnapEdge(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	hitMu.Lock()
	edge := snapEdge
	hitMu.Unlock()
	if edge == edgeNone {
		return false
	}
	work, ok := monitorWorkArea(hwnd)
	if !ok {
		return false
	}
	wr := GetWindowBounds(hwnd)
	pr, scale := effectivePetRect(hwnd, wr.Right-wr.Left)
	tx, ty, ok := hiddenTarget(edge, wr, work, pr, scale)
	if !ok {
		return false
	}
	hitMu.Lock()
	snapHidden = true
	hoverHoldValid = false
	hoverOutTicks = 0
	hitMu.Unlock()
	startWindowAnimation(hwnd, tx, ty, retractAnimMs)
	logInfof("桌宠开始缩回%s边缘: x=%d y=%d", edgeName(edge), tx, ty)
	return true
}

// clearSnapForDrag 在开始拖动的瞬间取消动画并清除吸附状态。
func clearSnapForDrag() {
	cancelWindowAnimation()
	hitMu.Lock()
	snapEdge = edgeNone
	snapHidden = false
	holdVisible = false
	hoverHoldValid = false
	hoverHoldRect = Rect{}
	hoverOutTicks = 0
	hitMu.Unlock()
}

// revealSnapEdge 把缩在屏幕边缘的桌宠用动画完整滑出（宠物本体贴近边缘），由左键点击触发。
func revealSnapEdge(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	hitMu.Lock()
	edge := snapEdge
	hidden := snapHidden
	hitMu.Unlock()
	if edge == edgeNone || !hidden {
		return false
	}
	work, ok := monitorWorkArea(hwnd)
	if !ok {
		return false
	}
	wr := GetWindowBounds(hwnd)
	pr, scale := effectivePetRect(hwnd, wr.Right-wr.Left)
	tx, ty, ok := hoverShownTarget(edge, wr, work, pr, scale)
	if !ok {
		return false
	}
	hr, hrOK := computeHoverHoldRect(tx, ty, pr, edge, work, scale)
	hitMu.Lock()
	snapHidden = false
	hoverHoldRect = hr
	hoverHoldValid = hrOK
	hoverOutTicks = 0
	hitMu.Unlock()
	startWindowAnimation(hwnd, tx, ty, revealAnimMs)
	logInfof("桌宠从%s边缘滑出: x=%d y=%d", edgeName(edge), tx, ty)
	return true
}

// updateSnapAutoHide 在每次交互轮询（约 16ms）里调用：
// 只负责“完整显示且不是测验保持时，鼠标离开约 0.3 秒后缓缓缩回”。
// 缩在边缘时不会因鼠标移上去而自动滑出，必须由左键点击触发 revealSnapEdge。
func updateSnapAutoHide(hwnd uintptr, cp point, dragging bool) {
	if hwnd == 0 || dragging {
		return
	}
	hitMu.Lock()
	edge := snapEdge
	hidden := snapHidden
	hold := holdVisible
	concealed := dndConcealed
	valid := hoverHoldValid
	hr := hoverHoldRect
	hitMu.Unlock()
	if concealed || edge == edgeNone {
		return
	}
	if !hidden && hold {
		hitMu.Lock()
		hoverOutTicks = 0
		hitMu.Unlock()
		return
	}
	if hidden {
		return
	}
	if valid && pointInRect(cp, hr) {
		hitMu.Lock()
		hoverOutTicks = 0
		hitMu.Unlock()
		return
	}
	hitMu.Lock()
	n := hoverOutTicks + 1
	hoverOutTicks = n
	hitMu.Unlock()
	if n >= hoverHideTicks {
		retractSnapEdge(hwnd)
	}
}

// ShowPetForQuiz 在需要展示卡片时调用：从勿扰隐藏中恢复桌宠，吸附在边缘时滑到卡片位置，
// 并保持到 HidePetAfterQuiz（卡片结束）为止。
func ShowPetForQuiz(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	hitMu.Lock()
	concealed := dndConcealed
	hitMu.Unlock()
	if concealed {
		restorePetFromDND(hwnd)
	}
	hitMu.Lock()
	edge := snapEdge
	hitMu.Unlock()
	if edge == edgeNone {
		hitMu.Lock()
		holdVisible = true
		hitMu.Unlock()
		return false
	}
	work, ok := monitorWorkArea(hwnd)
	if !ok {
		return false
	}
	wr := GetWindowBounds(hwnd)
	pr, scale := effectivePetRect(hwnd, wr.Right-wr.Left)
	tx, ty, ok := quizShownTarget(edge, wr, work, scale)
	if !ok {
		return false
	}
	hr, hrOK := computeHoverHoldRect(tx, ty, pr, edge, work, scale)
	hitMu.Lock()
	holdVisible = true
	snapHidden = false
	hoverHoldRect = hr
	hoverHoldValid = hrOK
	hoverOutTicks = 0
	hitMu.Unlock()
	startWindowAnimation(hwnd, tx, ty, revealAnimMs)
	logInfof("桌宠滑到测验位置: x=%d y=%d", tx, ty)
	return true
}

// HidePetAfterQuiz 在卡片结束或关闭后调用：解除卡片保持；勿扰模式下完全隐藏桌宠；
// 否则桌宠吸附在边缘且鼠标不在其悬停区域时用动画缩回，否则交给 updateSnapAutoHide 在鼠标离开后收起。
// 参数 hwnd 为桌宠窗口句柄。
// 返回：桌宠被收起或完全隐藏时为 true，否则为 false。
func HidePetAfterQuiz(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	hitMu.Lock()
	holdVisible = false
	edge := snapEdge
	hidden := snapHidden
	valid := hoverHoldValid
	hr := hoverHoldRect
	dnd := doNotDisturbEnabled
	concealed := dndConcealed
	hitMu.Unlock()
	if dnd {
		if concealed && petAtDNDConcealSpot(hwnd) {
			return true
		}
		if edge != edgeNone {
			if work, ok := monitorWorkArea(hwnd); ok {
				wr := GetWindowBounds(hwnd)
				pr, scale := effectivePetRect(hwnd, wr.Right-wr.Left)
				if tx, ty, ok := hiddenTarget(edge, wr, work, pr, scale); ok {
					cancelWindowAnimation()
					MoveWindowToPosition(hwnd, tx, ty)
					hitMu.Lock()
					snapHidden = true
					hoverHoldValid = false
					hoverOutTicks = 0
					hitMu.Unlock()
				}
			}
		}
		concealPetForDND(hwnd)
		return true
	}
	if edge == edgeNone || hidden {
		return false
	}
	if valid {
		var cp point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&cp)))
		if pointInRect(cp, hr) {
			return false // 鼠标仍悬停在桌宠上或边缘附近，等轮询判定离开后再缩回
		}
	}
	return retractSnapEdge(hwnd)
}
