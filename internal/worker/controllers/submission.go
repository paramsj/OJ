package controllers

import (
	"agentV2/internal/worker/vm"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
	"uuid"

	"github.com/firecracker-microvm/firecracker-go-sdk"
	"github.com/labstack/echo/v5"
)

type SubmissionRequest struct {
	Language    string  `json:"language"`
	Code        string  `json:"code"`
	Input       string  `json:"input"`
	TimeAllowed float64 `json:"timeAllowed"`
}

type SubmissionResponse struct {
	Verdict   string  `json:"verdict"`
	Stdout    string  `json:"stdout"`
	Stderr    string  `json:"stderr"`
	TimeTaken float64 `json:"timetaken"`
	MemUsage  int64   `json:"memusage"`
}

type Controller struct {
	vms        *vm.Manager
	WarmVMPool chan *vm.VM
	cfg        *vm.Config
}

func NewController(cfg *vm.Config, m *vm.Manager) *Controller {
	return &Controller{
		cfg:        cfg,
		vms:        m,
		WarmVMPool: make(chan *vm.VM, 3),
	}
}

func (h *Controller) Start(c *echo.Context) error {
	v, err := h.Create()
	if err != nil {
		return c.String(http.StatusInternalServerError, "The VM was not created :( -> Reason : "+err.Error())
	}
	return c.String(http.StatusOK, v.IP.String())
}

func copyFS(src string, dst string) (int64, error) {
	sourceFileStat, err := os.Stat(src)
	if err != nil {
		return 0, err
	}

	if !sourceFileStat.Mode().IsRegular() {
		return 0, fmt.Errorf("%s is not a regular file", src)
	}

	source, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer source.Close()

	destination, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer destination.Close()
	nBytes, err := io.Copy(destination, source)
	return nBytes, err

}

// map[int] -> VM

func (h *Controller) Delete(c *echo.Context) error {
	VMID, err := echo.PathParam[string](c, "id")

	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Could not delete the VM : "+err.Error())
	}

	v, ok := h.vms.Delete(VMID)
	if !ok {
		return c.String(http.StatusNotFound, "no such VM (already deleted?)")
	}
	Delete(v)
	return c.NoContent(http.StatusNoContent)

}

func (h *Controller) Submit(c *echo.Context) error {
	var req SubmissionRequest
	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "Malformed request was sent : "+err.Error())
	}
	var instance *vm.VM

	select {
	case instance = <-h.WarmVMPool:
		fmt.Println(instance)
		// make the actual request here now
		resp, err := h.callVM(instance, req)
		if err != nil {
			return c.String(http.StatusBadGateway, "could not call the VM for code submission : "+err.Error())
		}
		return c.JSON(http.StatusAccepted, resp)
	case <-c.Request().Context().Done():
		return c.String(http.StatusServiceUnavailable, "canceled while waiting for VM")
	}
}

