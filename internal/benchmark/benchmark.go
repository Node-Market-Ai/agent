package benchmark

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/nodemarket/agent/internal/domain"
)

var defaultPrompts = []string{
	"Explain the concept of recursion in programming with a practical example.",
	"Write a Python function that implements binary search and explain its time complexity.",
	"Translate the following to Russian: 'The quick brown fox jumps over the lazy dog.'",
	"Summarize the key differences between REST and GraphQL APIs in 3 sentences.",
	"Solve: 25 × 4 + 18 ÷ 3 − 7 = ? Show your step-by-step reasoning.",
}

var qualityKeywords = []string{
	"recursion",
	"binary",
	"быстрая",
	"REST",
	"10",
}

type PromptRepository interface {
	FetchPrompts(agentID string) ([]string, error)
}

type Runner struct {
	client     *http.Client
	promptRepo PromptRepository
	timeout    time.Duration
}

func New(timeout time.Duration, promptRepo PromptRepository) *Runner {
	return &Runner{
		client:     &http.Client{Timeout: timeout},
		promptRepo: promptRepo,
		timeout:    timeout,
	}
}

func (r *Runner) Run(ep domain.ModelEndpoint, agentID string) domain.BenchmarkResult {
	prompts := r.resolvePrompts(agentID)

	var responses []string
	totalTokens := 0
	start := time.Now()

	for _, prompt := range prompts {
		content, tokens, err := r.chatCompletion(ep, prompt)
		if err != nil {
			return domain.BenchmarkResult{
				AgentID:         agentID,
				Model:           ep.ModelName,
				Provider:        ep.Provider,
				TotalTokens:     totalTokens,
				TotalTime:       time.Since(start).Seconds(),
				TokensPerSecond: tokensPerSecond(totalTokens, time.Since(start).Seconds()),
				QualityScore:    scoreQuality(responses, len(prompts)),
				Error:           fmt.Sprintf("prompt failed: %v", err),
			}
		}
		responses = append(responses, content)
		totalTokens += tokens
	}

	elapsed := time.Since(start).Seconds()
	return domain.BenchmarkResult{
		AgentID:         agentID,
		Model:           ep.ModelName,
		Provider:        ep.Provider,
		TotalTokens:     totalTokens,
		TotalTime:       elapsed,
		TokensPerSecond: tokensPerSecond(totalTokens, elapsed),
		QualityScore:    scoreQuality(responses, len(prompts)),
	}
}

type MetricsResult struct {
	Content string
	Tokens  int
	TTFTMs  float64
	TPOTMs  float64
}

func (r *Runner) RunPrompt(ep domain.ModelEndpoint, prompt string) (string, int, error) {
	return r.chatCompletion(ep, prompt)
}

func (r *Runner) RunPromptWithMetrics(ep domain.ModelEndpoint, prompt string) (MetricsResult, error) {
	body := r.buildRequestBody(ep.ModelName, prompt)
	body["stream"] = true

	data, _ := json.Marshal(body)

	req, err := http.NewRequest("POST", ep.BaseURL+"/v1/chat/completions", bytes.NewReader(data))
	if err != nil {
		return MetricsResult{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := r.client.Do(req)
	if err != nil {
		return MetricsResult{}, fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return MetricsResult{}, fmt.Errorf("server %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var fullContent string
	tokenCount := 0

	decoder := NewSSEDecoder(resp.Body)
	for {
		event, err := decoder.Decode()
		if err != nil {
			break
		}

		if event.Data == "[DONE]" {
			break
		}

		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}

		if err := json.Unmarshal([]byte(event.Data), &chunk); err != nil {
			continue
		}

		if len(chunk.Choices) > 0 {
			fullContent += chunk.Choices[0].Delta.Content
		}

		if chunk.Usage != nil {
			tokenCount = chunk.Usage.CompletionTokens
		}
	}

	if tokenCount == 0 {
		tokenCount = estimateTokens(fullContent)
	}

	return MetricsResult{
		Content: fullContent,
		Tokens:  tokenCount,
		TPOTMs:  0,
	}, nil
}

type SSEEvent struct {
	Data string
}

type SSEDecoder struct {
	body   io.Reader
	buffer []byte
}

func NewSSEDecoder(body io.Reader) *SSEDecoder {
	return &SSEDecoder{body: body}
}

func (d *SSEDecoder) Decode() (*SSEEvent, error) {
	for {
		line, err := d.readLine()
		if err != nil {
			return nil, err
		}

		if len(line) == 0 {
			continue
		}

		if line[0] == ':' {
			continue
		}

		if len(line) > 5 && string(line[:5]) == "data:" {
			data := strings.TrimSpace(string(line[5:]))
			return &SSEEvent{Data: data}, nil
		}
	}
}

func (d *SSEDecoder) readLine() ([]byte, error) {
	for {
		if idx := bytes.IndexByte(d.buffer, '\n'); idx >= 0 {
			line := d.buffer[:idx]
			d.buffer = d.buffer[idx+1:]
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			return line, nil
		}

		tmp := make([]byte, 4096)
		n, err := d.body.Read(tmp)
		if n > 0 {
			d.buffer = append(d.buffer, tmp[:n]...)
		}
		if err != nil {
			if len(d.buffer) > 0 {
				line := d.buffer
				d.buffer = nil
				return line, nil
			}
			return nil, err
		}
	}
}

func estimateTokens(s string) int {
	return len(s) / 4
}

func (r *Runner) resolvePrompts(agentID string) []string {
	if r.promptRepo == nil {
		return defaultPrompts
	}

	fetched, err := r.promptRepo.FetchPrompts(agentID)
	if err != nil || len(fetched) == 0 {
		return defaultPrompts
	}
	return fetched
}

func (r *Runner) chatCompletion(ep domain.ModelEndpoint, prompt string) (string, int, error) {
	body := r.buildRequestBody(ep.ModelName, prompt)
	data, err := json.Marshal(body)
	if err != nil {
		return "", 0, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := r.client.Post(ep.BaseURL+"/v1/chat/completions", "application/json", bytes.NewReader(data))
	if err != nil {
		return "", 0, fmt.Errorf("request to %s: %w", ep.BaseURL, err)
	}
	defer resp.Body.Close()

	return r.parseChatResponse(resp.Body)
}

func (r *Runner) buildRequestBody(modelName, prompt string) map[string]interface{} {
	return map[string]interface{}{
		"model":       modelName,
		"messages":    []map[string]string{{"role": "user", "content": prompt}},
		"max_tokens":  256,
		"temperature": 0.0,
	}
}

func (r *Runner) parseChatResponse(body io.Reader) (string, int, error) {
	var raw struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(body).Decode(&raw); err != nil {
		return "", 0, fmt.Errorf("decode response: %w", err)
	}
	if len(raw.Choices) == 0 {
		return "", 0, fmt.Errorf("no choices in response")
	}

	tokens := 0
	if raw.Usage != nil {
		tokens = raw.Usage.CompletionTokens
	}
	return raw.Choices[0].Message.Content, tokens, nil
}

func tokensPerSecond(tokens int, seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}
	return float64(tokens) / seconds
}

func scoreQuality(responses []string, totalPrompts int) float64 {
	if len(responses) == 0 {
		return 0
	}

	correct := 0
	for i, resp := range responses {
		if i >= len(qualityKeywords) {
			break
		}
		if containsFold(resp, qualityKeywords[i]) {
			correct++
		}
	}

	return float64(correct) / float64(totalPrompts) * 100
}

func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}
