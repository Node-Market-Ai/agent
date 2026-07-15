package client

import (
	"bytes"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/nodemarket/agent/internal/domain"
)

type Client struct {
	serverURL     string
	apiKey        string
	http          *http.Client
	publicKeyPEM  string
}

func New(serverURL, apiKey string) *Client {
	return &Client{
		serverURL: strings.TrimRight(serverURL, "/"),
		apiKey:    apiKey,
		http:      &http.Client{},
	}
}

func (c *Client) SetPublicKey(pem string) {
	c.publicKeyPEM = pem
}

func (c *Client) FetchPublicKey() (string, error) {
	req, err := http.NewRequest("GET", c.serverURL+"/api/v1/key", nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch key: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var keyResp struct {
		PublicKey string `json:"public_key"`
	}
	if err := json.Unmarshal(body, &keyResp); err != nil {
		return "", fmt.Errorf("decode key response: %w", err)
	}

	c.publicKeyPEM = keyResp.PublicKey
	return keyResp.PublicKey, nil
}

func verifySignature(publicKeyPEM string, data []byte, signatureBase64 string) error {
	block, _ := pem.Decode([]byte(publicKeyPEM))
	if block == nil {
		return fmt.Errorf("failed to decode public key PEM")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse public key: %w", err)
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		return fmt.Errorf("not an RSA public key")
	}

	sig, err := hex.DecodeString(signatureBase64)
	if err != nil {
		// Try base64
		sig, err = base64.StdEncoding.DecodeString(signatureBase64)
		if err != nil {
			return fmt.Errorf("decode signature: %w", err)
		}
	}

	hash := sha256.Sum256(data)
	return rsa.VerifyPSS(rsaPub, crypto.SHA256, hash[:], sig, nil)
}

func computeHMAC(data []byte, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Client) Register(req domain.RegisterRequestV2) (*domain.RegisterResponseV2, error) {
	var resp domain.RegisterResponseV2
	if err := c.post("/api/v1/agent/register", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) ListTests() ([]domain.TestSummary, error) {
	req, err := http.NewRequest("GET", c.serverURL+"/api/v1/tests", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.authorize(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list tests: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("unauthorized: invalid API key")
	}

	var tests []domain.TestSummary
	if err := json.NewDecoder(resp.Body).Decode(&tests); err != nil {
		return nil, fmt.Errorf("decode tests: %w", err)
	}
	return tests, nil
}

func (c *Client) GetTest(id string) (*domain.TestTemplate, error) {
	req, err := http.NewRequest("GET", c.serverURL+"/api/v1/tests/"+id, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.authorize(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get test: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("test %s not found", id)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read test body: %w", err)
	}

	var test domain.TestTemplate
	if err := json.Unmarshal(body, &test); err != nil {
		return nil, fmt.Errorf("decode test: %w", err)
	}

	// Build canonical data (without hash/signature) for verification
	canonical := test
	canonical.Hash = ""
	canonical.Signature = ""
	canonicalData, _ := json.Marshal(canonical)

	// Verify SHA-256 hash
	if test.Hash != "" {
		h := sha256.Sum256(canonicalData)
		gotHash := hex.EncodeToString(h[:])
		if gotHash != test.Hash {
			return nil, fmt.Errorf("test integrity check failed: hash mismatch")
		}
	}

	// Verify RSA signature
	if test.Signature != "" && c.publicKeyPEM != "" {
		if err := verifySignature(c.publicKeyPEM, canonicalData, test.Signature); err != nil {
			return nil, fmt.Errorf("test signature verification failed: %w", err)
		}
	}

	return &test, nil
}

func (c *Client) SubmitResult(req domain.TestResultSubmit) (*domain.TestResultResponse, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal result: %w", err)
	}

	httpReq, err := http.NewRequest("POST", c.serverURL+"/api/v1/agent/result", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	c.authorize(httpReq)

	// HMAC result body with API key
	if c.apiKey != "" {
		hmacVal := computeHMAC(data, c.apiKey)
		httpReq.Header.Set("X-Result-HMAC", hmacVal)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("submit result: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var result domain.TestResultResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &result, nil
}

func (c *Client) ListTasks(language string, limit int, random bool) ([]domain.TestTask, error) {
	path := "/api/v1/tasks?limit=" + strconv.Itoa(limit)
	if language != "" {
		path += "&language=" + language
	}
	if random {
		path += "&random=true"
	}

	req, err := http.NewRequest("GET", c.serverURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.authorize(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer resp.Body.Close()

	var tasks []domain.TestTask
	if err := json.NewDecoder(resp.Body).Decode(&tasks); err != nil {
		return nil, fmt.Errorf("decode tasks: %w", err)
	}
	return tasks, nil
}

func (c *Client) Ping() error {
	var resp struct {
		ServerTime string `json:"server_time"`
	}
	return c.post("/api/v1/agent/ping", map[string]interface{}{
		"uptime_sec": 0,
	}, &resp)
}

func (c *Client) post(path string, body interface{}, out interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	req, err := http.NewRequest("POST", c.serverURL+path, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	c.authorize(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server %d: %s", resp.StatusCode, string(bodyBytes))
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func (c *Client) authorize(req *http.Request) {
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
}
