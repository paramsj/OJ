package vm

import (
	"agentV2/internal/worker/utils"
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"
	"uuid"

	"github.com/firecracker-microvm/firecracker-go-sdk"
)

type VM struct {
	UUID    string
	IP      net.IP
	Machine *firecracker.Machine
	Cfg     firecracker.Config
}

func Create(config *Config) (*VM, error) {
	VMID := uuid.NewV4()

	cfg, err := GetFirecrackerConfig(config, VMID.String())

	if err != nil {
		return nil, fmt.Errorf("creating config : %w", err)
	}
	v := &VM{
		UUID: VMID.String(),
		Cfg:  cfg,
	}
	vmready := 0

	defer func() {
		if vmready == 0 {
			Destroy(context.Background(), v)
		}
	}()

	_, err = utils.CopyFS(config.ScratchBase, *cfg.Drives[1].PathOnHost)

	if err != nil {
		return nil, fmt.Errorf("creating scratch pad %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.SocketPath), 0755); err != nil {
		return nil, fmt.Errorf("creating socket dir %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.LogPath), 0755); err != nil {
		return nil, fmt.Errorf("creating log dir %w", err)
	}

	// stdout will be directed to this file
	stdoutPath := filepath.Join(config.LogDir, VMID.String(), "stdout.log")
	stdout, err := os.OpenFile(stdoutPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("creating stdout path %w", err)
	}
	defer stdout.Close()

	// stderr will be directed to this file
	stderrPath := filepath.Join(config.LogDir, VMID.String(), "stderr.log")
	stderr, err := os.OpenFile(stderrPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("creating stderr path %w", err)
	}
	defer stderr.Close()

	ctx := context.Background()
	cmd := firecracker.VMCommandBuilder{}.
		WithBin(config.FirecrackerBinary).
		WithSocketPath(cfg.SocketPath).
		WithStdout(stdout).
		WithStderr(stderr).
		Build(ctx)

	m, err := firecracker.NewMachine(ctx, cfg, firecracker.WithProcessRunner(cmd))
	if err != nil {
		return nil, fmt.Errorf("machine creation : %w", err)
	}
	v.Machine = m
	if err := m.Start(ctx); err != nil {
		return nil, fmt.Errorf("machine startup : %w", err)
	}
	vmready = 1
	v.IP = m.Cfg.NetworkInterfaces[0].StaticConfiguration.IPConfiguration.IPAddr.IP

	return v, nil
}

func Destroy(ctx context.Context, v *VM) {
	if v == nil {
		return
	}
	if v.Machine != nil {
		if err := v.Machine.StopVMM(); err != nil {
			log.Printf("StopVMM %s: %v", v.UUID, err)
		}
		waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := v.Machine.Wait(waitCtx); err != nil {
			log.Printf("Wait %s: %v", v.UUID, err)
		}
	}
	if v.UUID != "" {
		if err := os.RemoveAll(filepath.Dir(v.Cfg.LogPath)); err != nil {
			log.Printf("remove log dir %s: %v", v.UUID, err)
		}
		if err := os.RemoveAll(filepath.Dir(v.Cfg.SocketPath)); err != nil {
			log.Printf("remove socket dir %s: %v", v.UUID, err)
		}
	}

	if len(v.Cfg.Drives) > 1 && v.Cfg.Drives[1].PathOnHost != nil {
		if err := os.Remove(*v.Cfg.Drives[1].PathOnHost); err != nil && !os.IsNotExist(err) {
			log.Printf("remove overlay %s: %v", v.UUID, err)
		}
	}
}
