//go:build windows

package platform

import (
	"reflect"
	"testing"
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
