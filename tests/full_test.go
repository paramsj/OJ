package full

import (
	"agentV2/internal/types"
	"agentV2/internal/worker/controllers"
	"agentV2/internal/worker/pool"
	"agentV2/internal/worker/vm"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

const ColdStartPoolSize = 1
const WarmPoolSize = 20

func serversetup(t testing.TB, sz int) (*httptest.Server, *pool.Pool) {
	err := godotenv.Load("../.env")

	if err != nil {
		t.Fatalf("Setup incomplete : %v ", err)
	}

	cfg, err := vm.Load()
	if err != nil {
		t.Fatalf("Could not load configs %v ", err)
	}

	e := echo.New()
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())

	vmPool := pool.New(cfg, sz)

	ctrl := controllers.NewSubmissionController(vmPool)
	e.POST("/submit", ctrl.Submit)
	e.POST("/cold-submit", ctrl.CreateAndSubmit)

	srv := httptest.NewServer(e)
	return srv, vmPool
}

func runSubmission(b *testing.B, client *http.Client, url string, body []byte) {
	b.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		b.Fatalf("build req fail : %v", err)
	}
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	resp, err := client.Do(req)
	if err != nil {
		b.Fatalf("post failed: %v", err)
	}
	respBody, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		b.Fatalf("read response failed: %v", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		b.Fatalf("got resp code %v, wanted %v: %s", resp.StatusCode, http.StatusOK, strings.TrimSpace(string(respBody)))
	}

	var sub types.SubmissionResponse
	if err := json.Unmarshal(respBody, &sub); err != nil {
		b.Fatalf("error at response (%q): %v", string(respBody), err)
	}
	if strings.TrimSpace(sub.Stdout) != "6" || sub.Stderr != "" {
		b.Fatalf("unexpected output: stdout=%q stderr=%q", sub.Stdout, sub.Stderr)
	}
}

func BenchmarkColdStartAndSubmit(b *testing.B) {
	srv, vmPool := serversetup(b, ColdStartPoolSize)
	defer func() {
		srv.Close()
		shutDownctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		vmPool.Shutdown(shutDownctx)
	}()
	payload := types.SubmissionRequest{
		Language: "cpp",
		Code: `#include <iostream>
				using namespace std;
				int main() {
   				int a, b;
				cin >> a >> b;
				cout << a + b << endl;
				return 0;
			}`,
		Input:       "2 4",
		TimeAllowed: 5.00,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		b.Fatalf("marshal request: %v", err)
	}
	for b.Loop() {
		runSubmission(b, srv.Client(), srv.URL+"/cold-submit", body)
	}
}

func BenchmarkHealth(b *testing.B) {
	err := godotenv.Load("../.env")

	if err != nil {
		b.Fatalf("Setup incomplete : %v ", err)
	}

	cfg, err := vm.Load()
	if err != nil {
		b.Fatalf("Could not load configs %v ", err)
	}
	client := &http.Client{Timeout: 100 * time.Millisecond}

	for b.Loop() {
		VM, err := vm.Create(cfg)
		if err != nil {
			b.Fatalf("Could not create the virtual machine : %v", err)
		}
		url := fmt.Sprintf("http://%s:1323/health", VM.IP)
		deadline := time.Now().Add(5 * time.Second)
		ready := false

		for time.Now().Before(deadline) {
			resp, err := client.Get(url)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					ready = true
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
		}

		b.StopTimer()
		vm.Destroy(context.Background(), VM)
		if !ready {
			b.Fatalf("VM %s did not become healthy at %s", VM.UUID, url)
		}
		b.StartTimer()
	}
}

func BenchmarkWarmVM(b *testing.B) {
	srv, vmPool := serversetup(b, WarmPoolSize)
	fillCtx, stopFill := context.WithCancel(context.Background())
	defer func() {
		srv.Close()
		stopFill()
		shutDownctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		vmPool.Shutdown(shutDownctx)
	}()

	vmPool.Start(fillCtx)

	warmCtx, cancelWarm := context.WithTimeout(context.Background(), 60*time.Second)
	if err := vmPool.WaitReady(warmCtx, WarmPoolSize); err != nil {
		cancelWarm()
		b.Fatalf("warm pool not ready: %v", err)
	}
	cancelWarm()

	payload := types.SubmissionRequest{
		Language: "cpp",
		Code: `#include <iostream>
				using namespace std;
				int main() {
   				int a, b;
				cin >> a >> b;
				cout << a + b << endl;
				return 0;
			}`,
		Input:       "2 4",
		TimeAllowed: 5.00,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		b.Fatalf("marshal request: %v", err)
	}
	for b.Loop() {
		runSubmission(b, srv.Client(), srv.URL+"/submit", body)
	}
}
