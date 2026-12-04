package pool

import (
	"agentV2/internal/worker/vm"
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

type Pool struct {
	cfg    *vm.Config
	ready  chan *vm.VM
	wg     sync.WaitGroup
	notify chan struct{}
}

/*
type Pool struct (cfg, ready chan *vm.VM, wg sync.WaitGroup)


New(cfg *vm.Config, size int) *Pool


(p *Pool) Start(ctx context.Context) (calls p.wg.Add(1) and go p.Fill(ctx))


(p *Pool) Fill(ctx context.Context) (defer p.wg.Done(), creates + WaitHealthy + pushes to ready)


(p *Pool) Acquire(ctx context.Context) (*vm.VM, error) (pops from ready)


(p *Pool) AcquireCold(ctx context.Context) (*vm.VM, error) (creates + WaitHealthy directly, for cold-start testing)


(p *Pool) ReleaseAsync(v *vm.VM) (spawns go vm.Destroy tracked by p.wg)


(p *Pool) Shutdown(ctx context.Context) (waits p.wg.Wait(), drains ready and destroys remaining VMs)


(Optional, only if you keep /start & /delVM/:id: manual map[string]*vm.VM, StartManual(ctx), DeleteByID(ctx, id))
*/

func New(cfg *vm.Config, size int) *Pool {
	return &Pool{
		cfg:    cfg,
		ready:  make(chan *vm.VM, size),
		notify: make(chan struct{}, 1),
	}
}

func (p *Pool) Start(ctx context.Context) {
	p.wg.Add(1)
	go p.Fill(ctx)
}

func (p *Pool) Fill(ctx context.Context) {
	defer p.wg.Done()
	for {
		instance, err := vm.Create(p.cfg)
		if err != nil {
			log.Printf("pushing into the pool : %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		if err := vm.WaitHealth(ctx, instance); err != nil {
			vm.Destroy(context.Background(), instance)
			if ctx.Err() != nil {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			vm.Destroy(context.Background(), instance)
			return
		case p.ready <- instance:
			select {
			case p.notify <- struct{}{}:

			default:

			}
		}
	}
}

func (p *Pool) Acquire(ctx context.Context) (*vm.VM, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var instance *vm.VM
	select {
	case instance = <-p.ready:
		return instance, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("acquiring vm : %w ", ctx.Err())
	}
}

func (p *Pool) AcquireCold(ctx context.Context) (*vm.VM, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v, err := vm.Create(p.cfg)
	if err != nil {
		return nil, err
	}
	if err := vm.WaitHealth(ctx, v); err != nil {
		vm.Destroy(context.Background(), v)
		return nil, err
	}
	return v, nil
}

func (p *Pool) ReleaseAsync(v *vm.VM) {
	if v == nil {
		return
	}
	p.wg.Add(1)

	go func() {
		defer p.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		vm.Destroy(ctx, v)
	}()
}

func (p *Pool) WaitReady(ctx context.Context, n int) error {
	for len(p.ready) < n {
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait ready is cancelling : %w", ctx.Err())
		case <-p.notify:

		}
	}
	return nil
}

func (p *Pool) Shutdown(ctx context.Context) {
	p.wg.Wait()
	for {
		select {
		case v := <-p.ready:
			vm.Destroy(ctx, v)
		default:
			return
		}
	}
}
