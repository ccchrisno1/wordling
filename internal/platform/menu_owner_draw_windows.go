//go:build windows

package platform

import (
	"syscall"
	"unsafe"
)

const (
	wmDrawItem    = 0x002B
	wmMeasureItem = 0x002C

	miiMFType      = 0x00000100
	mftOwnerDraw   = 0x00000100
	mimBackground  = 0x00000002
	mnsNoCheck     = 0x80000000
	odtMenu        = 1
	odsSelected    = 0x0001
	odsGrayed      = 0x0002
	odsDisabled    = 0x0004
	odsHotlight    = 0x0040
	dtSingleLine   = 0x0020
	dtVCenter      = 0x0004
	dtNoPrefix     = 0x0800
	transparentBk  = 1
	psSolid        = 0
	defaultGuiFont = 17

	menuItemHeight      = 36.0
	menuSeparatorHeight = 12.0
	menuLeftPadding     = 16.0
	menuGutterWidth     = 22.0
	menuRightPadding    = 18.0
	menuMinWidth        = 176.0
	menuFontPointSize   = 10.0
	menuSeparatorInset  = 14.0
)

var (
	gdi32                     = syscall.NewLazyDLL("gdi32.dll")
	procCreateFontIndirectW   = gdi32.NewProc("CreateFontIndirectW")
	procCreateSolidBrush      = gdi32.NewProc("CreateSolidBrush")
	procCreatePen             = gdi32.NewProc("CreatePen")
	procSelectObject          = gdi32.NewProc("SelectObject")
	procDeleteObject          = gdi32.NewProc("DeleteObject")
	procSetBkMode             = gdi32.NewProc("SetBkMode")
	procSetTextColor          = gdi32.NewProc("SetTextColor")
	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	procMoveToEx              = gdi32.NewProc("MoveToEx")
	procLineTo                = gdi32.NewProc("LineTo")
	procGetStockObject        = gdi32.NewProc("GetStockObject")
	procGetDC                 = user32.NewProc("GetDC")
	procReleaseDC             = user32.NewProc("ReleaseDC")
	procFillRect              = user32.NewProc("FillRect")
	procDrawTextW             = user32.NewProc("DrawTextW")
	procSetMenuInfo           = user32.NewProc("SetMenuInfo")
	procSetMenuItemInfoW      = user32.NewProc("SetMenuItemInfoW")
)

type logFontW struct {
	Height         int32
	Width          int32
	Escapement     int32
	Orientation    int32
	Weight         int32
	Italic         uint8
	Underline      uint8
	StrikeOut      uint8
	CharSet        uint8
	OutPrecision   uint8
	ClipPrecision  uint8
	Quality        uint8
	PitchAndFamily uint8
	FaceName       [32]uint16
}

type menuInfoW struct {
	Size            uint32
	Mask            uint32
	Style           uint32
	MaxHeight       uint32
	BackgroundBrush uintptr
	ContextHelpID   uint32
	MenuData        uintptr
}

type menuItemInfoW struct {
	Size            uint32
	Mask            uint32
	Type            uint32
	State           uint32
	ID              uint32
	SubMenu         uintptr
	CheckedBitmap   uintptr
	UncheckedBitmap uintptr
	ItemData        uintptr
	TypeData        uintptr
	TypeDataCount   uint32
	ItemBitmap      uintptr
}

type measureItemStruct struct {
	ControlType uint32
	ControlID   uint32
	ItemID      uint32
	ItemWidth   uint32
	ItemHeight  uint32
	ItemData    uintptr
}

type drawItemStruct struct {
	ControlType uint32
	ControlID   uint32
	ItemID      uint32
	ItemAction  uint32
	ItemState   uint32
	ItemHandle  uintptr
	Device      uintptr
	ItemRect    Rect
	ItemData    uintptr
}

type gdiSize struct {
	X int32
	Y int32
}

type petMenuVisual struct {
	items           []petMenuItem
	colors          petMenuColors
	scale           float64
	font            uintptr
	fontOwned       bool
	backgroundBrush uintptr
	selectedBrush   uintptr
	accentBrush     uintptr
	separatorBrush  uintptr
}

var activePetMenuVisual *petMenuVisual

func newPetMenuVisual(hwnd uintptr, items []petMenuItem) *petMenuVisual {
	scale := GetDPIScale(hwnd)
	if scale <= 0 {
		scale = 1
	}
	colors := currentPetMenuColors()
	visual := &petMenuVisual{items: items, colors: colors, scale: scale}
	visual.backgroundBrush = newMenuBrush(colors.Background)
	visual.selectedBrush = newMenuBrush(colors.SelectedBackground)
	visual.accentBrush = newMenuBrush(colors.SelectedText)
	visual.separatorBrush = newMenuBrush(colors.Separator)
	if visual.backgroundBrush == 0 || visual.selectedBrush == 0 || visual.accentBrush == 0 || visual.separatorBrush == 0 {
		visual.close()
		return nil
	}

	fontHeight := -int32(menuFontPointSize*96*scale/72 + 0.5)
	lf := logFontW{
		Height:         fontHeight,
		Weight:         500,
		CharSet:        1,  // DEFAULT_CHARSET
		Quality:        5,  // CLEARTYPE_QUALITY
		PitchAndFamily: 34, // FF_SWISS | VARIABLE_PITCH
	}
	face, _ := syscall.UTF16FromString("Microsoft YaHei UI")
	copy(lf.FaceName[:len(lf.FaceName)-1], face)
	font, _, _ := procCreateFontIndirectW.Call(uintptr(unsafe.Pointer(&lf)))
	if font != 0 {
		visual.font = font
		visual.fontOwned = true
	} else {
		stock, _, _ := procGetStockObject.Call(defaultGuiFont)
		visual.font = stock
	}
	return visual
}

