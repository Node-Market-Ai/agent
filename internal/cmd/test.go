package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nodemarket/agent/internal/benchmark"
	"github.com/nodemarket/agent/internal/client"
	"github.com/nodemarket/agent/internal/config"
	"github.com/nodemarket/agent/internal/domain"
	"github.com/nodemarket/agent/internal/sandbox"
	"github.com/nodemarket/agent/internal/scanner"
	"github.com/nodemarket/agent/internal/ui"
)

type TestMode struct {
	Mode    string // full / language / quick / custom / id
	Lang    string // для mode=language
	TestID  string // для mode=id
	Verbose bool
	Daemon  bool
}

func TestCLI(cfg *config.Config, args []string) {
	mode := TestMode{Mode: "interactive"}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--full":
			mode.Mode = "full"
		case "--quick":
			mode.Mode = "quick"
		case "--custom":
			mode.Mode = "custom"
		case "--lang":
			if i+1 < len(args) {
				mode.Mode = "language"
				mode.Lang = args[i+1]
				i++
			}
		case "--id":
			if i+1 < len(args) {
				mode.Mode = "id"
				mode.TestID = args[i+1]
				i++
			}
		case "-v", "--verbose":
			mode.Verbose = true
		}
	}

	RunTest(cfg, mode)
}

func RunTest(cfg *config.Config, mode TestMode) {
	fmt.Println(ui.S("╔══════════════════════════════════════╗", ui.Cyan))
	fmt.Println(ui.S("║     NodeMarket Agent v2.1            ║", ui.Cyan))
	fmt.Println(ui.S("╚══════════════════════════════════════╝", ui.Cyan))
	fmt.Println()

	// Scan model
	ep := scanModel(2 * time.Second)
	if ep == nil {
		ui.PrintError(fmt.Errorf("модель не найдена. Проверьте, запущен ли Ollama (порт 11434)"))
		return
	}

	// Client
	cl := client.New(cfg.ServerURL, cfg.APIKey)
	if cfg.PublicKey != "" {
		cl.SetPublicKey(cfg.PublicKey)
	}

	// Select test based on mode
	var tests []domain.TestTemplate
	switch mode.Mode {
	case "interactive":
		test := selectTestInteractive(cl)
		if test == nil {
			return
		}
		tests = []domain.TestTemplate{*test}
	case "id":
		test, err := cl.GetTest(mode.TestID)
		if err != nil {
			ui.PrintError(fmt.Errorf("тест '%s' не найден: %w", mode.TestID, err))
			return
		}
		tests = []domain.TestTemplate{*test}
		ui.PrintOK(fmt.Sprintf("Тест: %s", test.Name))
	case "full":
		ui.PrintStep(1, 1, "Загрузка всех задач...")
		tasks, err := cl.ListTasks("", 200, false)
		if err != nil || len(tasks) == 0 {
			ui.PrintWarn("Нет доступных задач")
			return
		}
		tests = tasksToTemplates(tasks)
		fmt.Printf("  Загружено: %d задач, %d языков\n", len(tasks), countLanguages(tasks))
	case "quick":
		ui.PrintStep(1, 1, "Загрузка задач для быстрой оценки...")
		tasks, err := cl.ListTasks("", 16, true)
		if err != nil || len(tasks) == 0 {
			ui.PrintWarn("Нет доступных задач")
			return
		}
		tests = tasksToTemplates(tasks)
		fmt.Printf("  Быстрая оценка: %d задач\n", len(tasks))
	case "language":
		ui.PrintStep(1, 1, fmt.Sprintf("Загрузка задач для языка: %s...", mode.Lang))
		tasks, err := cl.ListTasks(mode.Lang, 20, false)
		if err != nil || len(tasks) == 0 {
			ui.PrintWarn(fmt.Sprintf("Нет задач для языка '%s'", mode.Lang))
			return
		}
		tests = tasksToTemplates(tasks)
		fmt.Printf("  Найдено задач: %d\n", len(tasks))
	case "custom":
		test := selectTestInteractive(cl)
		if test == nil {
			return
		}
		// Выбор конкретных этапов
		fmt.Println("\nДоступные этапы:")
		for i, stage := range test.Stages {
			fmt.Printf("  %d. [%s] %s\n", i+1, stage.Category, stage.Name)
		}
		fmt.Print("Выберите этапы через запятую (например 1,3,5 или all): ")
		reader := bufio.NewReader(os.Stdin)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		if input != "all" {
			custom := *test
			custom.Stages = nil
			for _, part := range strings.Split(input, ",") {
				idx := 0
				fmt.Sscanf(strings.TrimSpace(part), "%d", &idx)
				if idx > 0 && idx <= len(test.Stages) {
					custom.Stages = append(custom.Stages, test.Stages[idx-1])
				}
			}
			if len(custom.Stages) > 0 {
				tests = []domain.TestTemplate{custom}
			} else {
				tests = []domain.TestTemplate{*test}
			}
		} else {
			tests = []domain.TestTemplate{*test}
		}
	}

	if len(tests) == 0 {
		ui.PrintWarn("Нет тестов для запуска")
		return
	}

	// Run test(s)
	for _, test := range tests {
		if mode.Mode != "full" && mode.Mode != "quick" {
			fmt.Printf("\nЗапуск: %s (%d этапов)\n", test.Name, len(test.Stages))
		}
		if mode.Daemon {
			runTestQuiet(cl, cfg, *ep, &test)
		} else {
			runTestInteractive(cl, cfg, *ep, &test, mode.Verbose)
		}
	}

	if mode.Mode == "full" || mode.Mode == "quick" {
		fmt.Println("\n" + strings.Repeat("═", 50))
		fmt.Println("Все тесты завершены!")
	}
}

