//go:build windows

package desktop

import (
	"runtime"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	colorPanel   = walk.RGB(30, 37, 49)
	colorLine    = walk.RGB(59, 70, 87)
	colorPressed = walk.RGB(30, 190, 133)
	colorHover   = walk.RGB(35, 67, 60)
	colorInk     = walk.RGB(12, 32, 27)

	fillRect          = windows.NewLazySystemDLL("user32.dll").NewProc("FillRect")
	controls          = windows.NewLazySystemDLL("comctl32.dll")
	setSubclass       = controls.NewProc("SetWindowSubclass")
	removeSubclass    = controls.NewProc("RemoveWindowSubclass")
	defSubclass       = controls.NewProc("DefSubclassProc")
	dwmSetAttribute   = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	appearanceWindows = make(map[win.HWND]*windowAppearance)
	appearanceProc    uintptr
)

func init() {
	appearanceProc = windows.NewCallback(appearanceWndProc)
}

const (
	menuDrawType = 1      // ODT_MENU
	hideFocusCue = 0x0200 // ODS_NOFOCUSRECT
)

type windowAppearance struct {
	buttons  map[win.HWND]styledButton
	menu     []trayItem
	menuDPI  int32
	menuFont win.HFONT
	menuBold win.HFONT
}

type styledButton struct {
	button *walk.PushButton
	accent bool
	quiet  bool
}

type trayItem struct {
	text      string
	icon      string
	color     walk.Color
	header    bool
	divider   bool
	triggered func()
}

func darkCaption(hwnd win.HWND) {
	if dwmSetAttribute.Find() != nil {
		return
	}
	dark := uint32(1)
	result, _, _ := dwmSetAttribute.Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	if uint32(result) != 0 {
		dwmSetAttribute.Call(uintptr(hwnd), 19, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	}
	runtime.KeepAlive(&dark)
}

func appearanceFor(hwnd win.HWND) *windowAppearance {
	if appearance := appearanceWindows[hwnd]; appearance != nil {
		return appearance
	}
	if setSubclass.Find() != nil || removeSubclass.Find() != nil || defSubclass.Find() != nil {
		return nil
	}
	ok, _, _ := setSubclass.Call(uintptr(hwnd), appearanceProc, 1, 0)
	if ok == 0 {
		return nil
	}
	appearance := &windowAppearance{buttons: make(map[win.HWND]styledButton)}
	appearanceWindows[hwnd] = appearance
	return appearance
}

func styleButton(button *walk.PushButton, accent, quiet bool) {
	hwnd := button.Handle()
	appearance := appearanceFor(win.GetParent(hwnd))
	if appearance == nil {
		return
	}
	// Walk's default glow paints outside the control over our rounded edges.
	_ = button.GraphicsEffects().Clear()
	appearance.buttons[hwnd] = styledButton{button, accent, quiet}
	style := win.GetWindowLong(hwnd, win.GWL_STYLE)
	win.SetWindowLong(hwnd, win.GWL_STYLE, style&^0x0f|win.BS_OWNERDRAW)
	win.InvalidateRect(hwnd, nil, false)
}

func appearanceWndProc(window, message, wParam, lParam, id, _ uintptr) uintptr {
	hwnd := win.HWND(window)
	appearance := appearanceWindows[hwnd]
	switch uint32(message) {
	case win.WM_MEASUREITEM:
		if appearance != nil && len(appearance.menu) > 0 && wParam == 0 && lParam != 0 {
			item := (*win.MEASUREITEMSTRUCT)(unsafe.Pointer(lParam))
			if item.CtlType == menuDrawType && item.ItemID > 0 && int(item.ItemID) <= len(appearance.menu) {
				entry := appearance.menu[item.ItemID-1]
				height := int32(35)
				if entry.divider {
					height = 10
				}
				item.ItemWidth = uint32(scaled(258, appearance.menuDPI))
				item.ItemHeight = uint32(scaled(height, appearance.menuDPI))
				return 1
			}
		}
	case win.WM_DRAWITEM:
		if appearance != nil && lParam != 0 {
			item := (*win.DRAWITEMSTRUCT)(unsafe.Pointer(lParam))
			if item.CtlType == menuDrawType && item.ItemID > 0 && int(item.ItemID) <= len(appearance.menu) {
				appearance.drawTrayItem(item)
				return 1
			}
			if button, ok := appearance.buttons[item.HwndItem]; ok {
				button.draw(item)
				return 1
			}
		}
	case win.WM_NCDESTROY:
		delete(appearanceWindows, hwnd)
		removeSubclass.Call(window, appearanceProc, id)
	}
	result, _, _ := defSubclass.Call(window, message, wParam, lParam)
	return result
}

func scaled(value, dpi int32) int32 {
	if dpi == 0 {
		return value
	}
	return (value*dpi + 48) / 96
}

func drawShape(dc win.HDC, rect win.RECT, fill walk.Color, radius int32) {
	brush := win.CreateBrushIndirect(&win.LOGBRUSH{LbColor: win.COLORREF(fill)})
	if brush == 0 {
		return
	}
	defer win.DeleteObject(win.HGDIOBJ(brush))
	if radius == 0 {
		fillRect.Call(uintptr(dc), uintptr(unsafe.Pointer(&rect)), uintptr(brush))
		runtime.KeepAlive(&rect)
		return
	}
	previousBrush := win.SelectObject(dc, win.HGDIOBJ(brush))
	previousPen := win.SelectObject(dc, win.GetStockObject(win.NULL_PEN))
	win.RoundRect(dc, rect.Left, rect.Top, rect.Right, rect.Bottom, radius, radius)
	win.SelectObject(dc, previousPen)
	win.SelectObject(dc, previousBrush)
}

func drawText(dc win.HDC, rect win.RECT, font win.HFONT, color walk.Color, text string, align uint32) {
	if font != 0 {
		previous := win.SelectObject(dc, win.HGDIOBJ(font))
		defer win.SelectObject(dc, previous)
	}
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, win.COLORREF(color))
	str, err := windows.UTF16FromString(text)
	if err == nil {
		win.DrawTextEx(dc, &str[0], int32(len(str)-1), &rect, align|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_NOPREFIX|win.DT_END_ELLIPSIS, nil)
	}
}

