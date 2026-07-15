package ui

import "fmt"

func FmtDuration(seconds float64) string {
	if seconds < 60 {
		return fmt.Sprintf("%.1fs", seconds)
	}
	return fmt.Sprintf("%.1fmin", seconds/60)
}

func FmtBytes(bytes float64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%.0f B", bytes)
	}
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", bytes/1024)
	}
	return fmt.Sprintf("%.1f MB", bytes/(1024*1024))
}

func FmtPercent(pct float64, width int) string {
	n := int(pct * float64(width) / 100)
	bar := ""
	for i := 0; i < width; i++ {
		if i < n {
			bar += "█"
		} else {
			bar += "░"
		}
	}
	color := Green
	switch {
	case pct >= 80:
		color = Green
	case pct >= 50:
		color = Yellow
	default:
		color = Red
	}
	return S(bar, color)
}
