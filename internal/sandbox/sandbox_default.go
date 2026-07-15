//go:build !linux

package sandbox

import "os/exec"

func applyLimits(cmd *exec.Cmd, cfg Config) {
	// Resource limits не поддерживаются на этой платформе
	// Используется только timeout на уровне Go
	_ = cmd
	_ = cfg
}
