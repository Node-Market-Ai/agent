# NodeMarket Agent

CLI tool for benchmarking LLMs and running as a model provider on the NodeMarket marketplace.

## Features

- **Benchmark** — evaluate local LLMs (Ollama, vLLM, LM Studio, llama.cpp) across 100+ tasks (coding, logic, NLU, multitask, file processing)
- **Provider** — connect your local model to the marketplace via WebSocket tunnel (no public IP needed)
- **Daemon** — background mode for scheduled benchmarks, ping/uptime monitoring, and auto-updates
- **Secure** — HMAC-signed results, RSA-verified test templates, agent authentication

## Quick Start

```bash
# Download
curl -L https://github.com/Node-Market-Ai/agent/releases/latest/download/nodemarket-agent-linux-amd64 -o nodemarket-agent
chmod +x nodemarket-agent

# Setup
./nodemarket-agent init

# Run quick benchmark
./nodemarket-agent test --quick

# Run as model provider
./nodemarket-agent provider start --api-key <key> --model qwen2.5:30b --server https://your-server.com
```

## Commands

| Command | Description |
|---------|-------------|
| `init` | Setup wizard (email, model, registration) |
| `test --quick` | Quick benchmark (16 random tasks) |
| `test --full` | Full benchmark (all tasks) |
| `test --lang go` | Test specific language |
| `provider start` | Start provider mode (WebSocket → Ollama proxy) |
| `provider start --daemon` | Run provider in background |
| `provider stop` | Stop provider daemon |
| `provider status` | Show provider status |
| `daemon start` | Run benchmark daemon in background |
| `status` | Show agent status |
| `logs --tail` | View logs |

## Configuration

Config file at `~/.nodemarket/config.json`:

```json
{
  "server_url": "http://localhost:3001",
  "email": "user@example.com",
  "agent_id": "...",
  "api_key": "...",
  "model": { "name": "qwen2.5:7b", "provider": "ollama" }
}
```

## Build from Source

```bash
git clone https://github.com/Node-Market-Ai/agent.git
cd agent
go build -o nodemarket-agent .
```

## License

MIT
