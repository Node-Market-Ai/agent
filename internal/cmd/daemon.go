package cmd

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nodemarket/agent/internal/client"
	"github.com/nodemarket/agent/internal/config"
	"github.com/nodemarket/agent/internal/ui"
)

func DaemonCLI(cfg *config.Config, args []string) {
	if len(args) == 0 {
		fmt.Printf("Использование: nodemarket daemon [start|stop|status]\n")
		return
	}

	switch args[0] {
	case "start":
		daemonStart(cfg)
	case "stop":
		daemonStop(cfg)
	case "status":
		daemonStatus(cfg)
	case "run":
		RunDaemon(cfg)
	default:
		fmt.Printf("Неизвестная команда: %s. Используйте: start, stop, status\n", args[0])
	}
}

func daemonStart(cfg *config.Config) {
	pidPath := cfg.PIDFile()

	if data, err := os.ReadFile(pidPath); err == nil {
		pid := parsePID(string(data))
		if proc, _ := os.FindProcess(pid); proc != nil {
			ui.PrintWarn(fmt.Sprintf("Демон уже запущен (PID: %d)", pid))
			return
		}
	}

	// Fork процесса в фоне
	exe, _ := os.Executable()
	cmd := exec.Command(exe, "daemon", "run")
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = nil

	if err := cmd.Start(); err != nil {
		ui.PrintError(fmt.Errorf("не удалось запустить демон: %w", err))
		return
	}

	pid := cmd.Process.Pid
	os.WriteFile(pidPath, []byte(fmt.Sprintf("%d", pid)), 0644)

	ui.PrintOK(fmt.Sprintf("Демон запущен (PID: %d)", pid))
	fmt.Printf("  Лог: %s\n", cfg.DaemonLogFile())
}

func daemonStop(cfg *config.Config) {
	pidPath := cfg.PIDFile()
	data, err := os.ReadFile(pidPath)
	if err != nil {
		ui.PrintWarn("Демон не запущен")
		return
	}

	pid := parsePID(string(data))
	proc, err := os.FindProcess(pid)
	if err != nil {
		os.Remove(pidPath)
		ui.PrintWarn("Процесс не найден")
		return
	}

	proc.Signal(os.Interrupt)
	time.Sleep(500 * time.Millisecond)
	proc.Kill()
	os.Remove(pidPath)
	ui.PrintOK("Демон остановлен")
}

func daemonStatus(cfg *config.Config) {
	pidPath := cfg.PIDFile()
	data, err := os.ReadFile(pidPath)
	if err != nil {
		fmt.Printf("Статус: %s\n", ui.S("🔴 остановлен", ui.Red))
		return
	}

	pid := parsePID(string(data))
	if proc, _ := os.FindProcess(pid); proc != nil {
		fmt.Printf("Статус: %s\n", ui.S("🟢 запущен", ui.Green))
		fmt.Printf("  PID:  %d\n", pid)
		fmt.Printf("  Лог:  %s\n", cfg.DaemonLogFile())

		// uptime процесса
		if fi, _ := os.Stat(cfg.PIDFile()); fi != nil {
			uptime := time.Since(fi.ModTime()).Round(time.Second)
			fmt.Printf("  Upt:  %s\n", uptime.String())
		}
	} else {
		fmt.Printf("Статус: %s\n", ui.S("🟡 остановлен (pid файл устарел)", ui.Yellow))
		os.Remove(pidPath)
	}
}

// RunDaemon — основная функция фонового процесса
func RunDaemon(cfg *config.Config) {
	logFile := cfg.DaemonLogFile()
	os.MkdirAll(cfg.PIDFile(), 0700)

	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "log file: %v\n", err)
		return
	}
	defer f.Close()
	log.SetOutput(f)

	log.Println("Демон запущен")
	log.Printf("Модель: %s (%s)", cfg.Model.Name, cfg.Model.Provider)
	log.Printf("Сервер: %s", cfg.ServerURL)

	cl := client.New(cfg.ServerURL, cfg.APIKey)
	if cfg.PublicKey != "" {
		cl.SetPublicKey(cfg.PublicKey)
	}

	pingTicker := time.NewTicker(time.Duration(cfg.Schedule.PingIntervalSec) * time.Second)
	benchTicker := time.NewTicker(time.Duration(cfg.Schedule.BenchmarkIntervalHours) * time.Hour)
	updateTicker := time.NewTicker(time.Duration(cfg.Schedule.UpdateCheckIntervalHours) * time.Hour)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	log.Println("Цикл демона запущен (ping, benchmark, update)")

	for {
		select {
		case <-pingTicker.C:
			log.Println("[ping] отправка...")
			if err := cl.Ping(); err != nil {
				log.Printf("[ping] ошибка: %v", err)
			} else {
				log.Println("[ping] ok")
			}

		case <-benchTicker.C:
			log.Println("[bench] запуск быстрого бенчмарка...")
			RunTest(cfg, TestMode{Mode: "quick", Daemon: true})
			log.Println("[bench] завершён")

		case <-updateTicker.C:
			log.Println("[update] проверка...")
			CheckForUpdates(false)
			log.Println("[update] проверено")

		case sig := <-sigCh:
			log.Printf("Сигнал %v, завершение...", sig)
			return
		}
	}
}

func parsePID(s string) int {
	s = strings.TrimSpace(s)
	pid, _ := strconv.Atoi(s)
	return pid
}
