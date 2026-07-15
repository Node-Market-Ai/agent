package domain

type Provider string

const (
	ProviderOllama   Provider = "ollama"
	ProviderVLLM     Provider = "vllm"
	ProviderLMStudio Provider = "lm_studio"
	ProviderLLamaCPP Provider = "llama_cpp"
)

type ModelEndpoint struct {
	BaseURL   string
	ModelName string
	Provider  Provider
}

type BenchmarkResult struct {
	AgentID         string
	Model           string
	Provider        Provider
	TotalTokens     int
	TotalTime       float64
	TokensPerSecond float64
	QualityScore    float64
	Error           string
}

type RegistrationResponse struct {
	AgentID string `json:"agent_id"`
}

type BenchmarkPromptRequest struct {
	AgentID string
}

type RegistrationRequest struct {
	Model    string   `json:"model"`
	BaseURL  string   `json:"base_url"`
	Provider Provider `json:"provider"`
}

type BenchmarkResultRequest struct {
	AgentID         string   `json:"agent_id"`
	Model           string   `json:"model"`
	Provider        Provider `json:"provider"`
	TotalTokens     int      `json:"total_tokens"`
	TotalTime       float64  `json:"total_time"`
	TokensPerSecond float64  `json:"tokens_per_second"`
	QualityScore    float64  `json:"quality_score"`
	Error           string   `json:"error,omitempty"`
}

func NewBenchmarkResultRequest(agentID string, result BenchmarkResult) BenchmarkResultRequest {
	return BenchmarkResultRequest{
		AgentID:         agentID,
		Model:           result.Model,
		Provider:        result.Provider,
		TotalTokens:     result.TotalTokens,
		TotalTime:       result.TotalTime,
		TokensPerSecond: result.TokensPerSecond,
		QualityScore:    result.QualityScore,
		Error:           result.Error,
	}
}

type CheckType string

const (
	CheckKeyword     CheckType = "keyword"
	CheckMinLength   CheckType = "min_length"
	CheckRegex       CheckType = "regex"
	CheckExact       CheckType = "exact"
	CheckJSONValid   CheckType = "json_valid"
	CheckNotContains CheckType = "not_contains"
)

type Check struct {
	Type  CheckType `json:"type"`
	Value string    `json:"value"`
}

type TestCase struct {
	Input    string `json:"input"`
	Expected string `json:"expected"`
}

type CodeTest struct {
	Language  string     `json:"language"`
	Function  string     `json:"function"`
	SetupCode string     `json:"setup_code,omitempty"`
	TestCases []TestCase `json:"test_cases"`
	Timeout   int        `json:"timeout,omitempty"`
}

type Stage struct {
	Name     string    `json:"name"`
	Weight   float64   `json:"weight"`
	Prompt   string    `json:"prompt"`
	Checks   []Check   `json:"checks"`
	Category string    `json:"category,omitempty"`
	CodeTest *CodeTest `json:"code_test,omitempty"`
}

type TestTemplate struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Stages    []Stage `json:"stages"`
	Hash      string  `json:"hash,omitempty"`
	Signature string  `json:"signature,omitempty"`
}

type TestSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	StageCount int    `json:"stage_count"`
}

type StageMetrics struct {
	TTFTMs    float64 `json:"ttft_ms"`
	TPOTMs    float64 `json:"tpot_ms"`
	MemoryMB  float64 `json:"memory_mb"`
	CPUPercent float64 `json:"cpu_percent"`
}

type TestCaseResult struct {
	Input    string `json:"input"`
	Expected string `json:"expected"`
	Got      string `json:"got"`
	Passed   bool   `json:"passed"`
	Error    string `json:"error,omitempty"`
}

type StageResult struct {
	Name        string           `json:"name"`
	Category    string           `json:"category,omitempty"`
	Prompt      string           `json:"prompt"`
	Content     string           `json:"response"`
	Tokens      int              `json:"tokens"`
	Time        float64          `json:"time"`
	Metrics     *StageMetrics    `json:"metrics,omitempty"`
	TestResults []TestCaseResult `json:"test_results,omitempty"`
}

type TestResultSubmit struct {
	AgentID    string         `json:"agent_id"`
	TestID     string         `json:"test_id"`
	Stages     []StageResult  `json:"stages"`
	TotalTime  float64        `json:"total_time"`
	TotalToken int            `json:"total_tokens"`
}

type RegisterRequestV2 struct {
	Hostname string `json:"hostname"`
	MACHash  string `json:"mac_hash"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
}

type RegisterResponseV2 struct {
	AgentID string `json:"agent_id"`
	APIKey  string `json:"api_key"`
}

type CategoryScore struct {
	Category string  `json:"category"`
	Score    float64 `json:"score"`
}

type TestTask struct {
	ID         string     `json:"id"`
	Language   string     `json:"language"`
	Category   string     `json:"category"`
	Difficulty string     `json:"difficulty"`
	Prompt     string     `json:"prompt"`
	Signature  string     `json:"signature"`
	SetupCode  string     `json:"setup_code,omitempty"`
	TestCases  []TestCase `json:"test_cases"`
	Checks     []Check    `json:"checks,omitempty"`
	Timeout    int        `json:"timeout"`
	Weight     float64    `json:"weight"`
}

type TestResultResponse struct {
	ID              string          `json:"id"`
	AgentID         string          `json:"agent_id"`
	TestID          string          `json:"test_id"`
	TotalTokens     int             `json:"total_tokens"`
	TotalTime       float64         `json:"total_time"`
	TokensPerSecond float64         `json:"tokens_per_second"`
	QualityScore    float64         `json:"quality_score"`
	CategoryScores  []CategoryScore `json:"category_scores"`
	CreatedAt       string          `json:"created_at"`
}
