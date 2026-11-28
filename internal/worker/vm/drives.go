package vm

import (
	"github.com/firecracker-microvm/firecracker-go-sdk"
	"github.com/firecracker-microvm/firecracker-go-sdk/client/models"
)

func DriveConfig(VMID string) []models.Drive {
	return []models.Drive{
		{
			IsReadOnly:   firecracker.Bool(true),
			IsRootDevice: firecracker.Bool(true),
			// VeryLargeUUID-rootfs.ext4
			PathOnHost: firecracker.String("/home/jai/Desktop/OJ/rootfs.ext4"),
			DriveID:    firecracker.String("rootfs"),
		},
		{
			IsReadOnly:   firecracker.Bool(false),
			IsRootDevice: firecracker.Bool(false),
			PathOnHost:   firecracker.String("/home/jai/Desktop/OJ/overlay/" + VMID + ".ext4"),
			DriveID:      firecracker.String("scratch"),
		},
	}
}
