package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// GleetTheme applies Gleet's color palette on top of Fyne's default dark theme.
type GleetTheme struct {
	base fyne.Theme
}

var (
	colorAccent     = color.NRGBA{R: 0x00, G: 0xAF, B: 0xFF, A: 0xFF} // bright blue/cyan (ANSI 39)
	colorGreen      = color.NRGBA{R: 0x00, G: 0xD7, B: 0x87, A: 0xFF} // emerald (ANSI 42)
	colorRed        = color.NRGBA{R: 0xFF, G: 0x3B, B: 0x30, A: 0xFF} // red (ANSI 196)
	colorAmber      = color.NRGBA{R: 0xFF, G: 0xAF, B: 0x00, A: 0xFF} // amber (ANSI 214)
	colorBackground = color.NRGBA{R: 0x16, G: 0x18, B: 0x1D, A: 0xFF}
	colorSurface    = color.NRGBA{R: 0x20, G: 0x24, B: 0x2C, A: 0xFF}
	colorInputBg    = color.NRGBA{R: 0x1B, G: 0x1E, B: 0x25, A: 0xFF}
	colorBorder     = color.NRGBA{R: 0x38, G: 0x3E, B: 0x4A, A: 0xFF}
	colorMuted      = color.NRGBA{R: 0x8E, G: 0x95, B: 0xA2, A: 0xFF}
	colorForeground = color.NRGBA{R: 0xEE, G: 0xF1, B: 0xF5, A: 0xFF}
	colorSelection  = color.NRGBA{R: 0x1E, G: 0x3A, B: 0x52, A: 0xFF}
)

// NewTheme returns Gleet's custom Fyne theme.
func NewTheme() fyne.Theme {
	return &GleetTheme{base: theme.DefaultTheme()}
}

func (t *GleetTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNamePrimary, theme.ColorNameFocus:
		return colorAccent
	case theme.ColorNameSuccess:
		return colorGreen
	case theme.ColorNameError:
		return colorRed
	case theme.ColorNameWarning:
		return colorAmber
	case theme.ColorNameBackground:
		return colorBackground
	case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground, theme.ColorNameHeaderBackground:
		return colorSurface
	case theme.ColorNameInputBackground:
		return colorInputBg
	case theme.ColorNameButton:
		return colorSurface
	case theme.ColorNameSeparator, theme.ColorNameInputBorder:
		return colorBorder
	case theme.ColorNamePlaceHolder:
		return colorMuted
	case theme.ColorNameForeground:
		return colorForeground
	case theme.ColorNameSelection:
		return colorSelection
	default:
		return t.base.Color(name, theme.VariantDark)
	}
}

func (t *GleetTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.base.Font(style)
}

func (t *GleetTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *GleetTheme) Size(name fyne.ThemeSizeName) float32 {
	return t.base.Size(name)
}
