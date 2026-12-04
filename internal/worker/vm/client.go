package vm

import (
	"agentV2/internal/types"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var healthClient = &http.Client{
	Transport: &http.Transport{
		DisableKeepAlives: true,
	},
}

var execClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		DisableKeepAlives: true,
	},
}

func WaitHealth(ctx context.Context, v *VM) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	url := fmt.Sprintf("http://%s:1323/health", v.IP)

	for {
		reqCtx, reqCancel := context.WithTimeout(ctx, 100*time.Millisecond)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err == nil {
			resp, err := healthClient.Do(req)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					reqCancel()
					return nil
				}
			}
		}
		reqCancel()

		select {
		case <-ctx.Done():
			return fmt.Errorf("vm %s was unable to be alive ->err : %w", v.UUID, ctx.Err())
		case <-time.After(10 * time.Millisecond):

		}
	}
}

func Execute(ctx context.Context, v *VM, req types.SubmissionRequest) (types.SubmissionResponse, error) {
	url := fmt.Sprintf("http://%s:1323/submit", v.IP)
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(req); err != nil {
		return types.SubmissionResponse{}, fmt.Errorf("converting to io reader : %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &buf)
	if err != nil {
		return types.SubmissionResponse{}, fmt.Errorf("building agent request : %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := execClient.Do(httpReq)
	if err != nil {
		return types.SubmissionResponse{}, fmt.Errorf("response from agent : %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return types.SubmissionResponse{}, fmt.Errorf("parsing resp body : %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return types.SubmissionResponse{}, fmt.Errorf("agent resp code %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var result types.SubmissionResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return types.SubmissionResponse{}, fmt.Errorf("parsing result into a struct : %w", err)
	}
	return result, nil
}
