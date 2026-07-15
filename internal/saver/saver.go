package saver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nodemarket/agent/internal/domain"
)

type Saver struct {
	dir string
}

func New(dir string) *Saver {
	return &Saver{dir: dir}
}

func (s *Saver) SaveResult(agentID string, result domain.BenchmarkResult) error {
	if err := os.MkdirAll(s.dir, 0755); err != nil {
		return fmt.Errorf("create results dir: %w", err)
	}

	filename := fmt.Sprintf("result_%s_%s.json", agentID, time.Now().Format("20060102_150405"))
	path := filepath.Join(s.dir, filename)

	payload := domain.NewBenchmarkResultRequest(agentID, result)
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write result file: %w", err)
	}

	return nil
}
