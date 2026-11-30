package vm

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/firecracker-microvm/firecracker-go-sdk"
)

type Config struct {
	FirecrackerBinary string
	KernelPath        string
	RootfsPath        string
	ScratchBase       string
	OverlayDir        string
	LogDir            string
	SocketDir         string
}

// scratch base is the one whose copy will be made
// overlay is the perVM scratch
func Load() (*Config, error) {
	baseDir := os.Getenv("PROJECT_ROOT")

	if baseDir == "" {
		return nil, fmt.Errorf("PROJECT ROOT WAS NOT SET, PLease set KARO")
	}

	cfg := &Config{
		FirecrackerBinary: envOrDefault("FIRECRACKER_BINARY_PATH", filepath.Join(baseDir, "firecracker")),
		KernelPath:        envOrDefault("KERNEL_PATH", filepath.Join(baseDir, "vmlinux")),
		RootfsPath:        envOrDefault("ROOTFS_PATH", filepath.Join(baseDir, "rootfs.ext4")),
		ScratchBase:       envOrDefault("SCRATCH_BASE", filepath.Join(baseDir, "scratch.ext4")),
		OverlayDir:        envOrDefault("OVERLAYFS_DIR", filepath.Join(baseDir, "overlay")),
		LogDir:            envOrDefault("LOG_DIR", filepath.Join(baseDir, "logs")),
		SocketDir:         envOrDefault("SOCKET_DIR", filepath.Join(baseDir, "sockets")),
	}

	for _, directory := range []string{cfg.OverlayDir, cfg.LogDir, cfg.SocketDir} {
		err := os.MkdirAll(directory, 0755)

		if err != nil {
			return nil, fmt.Errorf("failed to create %s , error is : %w", directory, err)
		}
	}
	return cfg, nil
}

func envOrDefault(key string, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func GetFirecrackerConfig(cfg *Config, VMID string) (firecracker.Config, error) {
	sockPath, err := getSocketPath(cfg.SocketDir, VMID)
	if err != nil {
		return firecracker.Config{}, err
	}
	logPath, err := getLogPath(cfg.LogDir, VMID)
	if err != nil {
		return firecracker.Config{}, err
	}

	return firecracker.Config{
		SocketPath:        sockPath,
		KernelImagePath:   cfg.KernelPath,
		Drives:            DriveConfig(cfg, VMID),
		NetworkInterfaces: NetworkConfig(),
		MachineCfg:        MachineConfig(),
		LogPath:           logPath,
		LogLevel:          "Debug",
	}, nil
}

func getSocketPath(socketDir string, VMID string) (string, error) {
	vmDir := filepath.Join(socketDir, VMID)
	if err := os.MkdirAll(vmDir, 0755); err != nil {
		return "", err
	}
	socketPath := filepath.Join(vmDir, "firecracker.sock")
	return socketPath, nil
}

func getLogPath(logDir string, VMID string) (string, error) {
	vmDir := filepath.Join(logDir, VMID)
	if err := os.MkdirAll(vmDir, 0755); err != nil {
		return "", err
	}
	socketPath := filepath.Join(vmDir, "firecracker.log")
	return socketPath, nil
}