func countStages(tests []domain.TestTemplate) int {
	n := 0
	for _, t := range tests {
		n += len(t.Stages)
	}
	return n
}

func countLanguages(tasks []domain.TestTask) int {
	seen := map[string]bool{}
	for _, t := range tasks {
		seen[t.Language] = true
	}
	return len(seen)
}

func tasksToTemplates(tasks []domain.TestTask) []domain.TestTemplate {
	if len(tasks) == 0 {
		return nil
	}
	// Группируем задачи по языку
	byLang := map[string][]domain.TestTask{}
	for _, t := range tasks {
		byLang[t.Language] = append(byLang[t.Language], t)
	}

	var tests []domain.TestTemplate
	for lang, lt := range byLang {
		var stages []domain.Stage
		for _, t := range lt {
			checks := t.Checks
			if checks == nil {
				checks = []domain.Check{}
			}
			codeTest := &domain.CodeTest{
				Language:  t.Language,
				Function:  extractFuncName(t.Signature),
				SetupCode: t.SetupCode,
				TestCases: t.TestCases,
				Timeout:   t.Timeout,
			}
			stages = append(stages, domain.Stage{
				Name:     t.ID,
				Weight:   t.Weight,
				Prompt:   t.Prompt,
				Checks:   checks,
				Category: lang,
				CodeTest: codeTest,
			})
		}
		tests = append(tests, domain.TestTemplate{
			ID:     "lang-" + lang,
			Name:   lang,
			Stages: stages,
		})
	}
	return tests
}

func extractFuncName(sig string) string {
	// Из "fn hello(name: &str) -> String" → "hello"
	// Из "def hello(name):" → "hello"
	// Из "function hello(name)" → "hello"
	if sig == "" {
		return "solution"
	}
	// Ищем имя между разделителем и '('
	start := -1
	for i := len(sig) - 1; i >= 0; i-- {
		if sig[i] == '(' {
			start = i
		}
	}
	if start < 0 {
		return "solution"
	}
	// Идём назад от '(' пропуская пробелы
	end := start
	for end > 0 && (sig[end-1] == ' ' || sig[end-1] == '\t') {
		end--
	}
	// Находим начало имени
	begin := end - 1
	for begin >= 0 && (isIdentChar(sig[begin])) {
		begin--
	}
	name := sig[begin+1 : end]
	if name == "" {
		return "solution"
	}
	return name
}

func isIdentChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func scanModel(timeout time.Duration) *domain.ModelEndpoint {
	ui.PrintStep(1, 3, "Сканирование локальных моделей...")
	s := scanner.New(timeout)
	endpoints := s.Scan()

	if len(endpoints) == 0 {
		ui.PrintWarn("Модели не найдены")
		return nil
	}

	ui.PrintOK(fmt.Sprintf("Найдено: %s (%s)", endpoints[0].ModelName, endpoints[0].Provider))
	for i, ep := range endpoints {
		fmt.Printf("  %d. %s (%s) @ %s\n", i+1, ep.ModelName, ep.Provider, ep.BaseURL)
	}

	selected := endpoints[0]
	if len(endpoints) > 1 {
		fmt.Printf("\n  Использую: %s\n", selected.ModelName)
	}
	return &selected
}

func selectTestInteractive(cl *client.Client) *domain.TestTemplate {
	tests, err := cl.ListTests()
	if err != nil {
		ui.PrintWarn(fmt.Sprintf("Не удалось загрузить тесты: %v", err))
		return nil
	}

	if len(tests) == 0 {
		ui.PrintWarn("Нет доступных тестов")
		return nil
	}

	fmt.Println("\nДоступные тесты:")
	for i, t := range tests {
		fmt.Printf("  %d. %s (%d этапов)\n", i+1, t.Name, t.StageCount)
	}
	fmt.Printf("\nВыберите тест (1-%d): ", len(tests))

	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)

	idx := 0
	for _, c := range input {
		if c >= '1' && c <= '9' {
			idx = int(c-'0') - 1
			break
		}
	}

	if idx < 0 || idx >= len(tests) {
		ui.PrintWarn("Неверный выбор")
		return nil
	}

	test, err := cl.GetTest(tests[idx].ID)
	if err != nil {
		ui.PrintErr(fmt.Sprintf("Ошибка загрузки теста: %v", err))
		return nil
	}

	ui.PrintOK(fmt.Sprintf("Тест: %s", test.Name))
	return test
}