func Delete(v *vm.VM) {
	if v == nil {
		return
	}

	if v.Machine != nil {
		if err := v.Machine.StopVMM(); err != nil {
			log.Printf("StopVMM %s: %v", v.UUID, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := v.Machine.Wait(ctx); err != nil {
			log.Printf("Wait %s: %v", v.UUID, err)
		}
	}

	if v.UUID != "" {
		if err := os.RemoveAll(v.Cfg.LogPath); err != nil {
			log.Printf("remove log dir %s: %v", v.UUID, err)
		}
		if err := os.RemoveAll(v.Cfg.SocketPath); err != nil {
			log.Printf("remove socket dir %s: %v", v.UUID, err)
		}
	}

	if len(v.Cfg.Drives) > 1 && v.Cfg.Drives[1].PathOnHost != nil {
		if err := os.Remove(*v.Cfg.Drives[1].PathOnHost); err != nil && !os.IsNotExist(err) {
			log.Printf("remove overlay %s: %v", v.UUID, err)
		}
	}
}

func (h *Controller) Create() (*vm.VM, error) {
	VMID := uuid.NewV4()

	cfg, err := vm.GetFirecrackerConfig(h.cfg, VMID.String())

	if err != nil {
		return nil, err
	}
	v := &vm.VM{
		UUID: VMID.String(),
		Cfg:  cfg,
	}
	vmReady := 0
	// 0 index is ROOT, 1 index is Scratch
	// 0 -> /dev/vda , 1 -> /dev/vdb

	defer func() {
		if vmReady == 0 {
			Delete(v)
		}
	}()

	tStart := time.Now()
	_, err = copyFS(h.cfg.ScratchBase, *cfg.Drives[1].PathOnHost)
	timeTaken := time.Since(tStart)

	fmt.Printf("time taken to copy fs %v\n", timeTaken)

	if err != nil {
		return nil, fmt.Errorf("There was an issue copying the scratchpad : %v\n", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.SocketPath), 0755); err != nil {
		return nil, fmt.Errorf("creating socket dir : %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.LogPath), 0755); err != nil {
		return nil, fmt.Errorf("creating log dir : %w", err)
	}

	// comment this for serial console(up)

	stdoutPath := filepath.Join(h.cfg.LogDir, VMID.String(), "stdout.log")

	stdout, err := os.OpenFile(stdoutPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("stdout log err : %w", err)
	}
	defer stdout.Close()
	// stderr will be directed to this file
	stderrPath := filepath.Join(h.cfg.LogDir, VMID.String(), "stderr.log")
	stderr, err := os.OpenFile(stderrPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("stderr log err : %w", err)
	}
	defer stderr.Close()
	// all above
	ctx := context.Background()

	BinPath := h.cfg.FirecrackerBinary
	fmt.Println("firecracker binary is at", BinPath)
	cmd := firecracker.VMCommandBuilder{}.
		WithBin(BinPath).
		WithSocketPath(cfg.SocketPath).
		WithStdout(stdout).
		WithStderr(stderr).
		Build(ctx)

	m, err := firecracker.NewMachine(ctx, cfg, firecracker.WithProcessRunner(cmd))

	if err != nil {
		return nil, fmt.Errorf("At machine creation : %w", err)
	}
	if err := m.Start(ctx); err != nil {
		return nil, fmt.Errorf("Unable to start the VM : %w", err)
	}
	ipAddr := m.Cfg.NetworkInterfaces[0].StaticConfiguration.IPConfiguration.IPAddr.IP
	v.IP = ipAddr
	v.Machine = m
	h.vms.Add(v)
	vmReady = 1
	return v, nil
}

func (h *Controller) callVM(vm *vm.VM, req SubmissionRequest) (SubmissionResponse, error) {
	client := http.Client{Timeout: time.Duration(10) * time.Second}
	url := fmt.Sprintf("http://%s:1323/submit", vm.IP)
	data, err := json.Marshal(req)
	if err != nil {
		return SubmissionResponse{}, err
	}
	resp, err := client.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		return SubmissionResponse{}, err
	}
	defer resp.Body.Close()
	var res SubmissionResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return SubmissionResponse{}, err
	}
	return res, nil
}

func (h *Controller) FinishAll(ctx context.Context) {
	VMlist := h.vms.VmList()

	var wg sync.WaitGroup
	// wg.Add(len(VMlist))
	for _, value := range VMlist {
		wg.Add(1)
		go func(value string) {
			defer wg.Done()
			if key, ok := h.vms.Delete(value); ok {
				Delete(key)
			}
		}(value)
	}
	wg.Wait()

}

func (h *Controller) CreateAndSubmit(c *echo.Context) error {
	VMID := uuid.NewV4()

	cfg, err := vm.GetFirecrackerConfig(h.cfg, VMID.String())

	if err != nil {
		return err
	}
	v := &vm.VM{
		UUID: VMID.String(),
		Cfg:  cfg,
	}
	vmReady := 0
	// 0 index is ROOT, 1 index is Scratch
	// 0 -> /dev/vda , 1 -> /dev/vdb

	defer func() {
		if vmReady == 0 {
			Delete(v)
		}
	}()

	tStart := time.Now()
	_, err = copyFS(h.cfg.ScratchBase, *cfg.Drives[1].PathOnHost)
	timeTaken := time.Since(tStart)

	fmt.Printf("time taken to copy fs %v\n", timeTaken)

	if err != nil {
		return fmt.Errorf("There was an issue copying the scratchpad : %v\n", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.SocketPath), 0755); err != nil {
		return fmt.Errorf("creating socket dir : %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.LogPath), 0755); err != nil {
		return fmt.Errorf("creating log dir : %w", err)
	}

	// comment this for serial console(up)

	stdoutPath := filepath.Join(h.cfg.LogDir, VMID.String(), "stdout.log")

	stdout, err := os.OpenFile(stdoutPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("stdout log err : %w", err)
	}
	defer stdout.Close()
	// stderr will be directed to this file
	stderrPath := filepath.Join(h.cfg.LogDir, VMID.String(), "stderr.log")
	stderr, err := os.OpenFile(stderrPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("stderr log err : %w", err)
	}
	defer stderr.Close()
	// all above
	ctx := context.Background()

	BinPath := h.cfg.FirecrackerBinary
	fmt.Println("firecracker binary is at", BinPath)
	cmd := firecracker.VMCommandBuilder{}.
		WithBin(BinPath).
		WithSocketPath(cfg.SocketPath).
		WithStdout(stdout).
		WithStderr(stderr).
		Build(ctx)

	m, err := firecracker.NewMachine(ctx, cfg, firecracker.WithProcessRunner(cmd))

	if err != nil {
		return fmt.Errorf("At machine creation : %w", err)
	}
	if err := m.Start(ctx); err != nil {
		return fmt.Errorf("Unable to start the VM : %w", err)
	}
	ipAddr := m.Cfg.NetworkInterfaces[0].StaticConfiguration.IPConfiguration.IPAddr.IP
	v.IP = ipAddr
	v.Machine = m

	var req SubmissionRequest
	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "Malformed request was sent : "+err.Error())
	}
	resp, err := h.callVM(v, req)

	if err != nil {
		return c.String(http.StatusBadGateway, "could not call the VM for code submission : "+err.Error())
	}
	return c.JSON(http.StatusOK, resp)
}
