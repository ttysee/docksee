package ui

import "github.com/charmbracelet/lipgloss"

var (
	colAccent = lipgloss.AdaptiveColor{Light: "#1D5FD1", Dark: "#60A5FA"}
	colGood   = lipgloss.AdaptiveColor{Light: "#0B8A4D", Dark: "#4ADE80"}
	colWarn   = lipgloss.AdaptiveColor{Light: "#B26A00", Dark: "#FBBF24"}
	colBad    = lipgloss.AdaptiveColor{Light: "#C02636", Dark: "#F87171"}
	colDim    = lipgloss.AdaptiveColor{Light: "#7A7A8C", Dark: "#7C7C8A"}
	colSelBg  = lipgloss.AdaptiveColor{Light: "#DCE9FD", Dark: "#1A3358"}
	colBorder = lipgloss.AdaptiveColor{Light: "#A3C0EC", Dark: "#34598F"}

	styleTitle  = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleDim    = lipgloss.NewStyle().Foreground(colDim)
	styleErr    = lipgloss.NewStyle().Foreground(colBad)
	styleGood   = lipgloss.NewStyle().Foreground(colGood)
	styleWarn   = lipgloss.NewStyle().Foreground(colWarn)
	styleAccent = lipgloss.NewStyle().Foreground(colAccent)
	styleText   = lipgloss.NewStyle()
	styleBold   = lipgloss.NewStyle().Bold(true)
)
