package graphdraw

import (
	"image/color"
	"math"
)

// Palette is the colors of the graph panel in one Grafana theme: the values of the theme the panel reads
// (theme.colors) and STATE_COLORS. One table per theme, the same measures for both.
type Palette struct {
	// Background is the image's and the panel's background
	Background color.NRGBA
	// Text is text.primary (the card's footer text too)
	Text color.NRGBA
	// Divider is the line under a card's title, one opaque color, whatever the card's tint
	Divider color.NRGBA
	// FillAlpha is how much of its state's color tints a card's fill
	FillAlpha float64
	// Primary is primary.main, the maintenance badge's background; its text is white
	Primary color.NRGBA
	// PrimaryBorder is primary.border, the ring round a picked card
	PrimaryBorder color.NRGBA
	// Outline is the line round a group of cards (border.medium over the background, one opaque color)
	Outline color.NRGBA
}

var (
	dark = Palette{
		Background: rgb(0x11, 0x14, 0x19), Text: rgb(204, 204, 220), Divider: rgb(0x28, 0x2d, 0x33),
		FillAlpha: 0.18, Primary: rgb(0x3d, 0x71, 0xd9), PrimaryBorder: rgb(0x6e, 0x9f, 0xff), Outline: rgb(0x55, 0x59, 0x62),
	}
	light = Palette{
		Background: rgb(0xff, 0xff, 0xff), Text: rgb(36, 41, 46), Divider: rgb(0xdd, 0xdc, 0xdb),
		FillAlpha: 0.12, Primary: rgb(0x38, 0x71, 0xdc), PrimaryBorder: rgb(0x1f, 0x62, 0xe0), Outline: rgb(0xc4, 0xc6, 0xc8),
	}
)

// stateColors is STATE_COLORS (src/panel/data.ts), the same in every theme.
var stateColors = map[string]color.NRGBA{
	"Healthy":   rgb(0x73, 0xBF, 0x69),
	"Degraded":  rgb(0xFF, 0xBF, 0x00),
	"Unhealthy": rgb(0xF2, 0x49, 0x5C),
	"Unknown":   rgb(0x8E, 0x8E, 0x8E),
}

func stateColor(state string) color.NRGBA {
	if c, ok := stateColors[state]; ok {
		return c
	}
	return stateColors["Unknown"]
}

// paletteOf is the palette of an image theme ("light"; anything else is dark).
func paletteOf(theme string) Palette {
	if theme == "light" {
		return light
	}
	return dark
}

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 255} }

// over is fg at opacity a over the opaque bg.
func over(fg, bg color.NRGBA, a float64) color.NRGBA {
	m := func(f, b uint8) uint8 { return uint8(math.Round(float64(f)*a + float64(b)*(1-a))) }
	return rgb(m(fg.R, bg.R), m(fg.G, bg.G), m(fg.B, bg.B))
}
