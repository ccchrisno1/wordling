//go:build windows

package platform

import (
	"reflect"
	"testing"
	"unsafe"
)

func TestBuildPetMenuItemsIncludesSettingsTabs(t *testing.T) {
	items := buildPetMenuItems(false, false)
	got := make([]string, 0, len(items))
	for _, item := range items {
		if item.flags&mfSeparator != 0 {
			got = append(got, "---")
			continue
		}
		got = append(got, item.text)
	}
	want := []string{"开始复习", "对话", "勿扰模式", "---", "复习计划", "单词库", "设置", "关于", "---", "退出"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("菜单项 = %v, want %v", got, want)
	}

	ids := []uintptr{PetMenuStartReview, PetMenuChat, PetMenuToggleDoNotDisturb, PetMenuPlan, PetMenuWords, PetMenuSettings, PetMenuAbout, PetMenuExit}
	seen := make(map[uintptr]bool, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			t.Fatalf("菜单命令 id 重复或为零: %v", ids)
		}
		seen[id] = true
	}
}

func TestBuildPetMenuItemsReflectsDoNotDisturbState(t *testing.T) {
	items := buildPetMenuItems(true, true)
	if items[0].flags&mfGrayed == 0 {
		t.Fatal("勿扰开启时“开始复习”应禁用")
	}
	if items[2].text != "勿扰模式（检测到游戏）" || items[2].flags&mfChecked == 0 || items[2].flags&mfGrayed == 0 {
		t.Fatalf("勿扰菜单项状态不符合预期: %+v", items[2])
	}
}

func TestPetMenuColorsFollowTheme(t *testing.T) {
	if got := petMenuColorsFor("light", true); got != lightPetMenuColors {
		t.Fatalf("light preference should use light palette, got %+v", got)
	}
	if got := petMenuColorsFor("dark", false); got != darkPetMenuColors {
		t.Fatalf("dark preference should use dark palette, got %+v", got)
	}
	if got := petMenuColorsFor("system", false); got != lightPetMenuColors {
		t.Fatalf("system/light should use light palette, got %+v", got)
	}
	if got := petMenuColorsFor("system", true); got != darkPetMenuColors {
		t.Fatalf("system/dark should use dark palette, got %+v", got)
	}
	if got := petMenuColorsFor("unknown", true); got != lightPetMenuColors {
		t.Fatalf("unknown preference should fall back to light, got %+v", got)
	}
}

func TestPetMenuWin32StructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("Win32 struct sizes below are for 64-bit Windows")
	}
	sizes := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"LOGFONTW", unsafe.Sizeof(logFontW{}), 92},
		{"MENUINFOW", unsafe.Sizeof(menuInfoW{}), 40},
		{"MENUITEMINFOW", unsafe.Sizeof(menuItemInfoW{}), 80},
		{"MEASUREITEMSTRUCT", unsafe.Sizeof(measureItemStruct{}), 32},
		{"DRAWITEMSTRUCT", unsafe.Sizeof(drawItemStruct{}), 64},
	}
	for _, item := range sizes {
		if item.got != item.want {
			t.Fatalf("%s size = %d, want %d", item.name, item.got, item.want)
		}
	}
}