func (button styledButton) draw(item *win.DRAWITEMSTRUCT) {
	dpi := int32(button.button.DPI())
	dc, rect := item.HDC, item.RcItem
	fill, text := colorPanel, colorText
	if button.accent {
		fill, text = colorOK, colorInk
	}
	if button.quiet {
		fill, text = colorSurface, colorMuted
	}
	if item.ItemState&win.ODS_DISABLED != 0 {
		fill, text = colorPanel, colorMuted
	} else if item.ItemState&win.ODS_SELECTED != 0 {
		fill = colorHover
		if button.accent {
			fill = colorPressed
		}
	}

	drawShape(dc, rect, colorSurface, 0)
	radius := scaled(14, dpi)
	border := colorLine
	thickness := int32(0)
	if !button.accent && !button.quiet {
		thickness = scaled(1, dpi)
	}
	if item.ItemState&win.ODS_FOCUS != 0 && item.ItemState&hideFocusCue == 0 {
		border, thickness = colorOK, scaled(2, dpi)
		if button.accent {
			border = colorHover
		}
	}
	if thickness > 0 {
		drawShape(dc, rect, border, radius)
		rect.Left += thickness
		rect.Top += thickness
		rect.Right -= thickness
		rect.Bottom -= thickness
		radius -= thickness * 2
	}
	drawShape(dc, rect, fill, radius)
	font := win.HFONT(win.SendMessage(button.button.Handle(), win.WM_GETFONT, 0, 0))
	drawText(dc, rect, font, text, button.button.Text(), win.DT_CENTER)
}