func newMenuBrush(color menuColorRef) uintptr {
	brush, _, _ := procCreateSolidBrush.Call(uintptr(color))
	return brush
}

func (v *petMenuVisual) close() {
	for _, handle := range []uintptr{v.backgroundBrush, v.selectedBrush, v.accentBrush, v.separatorBrush} {
		if handle != 0 {
			procDeleteObject.Call(handle)
		}
	}
	if v.fontOwned && v.font != 0 {
		procDeleteObject.Call(v.font)
	}
	v.backgroundBrush, v.selectedBrush, v.accentBrush, v.separatorBrush = 0, 0, 0, 0
	v.font, v.fontOwned = 0, false
}

func (v *petMenuVisual) px(value float64) int32 {
	return int32(value*v.scale + 0.5)
}

func (v *petMenuVisual) itemHeight() int32 {
	return v.px(menuItemHeight)
}

func (v *petMenuVisual) separatorHeight() int32 {
	return v.px(menuSeparatorHeight)
}

func (v *petMenuVisual) itemWidth(hwnd uintptr, text string) int32 {
	textWidth := int32(0)
	if text != "" {
		dc, _, _ := procGetDC.Call(hwnd)
		if dc != 0 {
			old, _, _ := procSelectObject.Call(dc, v.font)
			wide, _ := syscall.UTF16FromString(text)
			var size gdiSize
			procGetTextExtentPoint32W.Call(dc, uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)-1), uintptr(unsafe.Pointer(&size)))
			procSelectObject.Call(dc, old)
			procReleaseDC.Call(hwnd, dc)
			textWidth = size.X
		}
	}
	width := textWidth + v.px(menuLeftPadding+menuGutterWidth+menuRightPadding)
	if minimum := v.px(menuMinWidth); width < minimum {
		width = minimum
	}
	if width < 1 {
		width = 1
	}
	return width
}

func appendPetMenuItems(menu uintptr, items []petMenuItem) bool {
	for index, item := range items {
		flags := item.flags
		id := item.id
		if item.flags&mfSeparator != 0 {
			flags = mfString | mfGrayed
			id = 0
		}
		label, err := syscall.UTF16FromString(item.text)
		if err != nil {
			return false
		}
		var labelPtr uintptr
		if len(label) > 0 {
			labelPtr = uintptr(unsafe.Pointer(&label[0]))
		}
		procAppendMenuW.Call(menu, flags, id, labelPtr)
		info := menuItemInfoW{
			Size: uint32(unsafe.Sizeof(menuItemInfoW{})),
			Mask: miiMFType,
			Type: mftOwnerDraw,
		}
		ok, _, _ := procSetMenuItemInfoW.Call(menu, uintptr(index), 1, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			return false
		}
	}
	return true
}

func setPetMenuBackground(menu uintptr, visual *petMenuVisual) {
	info := menuInfoW{
		Size:            uint32(unsafe.Sizeof(menuInfoW{})),
		Mask:            mimBackground,
		Style:           mnsNoCheck,
		BackgroundBrush: visual.backgroundBrush,
	}
	procSetMenuInfo.Call(menu, uintptr(unsafe.Pointer(&info)))
}

func findPetMenuItem(items []petMenuItem, id uint32) (petMenuItem, bool) {
	if id == 0 {
		for _, item := range items {
			if item.flags&mfSeparator != 0 {
				return item, true
			}
		}
		return petMenuItem{}, false
	}
	for _, item := range items {
		if item.flags&mfSeparator == 0 && item.id == uintptr(id) {
			return item, true
		}
	}
	return petMenuItem{}, false
}

