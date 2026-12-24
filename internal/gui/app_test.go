package gui

import (
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestNewThemeOverridesColors(t *testing.T) {
	th := NewTheme()
	if th.Color(theme.ColorNamePrimary, theme.VariantLight) != colorAccent {
		t.Fatalf("expected primary color %v", colorAccent)
	}
	if th.Color(theme.ColorNameSuccess, theme.VariantDark) != colorGreen {
		t.Fatalf("expected success color %v", colorGreen)
	}
	if th.Color(theme.ColorNameError, theme.VariantDark) != colorRed {
		t.Fatalf("expected error color %v", colorRed)
	}
	if th.Color(theme.ColorNameWarning, theme.VariantDark) != colorAmber {
		t.Fatalf("expected warning color %v", colorAmber)
	}
}

func TestNewAppWithFyneWindowSkeleton(t *testing.T) {
	fyneApp := test.NewApp()
	defer fyneApp.Quit()

	a := NewAppWithFyne(fyneApp, nil)
	win := a.Window()
	if win == nil {
		t.Fatal("expected non-nil window")
	}
	if win.Title() != "Gleet — Fleet Agent Inspector" {
		t.Errorf("Title() = %q, want %q", win.Title(), "Gleet — Fleet Agent Inspector")
	}
	if win.Content() == nil {
		t.Error("expected non-nil window content")
	}
}
