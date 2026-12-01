package full

import (
	"agentV2/internal/worker/controllers"
	"agentV2/internal/worker/vm"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func serversetup(t testing.TB) *httptest.Server {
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
	newmgr := vm.NewManager()
	ctrl := controllers.NewController(cfg, newmgr)
	e.POST("/submit", ctrl.CreateAndSubmit)

	srv := httptest.NewServer(e)
	return srv
}
func BenchmarkColdStartAndSubmit(b *testing.B) {
	srv := serversetup(b)
	defer srv.Close()

	payload := controllers.SubmissionRequest{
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
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/submit", bytes.NewReader(body))
		if err != nil {
			b.Fatalf("build req fail : %v", err)
		}
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		resp, err := srv.Client().Do(req)
		if err != nil {
			b.Fatalf("post failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b.Fatalf("got resp code %v, wanted %v", resp.StatusCode, http.StatusOK)
		}

		var sub controllers.SubmissionResponse
		if err := json.NewDecoder(resp.Body).Decode(&sub); err != nil {
			b.Fatalf("error at respoonse : %v", err)
		}

		if strings.TrimSpace(sub.Stdout) != "6" || sub.Stderr != "" {
			b.Fatalf("unexpected output: stdout=%q stderr=%q", sub.Stdout, sub.Stderr)
		}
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
	newmgr := vm.NewManager()
	ctrl := controllers.NewController(cfg, newmgr)

	for b.Loop() {
		VM, err := ctrl.Create()
		if err != nil {
			b.Fatalf("Could not create the virtual machine : %v", err)
		}
		url := fmt.Sprint("http://%s:1323/health", VM.IP)
		// poll here
		b.StopTimer()
		controllers.Delete(VM)
		b.StartTimer()
	}
}