// handlePetMenuOwnerDrawMessage 处理原生托盘/桌宠菜单的自绘测量与绘制消息。
// 参数 hwnd 为菜单宿主窗口，msg 为 WM_MEASUREITEM 或 WM_DRAWITEM，lparam 指向对应的 Win32 结构。
// 返回：已处理时返回 1 和 true；当前没有活动菜单或消息无关时返回 0 和 false，由原窗口过程继续处理。
func handlePetMenuOwnerDrawMessage(hwnd uintptr, msg uint32, lparam unsafe.Pointer) (uintptr, bool) {
	visual := activePetMenuVisual
	if visual == nil || lparam == nil {
		return 0, false
	}
	switch msg {
	case wmMeasureItem:
		info := (*measureItemStruct)(lparam)
		if info.ControlType != odtMenu {
			return 0, false
		}
		item, ok := findPetMenuItem(visual.items, info.ItemID)
		if !ok {
			return 0, false
		}
		if item.flags&mfSeparator != 0 {
			info.ItemWidth = 1
			info.ItemHeight = uint32(visual.separatorHeight())
		} else {
			info.ItemWidth = uint32(visual.itemWidth(hwnd, item.text))
			info.ItemHeight = uint32(visual.itemHeight())
		}
		return 1, true
	case wmDrawItem:
		info := (*drawItemStruct)(lparam)
		if info.ControlType != odtMenu {
			return 0, false
		}
		item, ok := findPetMenuItem(visual.items, info.ItemID)
		if !ok {
			return 0, false
		}
		visual.drawItem(info, item)
		return 1, true
	default:
		return 0, false
	}
}

func (v *petMenuVisual) drawItem(info *drawItemStruct, item petMenuItem) {
	rc := info.ItemRect
	oldFont, _, _ := procSelectObject.Call(info.Device, v.font)
	procSetBkMode.Call(info.Device, transparentBk)
	defer procSelectObject.Call(info.Device, oldFont)

	if item.flags&mfSeparator != 0 {
		procFillRect.Call(info.Device, uintptr(unsafe.Pointer(&rc)), v.backgroundBrush)
		inset := v.px(menuSeparatorInset)
		lineHeight := v.px(1)
		if lineHeight < 1 {
			lineHeight = 1
		}
		lineTop := (rc.Top + rc.Bottom) / 2
		line := Rect{Left: rc.Left + inset, Top: lineTop, Right: rc.Right - inset, Bottom: lineTop + lineHeight}
		procFillRect.Call(info.Device, uintptr(unsafe.Pointer(&line)), v.separatorBrush)
		return
	}

	disabled := info.ItemState&(odsGrayed|odsDisabled) != 0 || item.flags&mfGrayed != 0
	selected := !disabled && info.ItemState&(odsSelected|odsHotlight) != 0
	background := v.backgroundBrush
	textColor := v.colors.Text
	if disabled {
		textColor = v.colors.MutedText
	} else if selected {
		background = v.selectedBrush
		textColor = v.colors.SelectedText
	}
	procFillRect.Call(info.Device, uintptr(unsafe.Pointer(&rc)), background)

	if selected {
		barWidth := v.px(3)
		if barWidth < 1 {
			barWidth = 1
		}
		barInset := v.px(6)
		bar := Rect{Left: rc.Left, Top: rc.Top + barInset, Right: rc.Left + barWidth, Bottom: rc.Bottom - barInset}
		procFillRect.Call(info.Device, uintptr(unsafe.Pointer(&bar)), v.accentBrush)
	}

	left := rc.Left + v.px(menuLeftPadding)
	gutter := v.px(menuGutterWidth)
	if item.flags&mfChecked != 0 {
		checkColor := uintptr(v.colors.SelectedText)
		if disabled {
			checkColor = uintptr(v.colors.MutedText)
		}
		v.drawCheck(info.Device, left, rc, checkColor)
	}
	procSetTextColor.Call(info.Device, uintptr(textColor))
	textRect := Rect{
		Left:   left + gutter,
		Top:    rc.Top,
		Right:  rc.Right - v.px(menuRightPadding),
		Bottom: rc.Bottom,
	}
	wide, _ := syscall.UTF16FromString(item.text)
	procDrawTextW.Call(
		info.Device,
		uintptr(unsafe.Pointer(&wide[0])),
		uintptr(len(wide)-1),
		uintptr(unsafe.Pointer(&textRect)),
		dtSingleLine|dtVCenter|dtNoPrefix,
	)
}

func (v *petMenuVisual) drawCheck(dc uintptr, left int32, rc Rect, color uintptr) {
	penWidth := v.px(2)
	if penWidth < 1 {
		penWidth = 1
	}
	pen, _, _ := procCreatePen.Call(psSolid, uintptr(penWidth), color)
	if pen == 0 {
		return
	}
	old, _, _ := procSelectObject.Call(dc, pen)
	centerY := (rc.Top + rc.Bottom) / 2
	x0 := left + v.px(2)
	x1 := x0 + v.px(5)
	x2 := x0 + v.px(13)
	if x2 > rc.Left+v.px(menuLeftPadding+menuGutterWidth-3) {
		x2 = rc.Left + v.px(menuLeftPadding+menuGutterWidth-3)
	}
	procMoveToEx.Call(dc, uintptr(x0), uintptr(centerY), 0)
	procLineTo.Call(dc, uintptr(x1), uintptr(centerY+v.px(5)))
	procLineTo.Call(dc, uintptr(x2), uintptr(centerY-v.px(5)))
	procSelectObject.Call(dc, old)
	procDeleteObject.Call(pen)
}
