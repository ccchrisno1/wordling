package main

import "testing"

func TestThemeSettingDefaultsAndPersists(t *testing.T) {
	a, st := newTestApp(t)

	theme, err := a.GetTheme()
	if err != nil {
		t.Fatalf("GetTheme default: %v", err)
	}
	if theme != defaultTheme {
		t.Fatalf("default theme = %q, want %q", theme, defaultTheme)
	}

	if err := a.SetTheme(" DARK "); err != nil {
		t.Fatalf("SetTheme(DARK): %v", err)
	}
	if theme, err = a.GetTheme(); err != nil || theme != themeDark {
		t.Fatalf("GetTheme after dark = %q, %v", theme, err)
	}
	if raw, err := st.GetSetting(themeSettingKey); err != nil || raw != themeDark {
		t.Fatalf("stored theme = %q, %v", raw, err)
	}

	if err := a.SetTheme("system"); err != nil {
		t.Fatalf("SetTheme(system): %v", err)
	}
	if err := a.SetTheme("sepia"); err == nil {
		t.Fatal("unsupported theme should be rejected")
	}
	if theme, _ = a.GetTheme(); theme != themeSystem {
		t.Fatalf("rejected theme should not overwrite stored value, got %q", theme)
	}

	if err := st.SetSetting(themeSettingKey, "broken"); err != nil {
		t.Fatal(err)
	}
	if theme, err = a.GetTheme(); err != nil || theme != defaultTheme {
		t.Fatalf("invalid stored theme should fall back to default, got %q, %v", theme, err)
	}
}

func TestSyncThemeFromStore(t *testing.T) {
	a, st := newTestApp(t)
	a.setAppliedTheme(themeLight)
	if err := st.SetSetting(themeSettingKey, themeDark); err != nil {
		t.Fatal(err)
	}
	a.syncThemeFromStore(nil)
	a.themeMu.Lock()
	applied := a.appliedTheme
	a.themeMu.Unlock()
	if applied != themeDark {
		t.Fatalf("appliedTheme = %q, want %q", applied, themeDark)
	}
}

func TestAppSettingsExposeThemeAndProxyDefaults(t *testing.T) {
	a, _ := newTestApp(t)
	settings, err := a.GetAppSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Theme != defaultTheme {
		t.Fatalf("theme = %q, want %q", settings.Theme, defaultTheme)
	}
	if settings.Proxy.Enabled || settings.Proxy.URL != defaultProxyURL {
		t.Fatalf("proxy defaults = %+v", settings.Proxy)
	}
}
