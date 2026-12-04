package main

import (
	"agentV2/internal/worker/controllers"
	"agentV2/internal/worker/pool"
	"agentV2/internal/worker/routes"
	"agentV2/internal/worker/vm"
	"context"
	"log"
	"os"
	"os/signal"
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

	pool := pool.New(cfg, 3) // <--- set the size using ts

	ctrl := controllers.NewSubmissionController(pool)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool.Start(ctx)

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
	vmcontext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool.Shutdown(vmcontext)
}
