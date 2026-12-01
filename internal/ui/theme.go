package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// MidnightTheme provides a high-contrast dark Catppuccin-inspired theme.
type MidnightTheme struct{}

var _ fyne.Theme = (*MidnightTheme)(nil)

func (m MidnightTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return color.RGBA{0x1E, 0x1E, 0x2E, 0xFF}
	case theme.ColorNameButton:
		// Neutral dark surface for secondary buttons (high contrast with white text)
		return color.RGBA{0x31, 0x32, 0x44, 0xFF}
	case theme.ColorNameDisabledButton:
		return color.RGBA{0x2A, 0x2A, 0x3C, 0xFF}
	case theme.ColorNameDisabled:
		return color.RGBA{0x6C, 0x70, 0x86, 0xFF}
	case theme.ColorNameError:
		return color.RGBA{0xF3, 0x8B, 0xA8, 0xFF}
	case theme.ColorNameSuccess:
		return color.RGBA{0xA6, 0xE3, 0xA1, 0xFF}
	case theme.ColorNameWarning:
		return color.RGBA{0xF9, 0xE2, 0xAF, 0xFF}
	case theme.ColorNameForeground:
		return color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	case theme.ColorNameForegroundOnPrimary,
		theme.ColorNameForegroundOnError,
		theme.ColorNameForegroundOnSuccess,
		theme.ColorNameForegroundOnWarning:
		return color.RGBA{0x11, 0x11, 0x1B, 0xFF}
	case theme.ColorNameHover:
		return color.RGBA{0x45, 0x47, 0x5A, 0xFF}
	case theme.ColorNameInputBackground:
		return color.RGBA{0x11, 0x11, 0x1B, 0xFF}
	case theme.ColorNameInputBorder:
		return color.RGBA{0x45, 0x47, 0x5A, 0xFF}
	case theme.ColorNameHeaderBackground:
		return color.RGBA{0x25, 0x25, 0x38, 0xFF}
	case theme.ColorNamePlaceHolder:
		return color.RGBA{0x93, 0x99, 0xB2, 0xFF}
	case theme.ColorNamePressed:
		return color.RGBA{0x11, 0x11, 0x1B, 0xFF}
	case theme.ColorNamePrimary:
		return color.RGBA{0x89, 0xB4, 0xFA, 0xFF}
	case theme.ColorNameScrollBar:
		return color.RGBA{0x45, 0x47, 0x5A, 0xFF}
	case theme.ColorNameShadow:
		return color.RGBA{0x00, 0x00, 0x00, 0x66}
	case theme.ColorNameSelection:
		return color.RGBA{0x45, 0x47, 0x5A, 0xFF}
	case theme.ColorNameFocus:
		return color.RGBA{0x89, 0xB4, 0xFA, 0xFF}
	case theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return color.RGBA{0x2A, 0x2A, 0x3C, 0xFF}
	case theme.ColorNameSeparator:
		return color.RGBA{0x31, 0x32, 0x44, 0xFF}
	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

func (m MidnightTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

func (m MidnightTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

func (m MidnightTheme) Size(name fyne.ThemeSizeName) float32 {
	return theme.DefaultTheme().Size(name)
}
