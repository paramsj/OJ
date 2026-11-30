package vm

import (
	"path/filepath"

	"github.com/firecracker-microvm/firecracker-go-sdk"
	"github.com/firecracker-microvm/firecracker-go-sdk/client/models"
)

func DriveConfig(cfg *Config, VMID string) []models.Drive {
	return []models.Drive{
		{
			IsReadOnly:   firecracker.Bool(true),
			IsRootDevice: firecracker.Bool(true),
			// VeryLargeUUIDrootfs.ext4
			PathOnHost: firecracker.String(cfg.RootfsPath),
			DriveID:    firecracker.String("rootfs"),
		},
		{
			IsReadOnly:   firecracker.Bool(false),
			IsRootDevice: firecracker.Bool(false),
			// overlay/UUID.ext4
			PathOnHost: firecracker.String(filepath.Join(cfg.OverlayDir, VMID+".ext4")),
			DriveID:    firecracker.String("scratch"),
		},
	}
}
