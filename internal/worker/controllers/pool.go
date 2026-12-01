package controllers

import (
	"context"
	"fmt"
	"time"
)

func FillPool(ctx context.Context, ctrl *Controller) {
	for {
		newVm, err := ctrl.Create()
		if err != nil {
			select {
			case <-time.After(1 * time.Second):
				continue
			case <-ctx.Done():
				return
			}
		}
		fmt.Printf("%+v\n", newVm)
		select {
		case ctrl.WarmVMPool <- newVm:
		case <-ctx.Done():
			return
		}
	}
}
