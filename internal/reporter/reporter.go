package reporter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/nodemarket/agent/internal/domain"
)

type Reporter struct {
	serverURL string
	client    *http.Client
}

func New(serverURL string) *Reporter {
	return &Reporter{
		serverURL: strings.TrimRight(serverURL, "/"),
		client:    &http.Client{},
	}
}

func (r *Reporter) Register(req domain.RegistrationRequest) (domain.RegistrationResponse, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return domain.RegistrationResponse{}, fmt.Errorf("marshal registration: %w", err)
	}

	resp, err := r.client.Post(r.serverURL+"/api/agent/register", "application/json", bytes.NewReader(data))
	if err != nil {
		return domain.RegistrationResponse{}, fmt.Errorf("register request: %w", err)
	}
	defer resp.Body.Close()

	return r.parseRegistration(resp.Body)
}

func (r *Reporter) parseRegistration(body io.Reader) (domain.RegistrationResponse, error) {
	var rr domain.RegistrationResponse
	if err := json.NewDecoder(body).Decode(&rr); err != nil {
		return domain.RegistrationResponse{}, fmt.Errorf("decode registration: %w", err)
	}
	if rr.AgentID == "" {
		return domain.RegistrationResponse{}, fmt.Errorf("empty agent_id in response")
	}
	return rr, nil
}

func (r *Reporter) SendResult(agentID string, result domain.BenchmarkResult) error {
	payload := domain.NewBenchmarkResultRequest(agentID, result)
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}

	resp, err := r.client.Post(r.serverURL+"/api/agent/result", "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("send result: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned status %d", resp.StatusCode)
	}
	return nil
}

func (r *Reporter) FetchPrompts(agentID string) ([]string, error) {
	url := fmt.Sprintf("%s/api/benchmark/prompts?agent_id=%s", r.serverURL, agentID)
	resp, err := r.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch prompts: %w", err)
	}
	defer resp.Body.Close()

	return r.parsePrompts(resp.Body)
}

func (r *Reporter) parsePrompts(body io.Reader) ([]string, error) {
	var prompts []string
	if err := json.NewDecoder(body).Decode(&prompts); err != nil {
		return nil, fmt.Errorf("decode prompts: %w", err)
	}
	return prompts, nil
}
