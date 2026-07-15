package runner

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nodemarket/agent/internal/benchmark"
	"github.com/nodemarket/agent/internal/client"
	"github.com/nodemarket/agent/internal/credential"
	"github.com/nodemarket/agent/internal/domain"
	"github.com/nodemarket/agent/internal/scanner"
)

type Runner struct {
	serverURL     string
	benchTimeout  time.Duration
	scanTimeout   time.Duration
	selectedTest  string
}

func New(serverURL string, scanTimeout, benchTimeout time.Duration, selectedTest string) *Runner {
	return &Runner{
		serverURL:    serverURL,
		scanTimeout:  scanTimeout,
		benchTimeout: benchTimeout,
		selectedTest: selectedTest,
	}
}

func (r *Runner) Run() error {
	ep := r.scanModel()
	if ep == nil {
		return fmt.Errorf("no local model found")
	}

	creds, cl := r.resolveCredentials(*ep)
	if creds == nil {
		return nil
	}

	test := r.selectTest(cl)
	if test == nil {
		return nil
	}

	r.runTest(cl, *creds, *ep, test)
	return nil
}

func (r *Runner) scanModel() *domain.ModelEndpoint {
	fmt.Println("Scanning for local AI models...")
	s := scanner.New(r.scanTimeout)
	endpoints := s.Scan()

	if len(endpoints) == 0 {
		fmt.Println("  No local models found.")
		fmt.Println("  Make sure Ollama, vLLM, LM Studio, or llama.cpp is running.")
		fmt.Println("  Default ports: 11434, 8000, 1234, 8080")
		return nil
	}

	fmt.Printf("  Found: %s (%s) @ %s\n", endpoints[0].ModelName, endpoints[0].Provider, endpoints[0].BaseURL)
	selected := endpoints[0]
	if len(endpoints) > 1 {
		fmt.Printf("  Using first: %s\n", selected.ModelName)
	}
	return &selected
}

func (r *Runner) resolveCredentials(ep domain.ModelEndpoint) (*credential.Credential, *client.Client) {
	store := credential.New()
	creds, err := store.Load(r.serverURL)
	if err != nil {
		fmt.Println("\nNot registered. Registering with NodeMarket...")

		hostname, _ := os.Hostname()
		cl := client.New(r.serverURL, "")
		resp, err := cl.Register(domain.RegisterRequestV2{
			Hostname: hostname,
			MACHash:  getMACHash(),
			Model:    ep.ModelName,
			Provider: string(ep.Provider),
		})
		if err != nil {
			fmt.Printf("  Registration failed: %v\n", err)
			fmt.Println("  Continuing in offline mode.")
			return nil, nil
		}

		creds = &credential.Credential{
			ServerURL: r.serverURL,
			AgentID:   resp.AgentID,
			APIKey:    resp.APIKey,
		}
		store.Save(r.serverURL, *creds)
		fmt.Printf("  Registered! Agent ID: %s\n", resp.AgentID)
		fmt.Printf("  API Key saved to ~/.nodemarket/credentials.json\n")

		cl = client.New(r.serverURL, resp.APIKey)
		return creds, cl
	}

	fmt.Printf("Agent: %s\n", creds.AgentID)
	cl := client.New(r.serverURL, creds.APIKey)
	return creds, cl
}

func (r *Runner) selectTest(cl *client.Client) *domain.TestTemplate {
	tests, err := cl.ListTests()
	if err != nil {
		fmt.Printf("  Failed to list tests: %v\n", err)
		return nil
	}

	if len(tests) == 0 {
		fmt.Println("  No tests available on server.")
		return nil
	}

	if r.selectedTest != "" {
		for _, t := range tests {
			if t.ID == r.selectedTest {
				test, err := cl.GetTest(t.ID)
				if err != nil {
					fmt.Printf("  Failed to get test: %v\n", err)
					return nil
				}
				return test
			}
		}
		fmt.Printf("  Test '%s' not found.\n", r.selectedTest)
		return nil
	}

	fmt.Println("\nAvailable tests:")
	for i, t := range tests {
		fmt.Printf("  %d. %s (%d stages)\n", i+1, t.Name, t.StageCount)
	}

	fmt.Print("\nSelect test (1-" + fmt.Sprintf("%d", len(tests)) + "): ")
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)

	idx := 0
	for i, c := range input {
		if c >= '1' && c <= '9' {
			idx = int(c-'0') - 1
			_ = i
			break
		}
	}
	if idx < 0 || idx >= len(tests) {
		fmt.Println("Invalid selection.")
		return nil
	}

	test, err := cl.GetTest(tests[idx].ID)
	if err != nil {
		fmt.Printf("  Failed to get test: %v\n", err)
		return nil
	}
	return test
}

