package controllers

import (
	"agentV2/internal/types"
	"agentV2/internal/worker/pool"
	"agentV2/internal/worker/vm"
	"net/http"

	"github.com/labstack/echo/v5"
)

type SubmissionController struct {
	pool *pool.Pool
}

func NewSubmissionController(pool *pool.Pool) *SubmissionController {
	return &SubmissionController{
		pool: pool,
	}
}

func (h *SubmissionController) Submit(c *echo.Context) error {
	var req types.SubmissionRequest
	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "bad request: "+err.Error())
	}

	v, err := h.pool.Acquire(c.Request().Context())
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "failed to acquire VM: "+err.Error())
	}
	defer h.pool.ReleaseAsync(v)

	res, err := vm.Execute(c.Request().Context(), v, req)
	if err != nil {
		return c.String(http.StatusBadGateway, "failed to execute submission: "+err.Error())
	}

	return c.JSON(http.StatusOK, res)
}

func (h *SubmissionController) CreateAndSubmit(c *echo.Context) error {
	var req types.SubmissionRequest
	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "bad request: "+err.Error())
	}
	v, err := h.pool.AcquireCold(c.Request().Context())
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "failde to acquire VM : "+err.Error())
	}
	defer h.pool.ReleaseAsync(v)
	res, err := vm.Execute(c.Request().Context(), v, req)
	if err != nil {
		return c.String(http.StatusBadGateway, "failed to execute submission: "+err.Error())
	}
	return c.JSON(http.StatusOK, res)
}
