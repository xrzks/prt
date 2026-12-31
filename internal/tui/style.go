package tui

import "charm.land/lipgloss/v2"

// dash's palette, so the two look alike: grey for what is fine, and a hue
// only where it says something. Green is in use, amber is worth a look, red
// went wrong, violet is the accent.
var (
	colText  = lipgloss.Color("#ecebf2")
	colSoft  = lipgloss.Color("#b4b1c2")
	colMuted = lipgloss.Color("#77738a")
	colFaint = lipgloss.Color("#4b4859")
	colLine  = lipgloss.Color("#33313b")

	colFail   = lipgloss.Color("#ff7a8a")
	colWork   = lipgloss.Color("#f4bf75")
	colAccent = lipgloss.Color("#b4a0ff")
	colOK     = lipgloss.Color("#8ed6a5")
	colSelect = lipgloss.Color("#38344a")
)

var (
	sText   = lipgloss.NewStyle().Foreground(colText)
	sSoft   = lipgloss.NewStyle().Foreground(colSoft)
	sMuted  = lipgloss.NewStyle().Foreground(colMuted)
	sFaint  = lipgloss.NewStyle().Foreground(colFaint)
	sLine   = lipgloss.NewStyle().Foreground(colLine)
	sBold   = lipgloss.NewStyle().Foreground(colText).Bold(true)
	sFail   = lipgloss.NewStyle().Foreground(colFail)
	sWork   = lipgloss.NewStyle().Foreground(colWork)
	sAccent = lipgloss.NewStyle().Foreground(colAccent)
	sOK     = lipgloss.NewStyle().Foreground(colOK)
)
