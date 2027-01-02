package main

import (
	"testing"

	"wordling/internal/platform"
)

func TestSettingsTabMenuMappings(t *testing.T) {
	tests := []struct {
		command int
		tab     string
	}{
		{platform.PetMenuPlan, settingsTabPlan},
		{platform.PetMenuWords, settingsTabWords},
		{platform.PetMenuSettings, settingsTabApp},
		{platform.PetMenuAbout, settingsTabAbout},
	}
	for _, tt := range tests {
		tab, ok := settingsTabForMenuCommand(tt.command)
		if !ok || tab != tt.tab {
			t.Fatalf("settingsTabForMenuCommand(%d) = %q, %v; want %q, true", tt.command, tab, ok, tt.tab)
		}
		command, ok := menuCommandForSettingsTab(tt.tab)
		if !ok || command != tt.command {
			t.Fatalf("menuCommandForSettingsTab(%q) = %d, %v; want %d, true", tt.tab, command, ok, tt.command)
		}
	}
	if _, ok := settingsTabForMenuCommand(platform.PetMenuStartReview); ok {
		t.Fatal("非标签菜单命令不应被识别为设置标签")
	}
	if tab := normalizeSettingsTab(" WORDS "); tab != settingsTabWords {
		t.Fatalf("normalizeSettingsTab(WORDS) = %q", tab)
	}
	if tab := normalizeSettingsTab("unknown"); tab != "" {
		t.Fatalf("unknown tab should be rejected, got %q", tab)
	}
}

func TestSettingsTabRequestQueue(t *testing.T) {
	a := &App{settingsOnly: true}
	a.handleSettingsTabCommand(platform.PetMenuWords)
	if tab := a.ConsumeSettingsTab(); tab != settingsTabWords {
		t.Fatalf("ConsumeSettingsTab() = %q, want %q", tab, settingsTabWords)
	}
	if tab := a.ConsumeSettingsTab(); tab != "" {
		t.Fatalf("第二次 ConsumeSettingsTab() = %q, want empty", tab)
	}
	a.handleSettingsTabCommand(0)
	if tab := a.ConsumeSettingsTab(); tab != "" {
		t.Fatalf("未知命令不应写入待切换标签，got %q", tab)
	}

	pet := &App{}
	pet.queueSettingsTab(settingsTabAbout)
	if tab := pet.ConsumeSettingsTab(); tab != "" {
		t.Fatalf("桌宠主进程不应消费设置标签，got %q", tab)
	}
}
