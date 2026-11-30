package main

import (
	"agentV2/internal/worker/controllers"
	"agentV2/internal/worker/routes"
	"agentV2/internal/worker/vm"
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {

	err := godotenv.Load()
	if err != nil {
		log.Fatal("ENV is missing, find it!")
	}
	cfg, err := vm.Load()
	if err != nil {
		log.Fatal(err)
	}
	newmgr := vm.NewManager()
	ctrl := controllers.NewController(cfg, newmgr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		go controllers.FillPool(ctx, ctrl)
		defer wg.Done()
	}()
	e := echo.New()
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())

	routes.RegisterWorkerHealth(e)
	routes.RegisterSubmissionRoutes(e, ctrl)

	sc := echo.StartConfig{
		Address:         ":1323",
		GracefulTimeout: 5 * time.Second,
	}
	if err := sc.Start(ctx, e); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
	wg.Wait()
	vmcontext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctrl.FinishAll(vmcontext)
}
