package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/nodemarket/agent/internal/config"
	"github.com/nodemarket/agent/internal/ui"
)

func providerDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".nodemarket")
}

func providerPIDFile() string {
	return filepath.Join(providerDir(), "provider.pid")
}

func providerLogFile() string {
	return filepath.Join(providerDir(), "provider.log")
}

func readProviderPID() int {
	data, err := os.ReadFile(providerPIDFile())
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid
}

func ProviderInitCLI() {
	reader := bufio.NewReader(os.Stdin)

	fmt.Println("╔═══════════════════════════════════╗")
	fmt.Println("║  NodeMarket Provider Setup        ║")
	fmt.Println("╚═══════════════════════════════════╝")
	fmt.Println()

	fmt.Print("Do you have a public/white IP? (y/N): ")
	hasIP, _ := reader.ReadString('\n')
	hasIP = strings.TrimSpace(strings.ToLower(hasIP))

	fmt.Print("Enter model name (e.g. gemma3:270m): ")
	model, _ := reader.ReadString('\n')
	model = strings.TrimSpace(model)

	if model == "" {
		ui.PrintError(fmt.Errorf("model name is required"))
		return
	}

	if hasIP == "y" || hasIP == "yes" {
		fmt.Print("Enter your public IP: ")
		ip, _ := reader.ReadString('\n')
		ip = strings.TrimSpace(ip)

		fmt.Print("Enter Ollama port [11434]: ")
		portStr, _ := reader.ReadString('\n')
		portStr = strings.TrimSpace(portStr)
		if portStr == "" {
			portStr = "11434"
		}

		fmt.Println()
		fmt.Println("✓ HTTP provider mode")
		fmt.Printf("  Register in admin dashboard:\n")
		fmt.Printf("  Name:     %s\n", model)
		fmt.Printf("  Type:     http\n")
		fmt.Printf("  Base URL: http://%s:%s\n", ip, portStr)
		fmt.Printf("  Models:   %s\n", model)
		fmt.Println()
		fmt.Println("Run: nodemarket provider start --model", model, "--public-ip", ip)
	} else {
		fmt.Println()
		fmt.Println("✓ WebSocket provider mode")
		fmt.Println("  Get API key from admin dashboard, then run:")
		fmt.Println()
		fmt.Printf("  nodemarket provider start --api-key <key> --model %s\n", model)
	}
}

func ProviderStartCLI(cfg *config.Config, args []string) {
	var apiKey, model, publicIP, server, ollamaURL string
	daemon := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--api-key":
			if i+1 < len(args) {
				apiKey = args[i+1]
				i++
			}
		case "--model":
			if i+1 < len(args) {
				model = args[i+1]
				i++
			}
		case "--public-ip":
			if i+1 < len(args) {
				publicIP = args[i+1]
				i++
			}
		case "--server":
			if i+1 < len(args) {
				server = args[i+1]
				i++
			}
		case "--ollama-url":
			if i+1 < len(args) {
				ollamaURL = args[i+1]
				i++
			}
		case "--daemon":
			daemon = true
		}
	}

	if apiKey == "" {
		apiKey = os.Getenv("NODEMARKET_API_KEY")
	}
	if model == "" {
		model = os.Getenv("NODEMARKET_MODEL")
	}
	if server == "" {
		server = "http://localhost:3001"
	}
	if ollamaURL == "" {
		ollamaURL = "http://localhost:11434"
	}

	if apiKey == "" {
		ui.PrintError(fmt.Errorf("api-key required (--api-key or NODEMARKET_API_KEY)"))
		return
	}
	if model == "" {
		ui.PrintError(fmt.Errorf("model required (--model or NODEMARKET_MODEL)"))
		return
	}

	if daemon {
		providerDaemonStart(apiKey, model, server, ollamaURL)
		return
	}

	if publicIP != "" {
		runProviderHTTP(publicIP, model)
	} else {
		runProviderWS(server, apiKey, model, ollamaURL)
	}
}

func runProviderHTTP(ip, model string) {
	fmt.Printf("✓ HTTP provider: %s at http://%s:11434\n", model, ip)
	fmt.Println("  Configure this as a gateway provider in admin dashboard")
	fmt.Println("  Press Ctrl+C to stop.")
	select {}
}

