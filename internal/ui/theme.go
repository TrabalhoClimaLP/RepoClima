package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"image/color"
)

type appTheme struct{}

func (appTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNamePrimary:
		return color.NRGBA{R: 22, G: 154, B: 220, A: 255}
	case theme.ColorNameBackground:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	case theme.ColorNameForeground:
		return color.NRGBA{R: 38, G: 65, B: 82, A: 255}
	case theme.ColorNameButton, theme.ColorNameInputBackground:
		return color.NRGBA{R: 240, G: 245, B: 248, A: 255}
	case theme.ColorNameInputBorder:
		return color.NRGBA{R: 225, G: 234, B: 239, A: 255}
	case theme.ColorNameSeparator:
		return color.NRGBA{R: 233, G: 239, B: 242, A: 255}
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 132, G: 152, B: 165, A: 255}
	case theme.ColorNameHover:
		return color.NRGBA{R: 224, G: 241, B: 251, A: 255}
	}
	return theme.DefaultTheme().Color(name, theme.VariantLight)
}
func (appTheme) Font(style fyne.TextStyle) fyne.Resource    { return theme.DefaultTheme().Font(style) }
func (appTheme) Icon(name fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(name) }
func (appTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameInputRadius, theme.SizeNameButtonRadius, theme.SizeNameSelectionRadius:
		return 12
	case theme.SizeNameText:
		return 14
	case theme.SizeNameInnerPadding:
		return 7
	}
	return theme.DefaultTheme().Size(name)
}