func runTestInteractive(cl *client.Client, creds *config.Config, ep domain.ModelEndpoint, test *domain.TestTemplate, verbose bool) {
	fmt.Printf("\nЗапуск теста: %s (%d этапов)\n", test.Name, len(test.Stages))
	fmt.Println(strings.Repeat("─", 50))

	bm := benchmark.New(60*time.Second, nil)
	var stageResults []domain.StageResult
	totalTokens := 0
	start := time.Now()

	for i, stage := range test.Stages {
		pr := domain.ModelEndpoint{
			BaseURL:   ep.BaseURL,
			ModelName: ep.ModelName,
			Provider:  ep.Provider,
		}

		if verbose {
			fmt.Printf("\n%s\n", ui.S("══════════════════════════════════════", ui.Cyan))
			fmt.Printf("📋 Этап %d/%d: %s\n", i+1, len(test.Stages), stage.Name)
			fmt.Printf("📝 Категория: %s\n", stage.Category)
			fmt.Printf("%s\n", ui.S("────────── ПРОМПТ ──────────", ui.Yellow))
			fmt.Println(stage.Prompt)
			fmt.Printf("%s\n", ui.S("────────────────────────────", ui.Yellow))
		} else {
			fmt.Printf("\n📋 %s\n", stage.Name)
		}

		stageStart := time.Now()
		content, tokens, err := bm.RunPrompt(pr, stage.Prompt)
		stageTime := time.Since(stageStart).Seconds()

		if verbose && err == nil {
			fmt.Printf("%s\n", ui.S("────────── ОТВЕТ МОДЕЛИ ──────────", ui.Cyan))
			fmt.Println(content)
			fmt.Printf("%s\n", ui.S("──────────────────────────────────", ui.Cyan))
		}

		if err != nil {
			fmt.Printf("  %s %v\n", ui.S("❌", ui.Red), err)
			stageResults = append(stageResults, domain.StageResult{
				Name:     stage.Name,
				Category: stage.Category,
				Prompt:   stage.Prompt,
				Content:  content,
				Tokens:   tokens,
				Time:     stageTime,
			})
			continue
		}

		totalTokens += tokens

		var testResults []domain.TestCaseResult
		if stage.CodeTest != nil {
			fmt.Printf("  %s Прогон тестов...\n", ui.S("⚡", ui.Yellow))
			sbCfg := sandbox.Config{
				MaxCPUSeconds:  10,
				MaxMemoryMB:    512,
				MaxFileSizeKB:  100,
				NetworkBlocked: true,
			}
			sr := sandbox.Run(sbCfg, stage.CodeTest.Language, content, *stage.CodeTest)
			if sr.Error != "" {
				fmt.Printf("  %s %s\n", ui.S("❌", ui.Red), sr.Error)
			} else {
				testResults = sr.Results
				for _, tr := range sr.Results {
					if tr.Passed {
						fmt.Printf("  %s %s → %s\n", ui.S("✓", ui.Green), tr.Input, tr.Expected)
					} else {
						desc := tr.Error
						if desc == "" {
							desc = fmt.Sprintf("got: %s", tr.Got)
						}
						fmt.Printf("  %s %s → expected: %s, %s\n", ui.S("✗", ui.Red), tr.Input, tr.Expected, desc)
					}
				}
			}
		}

		stageResults = append(stageResults, domain.StageResult{
			Name:        stage.Name,
			Category:    stage.Category,
			Prompt:      stage.Prompt,
			Content:     content,
			Tokens:      tokens,
			Time:        stageTime,
			TestResults: testResults,
		})

		tps := float64(tokens) / stageTime
		color := ui.Green
		if tps < 10 {
			color = ui.Red
		} else if tps < 20 {
			color = ui.Yellow
		}

		fmt.Printf("  %s %d токенов за %s (%s%.1f tok/s%s)\n",
			ui.S("✓", ui.Green), tokens, ui.FmtDuration(stageTime), color, tps, ui.Reset)
	}

	elapsed := time.Since(start).Seconds()
	tps := float64(totalTokens) / elapsed
	if elapsed <= 0 {
		tps = 0
	}

	fmt.Println()
	fmt.Println(strings.Repeat("═", 50))
	fmt.Println()
	ui.PrintResult("Всего токенов", totalTokens)
	ui.PrintResult("Общее время", ui.FmtDuration(elapsed))
	ui.PrintResult("Средняя скорость", fmt.Sprintf("%.1f tok/s", tps))

	result := domain.TestResultSubmit{
		AgentID:    creds.AgentID,
		TestID:     test.ID,
		Stages:     stageResults,
		TotalTime:  elapsed,
		TotalToken: totalTokens,
	}

	fmt.Print("\nОтправка результатов... ")
	resp, err := cl.SubmitResult(result)
	if err != nil {
		fmt.Printf("%s %v\n", ui.S("❌", ui.Red), err)
		return
	}

	fmt.Printf("%s\n", ui.S("✓", ui.Green))
	ui.PrintResult("Общее качество", fmt.Sprintf("%.1f%%", resp.QualityScore))

	if len(resp.CategoryScores) > 1 {
		fmt.Println()
		fmt.Println("Оценки по категориям:")
		for _, c := range resp.CategoryScores {
			bar := ui.FmtPercent(c.Score, 10)
			fmt.Printf("  %-12s %s %5.0f%%\n", c.Category, bar, c.Score)
		}
	}

	fmt.Printf("\n%s Дашборд: %s/admin/\n", ui.S("🔗", ui.Cyan), creds.ServerURL)
}

func runTestQuiet(cl *client.Client, creds *config.Config, ep domain.ModelEndpoint, test *domain.TestTemplate) {
	bm := benchmark.New(60*time.Second, nil)
	var stageResults []domain.StageResult
	totalTokens := 0
	start := time.Now()

	for _, stage := range test.Stages {
		pr := domain.ModelEndpoint{
			BaseURL:   ep.BaseURL,
			ModelName: ep.ModelName,
			Provider:  ep.Provider,
		}

		content, tokens, err := bm.RunPrompt(pr, stage.Prompt)
		if err != nil {
			continue
		}
		totalTokens += tokens
		stageResults = append(stageResults, domain.StageResult{
			Name:     stage.Name,
			Category: stage.Category,
			Prompt:   stage.Prompt,
			Content:  content,
			Tokens:   tokens,
			Time:     time.Since(start).Seconds(),
		})
	}

	elapsed := time.Since(start).Seconds()
	result := domain.TestResultSubmit{
		AgentID:    creds.AgentID,
		TestID:     test.ID,
		Stages:     stageResults,
		TotalTime:  elapsed,
		TotalToken: totalTokens,
	}

	cl.SubmitResult(result)
}

func getMACHash() string {
	return "unknown"
}
