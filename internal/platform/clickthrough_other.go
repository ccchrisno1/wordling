//go:build !windows

// Package platform 在非 Windows 平台提供空实现；窗口交互功能目前仅 Windows 支持。
package platform

type Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func InstallPetWindowHook(hwnd uintptr)                                                          {}
func UpdatePetRect(r Rect)                                                                       {}
func EnablePetWindowWatcher(hwnd uintptr, onClick, onContextMenu, onDragStart, onDragEnd func()) {}
func DisablePetWindowWatcher()                                                                   {}
func FindWindowByPID(pid uint32) uintptr                                                         { return 0 }
func GetClientMetrics(hwnd uintptr) (w, h, originX, originY int32, ok bool) {
	return 0, 0, 0, 0, false
}
func ClearWindowBackdrop(hwnd uintptr)                    {}
func SetWindowPassThrough(hwnd uintptr, passThrough bool) {}
func SetWindowTopmostAt(hwnd uintptr, x, y int32)         {}
func WorkAreaForWindow(hwnd uintptr) (Rect, bool)         { return Rect{}, false }
func PetBodyRectScreen(hwnd uintptr) (Rect, bool)         { return Rect{}, false }
func IsPetSnapHidden() bool                               { return false }
func IsPetDndConcealed() bool                             { return false }

func MainWindowHandle() uintptr                               { return 0 }
func GetDPIScale(hwnd uintptr) float64                        { return 1 }
func GetWindowBounds(hwnd uintptr) Rect                       { return Rect{} }
func MoveWindowToPosition(hwnd uintptr, x, y int32)           {}
func ActivateWindowByTitle(title string) bool                 { return false }
func ActivateWindow(hwnd uintptr)                             {}
func ShowPetContextMenu(hwnd uintptr) int                     { return 0 }
func WaitForProcessExit(pid int)                              { select {} }
func DockPetToRightEdge(hwnd uintptr) bool                    { return false }
func ShowPetForQuiz(hwnd uintptr) bool                        { return false }
func HidePetAfterQuiz(hwnd uintptr) bool                      { return false }
func SetDoNotDisturb(hwnd uintptr, enabled bool)              {}
func SetWindowIcon(hwnd uintptr)                              {}
func TryAcquireSingleInstance(name string) (bool, error)      { return true, nil }
func ReleaseSingleInstance()                                  {}
func PostHotkeyByTitle(title string, id int) bool             { return false }
func InstallSettingsTabHook(hwnd uintptr, onSelect func(int)) {}
func PostSettingsTabByPID(pid int, cmd int) bool              { return false }
func ActivateSettingsWindowByPID(pid int) bool                { return false }
func SetPetMenuTheme(mode string)                             {}
