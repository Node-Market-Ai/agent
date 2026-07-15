package ui

import (
	"fmt"
	"strings"
)

type Bar struct {
	total   int
	current int
	width   int
	label   string
}

func NewBar(total int, label string) *Bar {
	return &Bar{total: total, width: 20, label: label}
}

func (b *Bar) SetCurrent(n int) {
	b.current = n
	b.render()
}

func (b *Bar) Inc() {
	b.current++
	b.render()
}

func (b *Bar) Done() {
	b.current = b.total
	b.render()
	fmt.Println()
}

func (b *Bar) render() {
	pct := float64(b.current) / float64(b.total)
	if pct > 1 {
		pct = 1
	}
	filled := int(pct * float64(b.width))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", b.width-filled)
	fmt.Printf("\r%s  %s  %s[%d/%d]%s", ClearLn, bar, S("", Bold), b.current, b.total, S("", Reset))
}
