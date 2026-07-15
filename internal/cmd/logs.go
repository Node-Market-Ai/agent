package cmd

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/nodemarket/agent/internal/config"
	"github.com/nodemarket/agent/internal/ui"
)

func LogsCLI(cfg *config.Config, tail bool) {
	logFile := cfg.DaemonLogFile()

	if _, err := os.Stat(logFile); os.IsNotExist(err) {
		ui.PrintWarn("Лог не найден. Запустите `nodemarket daemon start`")
		return
	}

	if tail {
		cmd := exec.Command("tail", "-f", logFile)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Run()
		return
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		ui.PrintError(fmt.Errorf("ошибка чтения лога: %w", err))
		return
	}

	lines := string(data)
	if len(lines) > 5000 {
		lines = lines[len(lines)-5000:]
	}
	fmt.Print(lines)
}
