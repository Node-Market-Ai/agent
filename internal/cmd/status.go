package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/nodemarket/agent/internal/client"
	"github.com/nodemarket/agent/internal/config"
	"github.com/nodemarket/agent/internal/scanner"
	"github.com/nodemarket/agent/internal/ui"
)

func StatusCLI(cfg *config.Config) {
	fmt.Println(ui.S("╔══════════════════════════════════════╗", ui.Cyan))
	fmt.Println(ui.S("║     NodeMarket Agent Status          ║", ui.Cyan))
	fmt.Println(ui.S("╚══════════════════════════════════════╝", ui.Cyan))
	fmt.Println()

	// Модель — онлайн/оффлайн
	s := scanner.New(2 * time.Second)
	endpoints := s.Scan()
	modelOnline := false
	for _, ep := range endpoints {
		if ep.BaseURL == cfg.Model.Endpoint {
			modelOnline = true
			break
		}
	}
	// fallback: проверка прямого доступа
	if !modelOnline {
		if _, err := os.Stat(cfg.Model.Endpoint + "/v1/models"); err == nil {
			modelOnline = true
		}
	}

	statusIcon := "🟢"
	statusText := "online"
	if !modelOnline {
		statusIcon = "🔴"
		statusText = "offline"
	}
	fmt.Printf("  Модель:      %s %s %s (%s)\n",
		statusIcon, ui.S(cfg.Model.Name, ui.Bold), ui.S(statusText, ui.Green),
		cfg.Model.Provider)

	// Сервер
	fmt.Printf("  Сервер:      %s\n", cfg.ServerURL)

	// Agent ID
	fmt.Printf("  Agent ID:    %s\n", cfg.AgentID)

	// Daemon статус
	daemonRunning := false
	if data, err := os.ReadFile(cfg.PIDFile()); err == nil {
		pid := 0
		for _, c := range string(data) {
			if c >= '0' && c <= '9' {
				pid = pid*10 + int(c-'0')
			}
		}
		if proc, _ := os.FindProcess(pid); proc != nil {
			daemonRunning = true
		}
	}
	if daemonRunning {
		fmt.Printf("  Демон:       %s\n", ui.S("🟢 запущен", ui.Green))
	} else {
		fmt.Printf("  Демон:       %s\n", ui.S("🔴 остановлен", ui.Red))
	}

	// Ping сервера
	cl := client.New(cfg.ServerURL, cfg.APIKey)
	if cfg.PublicKey != "" {
		cl.SetPublicKey(cfg.PublicKey)
	}
	if err := cl.Ping(); err != nil {
		fmt.Printf("  Связь:       %s\n", ui.S("🔴 нет связи с сервером", ui.Red))
		ui.PrintWarn(err.Error())
	} else {
		fmt.Printf("  Связь:       %s\n", ui.S("🟢 есть", ui.Green))
	}

	// Email
	if cfg.Email != "" {
		fmt.Printf("  Email:       %s\n", cfg.Email)
	}

	// Результаты
	resultsDir := "results"
	if entries, err := os.ReadDir(resultsDir); err == nil {
		fmt.Printf("  Результатов: %d\n", len(entries))
	} else {
		fmt.Printf("  Результатов: 0\n")
	}

	// Предложения
	fmt.Println()
	fmt.Println("Команды:")
	fmt.Println("  ", ui.S("nodemarket test", ui.Bold), "        - запустить тест")
	fmt.Println("  ", ui.S("nodemarket test --quick", ui.Bold), " - быстрая оценка")
	fmt.Println("  ", ui.S("nodemarket daemon start", ui.Bold), " - фоновый режим")
	fmt.Println("  ", ui.S("nodemarket logs", ui.Bold), "       - просмотр лога")
}