func runProviderWS(serverURL, apiKey, model, ollamaURL string) {
	log.Println("Connecting to " + serverURL + " ...")

	wsURL := strings.Replace(serverURL, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL = strings.TrimRight(wsURL, "/") + "/ws/provider"

	ctx := context.Background()

	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		log.Printf("WS dial: %v", err)
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "bye")

	// Auth
	sendWS(conn, map[string]interface{}{
		"type": "auth",
		"payload": map[string]string{
			"api_key":    apiKey,
			"model_name": model,
			"version":    "1.0.0",
		},
	})

	// Wait for auth_ok
	_, data, err := conn.Read(ctx)
	if err != nil {
		log.Printf("auth failed: %v", err)
		return
	}
	var authResp struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	json.Unmarshal(data, &authResp)
	if authResp.Type != "auth_ok" {
		log.Printf("auth failed: %s", string(data))
		return
	}
	log.Printf("Provider connected: %s", model)

	// Ping loop
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			sendWS(conn, map[string]string{"type": "ping"})
		}
	}()

	// Main message loop
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			log.Printf("WS disconnected: %v", err)
			return
		}

		var msg struct {
			Type      string          `json:"type"`
			RequestID string          `json:"request_id"`
			Payload   json.RawMessage `json:"payload"`
		}
		if err := json.Unmarshal(data, &msg); err != nil {
			log.Printf("bad message: %v", err)
			continue
		}

		switch msg.Type {
		case "chat_request":
			go handleChatRequest(conn, msg.RequestID, msg.Payload, ollamaURL, model)
		case "ping":
			sendWS(conn, map[string]string{"type": "pong"})
		}
	}
}

