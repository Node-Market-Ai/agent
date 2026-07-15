package ui

import (
	"fmt"
	"runtime"
)

var noColor = runtime.GOOS == "windows"

const (
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Red     = "\033[31m"
	Cyan    = "\033[36m"
	Bold    = "\033[1m"
	Reset   = "\033[0m"
	ClearLn = "\033[2K"
)

func S(text, color string) string {
	if noColor {
		return text
	}
	return color + text + Reset
}

func OK(text string) string  { return S("✅ ", Green) + text }
func Warn(text string) string { return S("⚠️  ", Yellow) + text }
func Err(text string) string  { return S("❌ ", Red) + text }

func PrintOK(text string)    { fmt.Println(OK(text)) }
func PrintWarn(text string)  { fmt.Println(Warn(text)) }
func PrintErr(text string)   { fmt.Println(Err(text)) }
func PrintStep(n, total int, text string) {
	fmt.Printf("%s[%d/%d]%s %s\n", S("", Bold), n, total, S("", Reset), text)
}

func PrintResult(label string, value interface{}) {
	fmt.Printf("  %-20s %s%v%s\n", label+":", S("", Bold), value, S("", Reset))
}

func PrintError(err error) {
	fmt.Printf("%s %s\n", S("❌", Red), err.Error())
}
