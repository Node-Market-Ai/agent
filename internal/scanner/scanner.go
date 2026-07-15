package scanner

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nodemarket/agent/internal/domain"
)

var knownEndpoints = []struct {
	Provider domain.Provider
	BaseURL  string
}{
	{Provider: domain.ProviderOllama, BaseURL: "http://localhost:11434"},
	{Provider: domain.ProviderVLLM, BaseURL: "http://localhost:8000"},
	{Provider: domain.ProviderLMStudio, BaseURL: "http://localhost:1234"},
	{Provider: domain.ProviderLLamaCPP, BaseURL: "http://localhost:8080"},
}

type Scanner struct {
	client  *http.Client
	timeout time.Duration
}

func New(timeout time.Duration) *Scanner {
	return &Scanner{
		client:  &http.Client{Timeout: timeout},
		timeout: timeout,
	}
}

func (s *Scanner) Scan() []domain.ModelEndpoint {
	var found []domain.ModelEndpoint

	for _, ep := range knownEndpoints {
		endpoints, err := s.scanEndpoint(ep.Provider, ep.BaseURL)
		if err != nil {
			continue
		}
		found = append(found, endpoints...)
	}

	return found
}

func (s *Scanner) scanEndpoint(provider domain.Provider, baseURL string) ([]domain.ModelEndpoint, error) {
	resp, err := s.client.Get(baseURL + "/v1/models")
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", baseURL, err)
	}
	defer resp.Body.Close()

	return s.parseModelsResponse(resp.Body, provider, baseURL)
}

func (s *Scanner) parseModelsResponse(body io.Reader, provider domain.Provider, baseURL string) ([]domain.ModelEndpoint, error) {
	var response struct {
		Data   []dataModel   `json:"data"`
		Models []modelsModel `json:"models"`
	}

	if err := json.NewDecoder(body).Decode(&response); err != nil {
		return nil, fmt.Errorf("decode response from %s: %w", baseURL, err)
	}

	switch {
	case len(response.Data) > 0:
		return endpointsFromData(response.Data, provider, baseURL), nil
	case len(response.Models) > 0:
		return endpointsFromModels(response.Models, provider, baseURL), nil
	default:
		return endpointUnknown(provider, baseURL), nil
	}
}

type dataModel struct {
	ID string `json:"id"`
}

type modelsModel struct {
	Model string `json:"model"`
}

func endpointsFromData(items []dataModel, provider domain.Provider, baseURL string) []domain.ModelEndpoint {
	endpoints := make([]domain.ModelEndpoint, 0, len(items))
	for _, item := range items {
		name := item.ID
		if name == "" {
			name = "unknown"
		}
		endpoints = append(endpoints, domain.ModelEndpoint{
			BaseURL:   baseURL,
			ModelName: name,
			Provider:  provider,
		})
	}
	return endpoints
}

func endpointsFromModels(items []modelsModel, provider domain.Provider, baseURL string) []domain.ModelEndpoint {
	endpoints := make([]domain.ModelEndpoint, 0, len(items))
	for _, item := range items {
		name := item.Model
		if name == "" {
			name = "unknown"
		}
		endpoints = append(endpoints, domain.ModelEndpoint{
			BaseURL:   baseURL,
			ModelName: name,
			Provider:  provider,
		})
	}
	return endpoints
}

func endpointUnknown(provider domain.Provider, baseURL string) []domain.ModelEndpoint {
	return []domain.ModelEndpoint{{
		BaseURL:   baseURL,
		ModelName: "unknown",
		Provider:  provider,
	}}
}