func handleChatRequest(conn *websocket.Conn, requestID string, payload json.RawMessage, ollamaURL, model string) {
	var req struct {
		Model       string          `json:"model"`
		Messages    json.RawMessage `json:"messages"`
		Stream      bool            `json:"stream"`
		Temperature float64         `json:"temperature"`
		MaxTokens   int             `json:"max_tokens"`
		ClientName  string          `json:"client_name"`
	}
	json.Unmarshal(payload, &req)

	var msgs []interface{}
	json.Unmarshal(req.Messages, &msgs)
	msgCount := len(msgs)

	clientInfo := req.ClientName
	if clientInfo == "" {
		clientInfo = "anonymous"
	}

	requestStart := time.Now()
	log.Printf("📥 Request [%s] from %s (%d messages)", requestID[:8], clientInfo, msgCount)

	ollamaReq := map[string]interface{}{
		"model":    model,
		"messages": req.Messages,
		"stream":   true,
	}
	if req.Temperature > 0 {
		ollamaReq["options"] = map[string]float64{"temperature": req.Temperature}
	}

	body, _ := json.Marshal(ollamaReq)

	httpResp, err := http.Post(ollamaURL+"/api/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		sendWSError(conn, requestID, fmt.Sprintf("ollama: %v", err))
		return
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != 200 {
		respBody, _ := io.ReadAll(httpResp.Body)
		sendWSError(conn, requestID, fmt.Sprintf("ollama: %s", string(respBody)))
		return
	}

	var fullContent strings.Builder
	scanner := bufio.NewScanner(httpResp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var ollamaResp struct {
			Done    bool   `json:"done"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(line, &ollamaResp); err != nil {
			continue
		}

		if ollamaResp.Message.Content != "" {
			chunkPayload, _ := json.Marshal(map[string]interface{}{
				"content": ollamaResp.Message.Content,
				"done":    false,
			})
			sendWS(conn, map[string]interface{}{
				"type":       "chat_chunk",
				"request_id": requestID,
				"payload":    json.RawMessage(chunkPayload),
			})
			fullContent.WriteString(ollamaResp.Message.Content)
		}

		if ollamaResp.Done {
			elapsed := time.Since(requestStart)
			tokens := len(fullContent.String()) / 4
			donePayload, _ := json.Marshal(map[string]interface{}{
				"model":             model,
				"prompt_tokens":     tokens,
				"completion_tokens": tokens,
				"total_tokens":      tokens * 2,
			})
			sendWS(conn, map[string]interface{}{
				"type":       "chat_done",
				"request_id": requestID,
				"payload":    json.RawMessage(donePayload),
			})
			log.Printf("📤 Completed [%s]: %d tokens in %.1fs", requestID[:8], tokens*2, elapsed.Seconds())
		}
	}
}

func sendWS(conn *websocket.Conn, v interface{}) {
	data, _ := json.Marshal(v)
	conn.Write(context.Background(), websocket.MessageText, data)
}

func sendWSError(conn *websocket.Conn, requestID, message string) {
	errPayload, _ := json.Marshal(map[string]string{"message": message})
	sendWS(conn, map[string]interface{}{
		"type":       "chat_error",
		"request_id": requestID,
		"payload":    json.RawMessage(errPayload),
	})
}

// === Provider Daemon ===

func providerDaemonStart(apiKey, model, server, ollamaURL string) {
	pidPath := providerPIDFile()

	if pid := readProviderPID(); pid > 0 {
		if proc, _ := os.FindProcess(pid); proc != nil {
			ui.PrintWarn(fmt.Sprintf("Provider daemon already running (PID: %d)", pid))
			return
		}
	}

	exe, _ := os.Executable()
	args := []string{"provider", "start-daemon",
		"--api-key", apiKey,
		"--model", model,
		"--server", server,
		"--ollama-url", ollamaURL,
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout = nil
	cmd.Stderr = nil

	if err := cmd.Start(); err != nil {
		ui.PrintError(fmt.Errorf("failed to start provider daemon: %w", err))
		return
	}

	pid := cmd.Process.Pid
	os.MkdirAll(providerDir(), 0700)
	os.WriteFile(pidPath, []byte(fmt.Sprintf("%d", pid)), 0644)

	ui.PrintOK(fmt.Sprintf("Provider daemon started (PID: %d)", pid))
	fmt.Printf("  Log: %s\n", providerLogFile())
}

func ProviderStartDaemon(args []string) {
	var apiKey, model, server, ollamaURL string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--api-key":
			if i+1 < len(args) {
				apiKey = args[i+1]
				i++
			}
		case "--model":
			if i+1 < len(args) {
				model = args[i+1]
				i++
			}
		case "--server":
			if i+1 < len(args) {
				server = args[i+1]
				i++
			}
		case "--ollama-url":
			if i+1 < len(args) {
				ollamaURL = args[i+1]
				i++
			}
		}
	}

	logFile := providerLogFile()
	os.MkdirAll(providerDir(), 0700)

	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "log file: %v\n", err)
		return
	}
	defer f.Close()

	log.SetOutput(f)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		log.Println("Provider daemon shutting down...")
		os.Exit(0)
	}()

	log.Printf("Provider daemon started: model=%s server=%s ollama=%s\n", model, server, ollamaURL)

	runProviderWS(server, apiKey, model, ollamaURL)
}

func ProviderStopCLI() {
	pidPath := providerPIDFile()
	pid := readProviderPID()
	if pid == 0 {
		ui.PrintWarn("Provider daemon is not running")
		return
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		os.Remove(pidPath)
		ui.PrintWarn("Process not found")
		return
	}

	proc.Signal(os.Interrupt)
	time.Sleep(500 * time.Millisecond)
	proc.Kill()
	os.Remove(pidPath)
	ui.PrintOK("Provider daemon stopped")
}

func ProviderStatusCLI() {
	pid := readProviderPID()
	if pid == 0 {
		fmt.Printf("Status: %s\n", ui.S("stopped", ui.Red))
		return
	}

	if proc, _ := os.FindProcess(pid); proc != nil {
		fmt.Printf("Status: %s\n", ui.S("running", ui.Green))
		fmt.Printf("  PID:  %d\n", pid)
		fmt.Printf("  Log:  %s\n", providerLogFile())
		if fi, _ := os.Stat(providerPIDFile()); fi != nil {
			uptime := time.Since(fi.ModTime()).Round(time.Second)
			fmt.Printf("  Upt:  %s\n", uptime.String())
		}
	} else {
		fmt.Printf("Status: %s\n", ui.S("stopped (stale pid file)", ui.Yellow))
		os.Remove(providerPIDFile())
	}
}
