package controllers

import (
	"agentV2/internal/types"
	"bytes"
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
)

// Verdict for now is Sucess/Fail/Time Limit Exceeded/ idk how to enforce MLEs

func CreateSubmission(c *echo.Context) error {
	var req types.SubmissionRequest

	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "bad request")
	}

	if err := os.MkdirAll("/scratch/runs", 0755); err != nil {
		return c.String(http.StatusInternalServerError, "could not find scratch: "+err.Error())
	}

	tmpDir, err := os.MkdirTemp("/scratch/runs", "")
	if err != nil {
		return c.String(http.StatusInternalServerError, "could not create work dir: "+err.Error())
	}

	defer os.RemoveAll(tmpDir)

	filePath := filepath.Join(tmpDir, "main.cpp")
	execPath := filepath.Join(tmpDir, "main.out")

	if err := os.WriteFile(filePath, []byte(req.Code), 0644); err != nil {
		return c.String(http.StatusInternalServerError, "could not create the code file")
	}

	compileCmd := exec.Command("g++", filePath, "-o", execPath)
	compileCmd.Env = append(os.Environ(), "TMPDIR=/scratch")
	if compileOut, err := compileCmd.CombinedOutput(); err != nil {
		return c.JSON(http.StatusInternalServerError, types.SubmissionResponse{
			Stderr: string(compileOut),
		})
	}

	var execStdOut, execStdErr bytes.Buffer

	ctx, cancel := context.WithTimeout(context.Background(), (time.Duration(req.TimeAllowed * float64(time.Second))))
	defer cancel()
	runCmd := exec.CommandContext(ctx, execPath)

	runCmd.Stdout = &execStdOut
	runCmd.Stderr = &execStdErr
	runCmd.Stdin = strings.NewReader(req.Input)
	runCmd.Dir = tmpDir
	start := time.Now()
	err = runCmd.Run()
	elapsedTime := time.Since(start)
	stderrStr := execStdErr.String()

	if err != nil {
		if stderrStr != "" {
			stderrStr = stderrStr + "\n" + err.Error()
		} else {
			stderrStr = err.Error()
		}
	}

	if ctx.Err() == context.DeadlineExceeded {
		return c.JSON(http.StatusOK, types.SubmissionResponse{
			Verdict:   "TLE",
			Stdout:    execStdOut.String(),
			Stderr:    stderrStr,
			TimeTaken: elapsedTime.Seconds(),
			MemUsage:  runCmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss,
		})
	}

	return c.JSON(http.StatusOK, types.SubmissionResponse{
		Verdict:   "Success",
		Stdout:    execStdOut.String(),
		Stderr:    stderrStr,
		TimeTaken: elapsedTime.Seconds(),
		MemUsage:  runCmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss,
	})
}
