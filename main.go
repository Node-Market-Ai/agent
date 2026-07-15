package main

import (
	"fmt"
	"os"

	"github.com/nodemarket/agent/internal/cmd"
	"github.com/nodemarket/agent/internal/config"
	"github.com/nodemarket/agent/internal/ui"
)

const Version = "2.1.0"

func main() {
	cfg, err := config.Load()
	if err != nil && err != config.ErrNotConfigured {
		ui.PrintError(err)
		os.Exit(1)
	}

	if len(os.Args) < 2 {
		printHelp()
		return
	}

	cmd.CheckForUpdates(false)

	subcommand := os.Args[1]
	subargs := os.Args[2:]

	switch subcommand {
	case "init":
		cmd.InitCLI()
	case "provider":
		if len(subargs) < 1 {
			fmt.Println("Usage: nodemarket provider <init|start|stop|status>")
			return
		}
		switch subargs[0] {
		case "init":
			cmd.ProviderInitCLI()
		case "start":
			cmd.ProviderStartCLI(cfg, subargs[1:])
		case "start-daemon":
			cmd.ProviderStartDaemon(subargs[1:])
		case "stop":
			cmd.ProviderStopCLI()
		case "status":
			cmd.ProviderStatusCLI()
		default:
			fmt.Printf("Unknown provider command: %s\n", subargs[0])
		}
	case "status":
		if cfg == nil || !cfg.IsConfigured() {
			ui.PrintError(config.ErrNotConfigured)
			os.Exit(1)
		}
		cmd.StatusCLI(cfg)
	case "test":
		if cfg == nil || !cfg.IsConfigured() {
			ui.PrintError(config.ErrNotConfigured)
			os.Exit(1)
		}
		cmd.TestCLI(cfg, subargs)
	case "daemon":
		if cfg == nil || !cfg.IsConfigured() {
			ui.PrintError(config.ErrNotConfigured)
			os.Exit(1)
		}
		cmd.DaemonCLI(cfg, subargs)
	case "logs":
		if cfg == nil || !cfg.IsConfigured() {
			ui.PrintError(config.ErrNotConfigured)
			os.Exit(1)
		}
		tail := false
		for _, a := range subargs {
			if a == "--tail" || a == "-f" {
				tail = true
			}
		}
		cmd.LogsCLI(cfg, tail)
	case "help", "--help", "-h":
		printHelp()
	case "connect":
		cmd.InitCLI()
	default:
		fmt.Printf("Неизвестная команда: %s\n\n", subcommand)
		printHelp()
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Printf("%s v%s\n\n", ui.S("NodeMarket Agent", ui.Bold), Version)
	fmt.Println("Usage:")
	fmt.Println("  init                  Setup wizard (API key, model)")
	fmt.Println("  test [flags]          Run benchmarks")
	fmt.Println("    --full              Full benchmark (all tasks)")
	fmt.Println("    --lang <language>   Specific language (go, python, java...)")
	fmt.Println("    --quick             Quick evaluation (2 tasks per language)")
	fmt.Println("    --custom            Custom selection")
	fmt.Println("    --id <test-id>      Specific template")
	fmt.Println("    -v, --verbose       Show prompts and responses")
	fmt.Println("  daemon [start|stop]   Run in background")
	fmt.Println("  status                Show agent status")
	fmt.Println("  logs [--tail,-f]      View logs")
	fmt.Println()
	fmt.Println("  provider init         Set up as model provider")
	fmt.Println("  provider start        Start provider mode")
	fmt.Println("    --api-key <key>     Provider API key (from dashboard)")
	fmt.Println("    --model <name>      Model name (e.g. gemma3:270m)")
	fmt.Println("    --public-ip <ip>    HTTP mode (white IP)")
	fmt.Println("    --daemon            Run in background")
	fmt.Println("  provider stop         Stop provider daemon")
	fmt.Println("  provider status       Show provider status")
	fmt.Println()
	fmt.Println("  help                  Show this message")
}