func (r *Runner) runTest(cl *client.Client, creds credential.Credential, ep domain.ModelEndpoint, test *domain.TestTemplate) {
	fmt.Printf("\nRunning test: %s (%d stages)\n", test.Name, len(test.Stages))
	fmt.Println(strings.Repeat("─", 50))

	bm := benchmark.New(r.benchTimeout, nil)
	var stageResults []domain.StageResult
	totalTokens := 0
	start := time.Now()

	for i, stage := range test.Stages {
		fmt.Printf("\nStage %d/%d: %s\n", i+1, len(test.Stages), stage.Name)
		fmt.Printf("  Prompt: %s\n", truncate(stage.Prompt, 80))

		pr := domain.ModelEndpoint{
			BaseURL:   ep.BaseURL,
			ModelName: ep.ModelName,
			Provider:  ep.Provider,
		}

		stageStart := time.Now()
		content, tokens, err := bm.RunPrompt(pr, stage.Prompt)
		stageTime := time.Since(stageStart).Seconds()

		if err != nil {
			fmt.Printf("  ✗ Failed: %v\n", err)
			stageResults = append(stageResults, domain.StageResult{
				Name:     stage.Name,
				Category: stage.Category,
				Prompt:   stage.Prompt,
				Time:     stageTime,
			})
			continue
		}

		totalTokens += tokens

		stageResults = append(stageResults, domain.StageResult{
			Name:     stage.Name,
			Category: stage.Category,
			Prompt:   stage.Prompt,
			Content:  content,
			Tokens:   tokens,
			Time:     stageTime,
		})

		fmt.Printf("  Tokens: %d | Time: %.1fs | Speed: %.1f tok/s\n", tokens, stageTime, float64(tokens)/stageTime)
		fmt.Printf("  Response: %s\n", truncate(content, 120))
	}

	elapsed := time.Since(start).Seconds()
	tps := float64(totalTokens) / elapsed
	if elapsed <= 0 {
		tps = 0
	}

	fmt.Println(strings.Repeat("─", 50))
	fmt.Printf("\nTest complete!\n")
	fmt.Printf("  Total tokens: %d\n", totalTokens)
	fmt.Printf("  Total time: %.1fs\n", elapsed)
	fmt.Printf("  Speed: %.1f tok/s\n", tps)

	result := domain.TestResultSubmit{
		AgentID:    creds.AgentID,
		TestID:     test.ID,
		Stages:     stageResults,
		TotalTime:  elapsed,
		TotalToken: totalTokens,
	}

	fmt.Print("\nSubmitting results... ")
	resp, err := cl.SubmitResult(result)
	if err != nil {
		fmt.Printf("✗ %v\n", err)
		fmt.Println("  Results saved locally.")
		return
	}

	fmt.Println("✓")
	fmt.Printf("  Общее качество: %.1f%%\n", resp.QualityScore)
	fmt.Printf("  Средняя скорость: %.1f tok/s\n", resp.TokensPerSecond)
	fmt.Println()

	if len(resp.CategoryScores) > 1 {
		fmt.Println("  Оценки по категориям:")
		for _, c := range resp.CategoryScores {
			bar := bars(c.Score)
			fmt.Printf("    %-12s %s %5.0f%%\n", c.Category, bar, c.Score)
		}
		fmt.Println()
	}

	fmt.Printf("  View at: %s/admin/\n", r.serverURL)
}

func bars(score float64) string {
	n := int(score / 10)
	s := ""
	for i := 0; i < 10; i++ {
		if i < n {
			s += "█"
		} else {
			s += "░"
		}
	}
	return s
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

func getMACHash() string {
	return "unknown"
}