func (appearance *windowAppearance) drawTrayItem(item *win.DRAWITEMSTRUCT) {
	entry := appearance.menu[item.ItemID-1]
	dc, rect := item.HDC, item.RcItem
	dpi := appearance.menuDPI
	drawShape(dc, rect, colorPanel, 0)
	rect.Left += scaled(11, dpi)
	rect.Right -= scaled(11, dpi)
	if entry.divider {
		rect.Top += scaled(4, dpi)
		rect.Bottom = rect.Top + scaled(1, dpi)
		drawShape(dc, rect, colorLine, 0)
		return
	}
	if item.ItemState&win.ODS_SELECTED != 0 && entry.triggered != nil {
		highlight := rect
		highlight.Left -= scaled(5, dpi)
		highlight.Right += scaled(5, dpi)
		drawShape(dc, highlight, colorHover, scaled(10, dpi))
	}
	font := appearance.menuFont
	if entry.header {
		font = appearance.menuBold
	}
	if entry.icon != "" {
		glyph := rect
		glyph.Right = glyph.Left + scaled(23, dpi)
		drawText(dc, glyph, font, entry.color, entry.icon, win.DT_CENTER)
		rect.Left += scaled(32, dpi)
	}
	drawText(dc, rect, font, entry.color, entry.text, win.DT_LEFT)
}

func menuFont(dpi, size, weight int32) win.HFONT {
	font := win.LOGFONT{LfHeight: -scaled(size, dpi), LfWeight: weight, LfCharSet: win.DEFAULT_CHARSET}
	copy(font.LfFaceName[:], windows.StringToUTF16("Segoe UI"))
	return win.CreateFontIndirect(&font)
}

func (a *appWindow) showTrayMenu() {
	var point win.POINT
	if !win.GetCursorPos(&point) {
		return
	}
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return
	}

	toggle := "Включить"
	if a.trayRunning {
		toggle = "Выключить"
	}
	if a.panel != nil && !a.trayRunning {
		toggle += " " + a.panel.mode
	}
	items := []trayItem{
		{text: windowTitle, color: colorText, header: true},
		{text: a.trayStatus, icon: "●", color: a.trayColor},
		{divider: true},
		{text: toggle, icon: "⏻", color: colorText, triggered: a.onToggle},
		{text: "Открыть окно", icon: "□", color: colorText, triggered: a.showWindow},
		{text: "Проверить обновления", icon: "↻", color: colorText, triggered: a.onCheckUpdates},
		{text: "Журнал", icon: "≡", color: colorText, triggered: openLog},
		{divider: true},
		{text: "Выход", icon: "↪", color: colorMuted, triggered: a.onExit},
	}

	hwnd := a.mw.Handle()
	appearance := appearanceFor(hwnd)
	if appearance != nil {
		dpi := int32(a.mw.DPI())
		appearance.menu, appearance.menuDPI = items, dpi
		appearance.menuFont = menuFont(dpi, 15, 400)
		appearance.menuBold = menuFont(dpi, 17, 700)
		brush := win.CreateBrushIndirect(&win.LOGBRUSH{LbColor: win.COLORREF(colorPanel)})
		win.SetMenuInfo(menu, &win.MENUINFO{
			CbSize: uint32(unsafe.Sizeof(win.MENUINFO{})),
			FMask:  win.MIM_BACKGROUND, HbrBack: brush,
		})
		defer func() {
			win.DeleteObject(win.HGDIOBJ(appearance.menuFont))
			win.DeleteObject(win.HGDIOBJ(appearance.menuBold))
			win.DeleteObject(win.HGDIOBJ(brush))
			appearance.menu = nil
		}()
	}

	defer win.DestroyMenu(menu)
	for index, item := range items {
		label := windows.StringToUTF16(item.text)
		info := win.MENUITEMINFO{
			CbSize: uint32(unsafe.Sizeof(win.MENUITEMINFO{})),
			FMask:  win.MIIM_FTYPE | win.MIIM_ID | win.MIIM_STATE | win.MIIM_STRING,
			WID:    uint32(index + 1), DwTypeData: &label[0], Cch: uint32(len(label) - 1),
		}
		if item.triggered == nil {
			info.FState = win.MFS_DISABLED
		}
		if appearance != nil {
			info.FType = win.MFT_OWNERDRAW
		} else if item.divider {
			info.FType = win.MFT_SEPARATOR
		}
		if !win.InsertMenuItem(menu, uint32(index), true, &info) {
			return
		}
	}

	win.SetForegroundWindow(hwnd)
	chosen := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON,
		point.X, point.Y, 0, hwnd, nil)
	win.PostMessage(hwnd, win.WM_NULL, 0, 0)
	if chosen > 0 && int(chosen) <= len(items) {
		if action := items[chosen-1].triggered; action != nil {
			action()
		}
	}
}
