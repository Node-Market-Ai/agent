package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nodemarket/agent/internal/client"
	"github.com/nodemarket/agent/internal/config"
	"github.com/nodemarket/agent/internal/domain"
	"github.com/nodemarket/agent/internal/scanner"
	"github.com/nodemarket/agent/internal/ui"
)

func InitCLI() {
	reader := bufio.NewReader(os.Stdin)

	fmt.Println(ui.S("╔══════════════════════════════════════╗", ui.Cyan))
	fmt.Println(ui.S("║     NodeMarket Agent Setup v2        ║", ui.Cyan))
	fmt.Println(ui.S("╚══════════════════════════════════════╝", ui.Cyan))
	fmt.Println()

	cfg := config.Default()

	// Email
	fmt.Print("Введите ваш email: ")
	email, _ := reader.ReadString('\n')
	email = strings.TrimSpace(email)
	if email == "" {
		ui.PrintError(fmt.Errorf("email обязателен"))
		return
	}
	cfg.Email = email

	// Scan models
	ui.PrintStep(1, 3, "Сканирование локальных моделей...")
	s := scanner.New(2 * time.Second)
	endpoints := s.Scan()
	if len(endpoints) == 0 {
		ui.PrintWarn("Модели не найдены. Проверьте, запущен ли Ollama (порт 11434)")
		fmt.Print("Введите URL эндпоинта (Enter для выхода): ")
		url, _ := reader.ReadString('\n')
		url = strings.TrimSpace(url)
		if url == "" {
			return
		}
		cfg.Model.Endpoint = url
		cfg.Model.Name = "unknown"
		cfg.Model.Provider = "manual"
	} else {
		ui.PrintOK(fmt.Sprintf("Найдено моделей: %d", len(endpoints)))
		for i, ep := range endpoints {
			fmt.Printf("  %d. %s (%s)\n", i+1, ep.ModelName, ep.Provider)
		}

		fmt.Printf("\nВыберите модель (1-%d, Enter = первая): ", len(endpoints))
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)

		idx := 0
		if len(input) > 0 && input[0] >= '1' && input[0] <= '9' {
			idx = int(input[0]-'0') - 1
		}
		if idx < 0 || idx >= len(endpoints) {
			idx = 0
		}

		selected := endpoints[idx]
		cfg.Model = config.ModelConfig{
			Name:     selected.ModelName,
			Provider: string(selected.Provider),
			Endpoint: selected.BaseURL,
		}
	}

	// Register
	ui.PrintStep(2, 3, "Регистрация на сервере...")
	cl := client.New(cfg.ServerURL, "")
	hostname, _ := os.Hostname()
	resp, err := cl.Register(domain.RegisterRequestV2{
		Hostname: hostname,
		MACHash:  getMACHash(),
		Model:    cfg.Model.Name,
		Provider: cfg.Model.Provider,
	})
	if err != nil {
		ui.PrintWarn(fmt.Sprintf("Регистрация не удалась: %v", err))
		ui.PrintWarn("Продолжить локально? [Y/n]: ")
		ans, _ := reader.ReadString('\n')
		if strings.TrimSpace(strings.ToLower(ans)) == "n" {
			return
		}
		cfg.AgentID = "local"
		cfg.APIKey = "local"
	} else {
		cfg.AgentID = resp.AgentID
		cfg.APIKey = resp.APIKey
		ui.PrintOK("Зарегистрирован!")
	}

	// Fetch public key
	if cfg.APIKey != "" && cfg.APIKey != "local" {
		if pubKey, err := cl.FetchPublicKey(); err == nil {
			cfg.PublicKey = pubKey
		}
	}

	// Save
	ui.PrintStep(3, 3, "Сохранение конфигурации...")
	if err := cfg.Save(); err != nil {
		ui.PrintError(fmt.Errorf("ошибка сохранения: %w", err))
		return
	}
	ui.PrintOK("Настройка завершена!")
	fmt.Printf("  Модель: %s (%s)\n", cfg.Model.Name, cfg.Model.Provider)
	fmt.Printf("  Сервер: %s\n", cfg.ServerURL)
	fmt.Printf("  Agent ID: %s\n", cfg.AgentID)
	fmt.Println()
	fmt.Println("Запустите тест: ", ui.S("nodemarket test", ui.Bold))
}
