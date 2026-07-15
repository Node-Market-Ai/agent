//go:build linux

package sandbox

import (
	"os/exec"
	"syscall"
)

func applyLimits(cmd *exec.Cmd, cfg Config) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	if cfg.NetworkBlocked {
		cmd.SysProcAttr.Cloneflags = syscall.CLONE_NEWNET
	}

	if cfg.MaxCPUSeconds > 0 {
		syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{
			Cur: uint64(cfg.MaxCPUSeconds),
			Max: uint64(cfg.MaxCPUSeconds) + 1,
		})
	}

	if cfg.MaxMemoryMB > 0 {
		syscall.Setrlimit(syscall.RLIMIT_AS, &syscall.Rlimit{
			Cur: uint64(cfg.MaxMemoryMB) * 1024 * 1024,
			Max: uint64(cfg.MaxMemoryMB) * 1024 * 1024,
		})
	}

	if cfg.MaxFileSizeKB > 0 {
		syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{
			Cur: uint64(cfg.MaxFileSizeKB) * 1024,
			Max: uint64(cfg.MaxFileSizeKB) * 1024,
		})
	}
}
