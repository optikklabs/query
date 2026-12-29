package billing

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/billing/core"
)

type Module struct {
	repo     *core.Repository
	cancel   context.CancelFunc
	stopped  chan struct{}
	once     sync.Once
	interval time.Duration
}

func NewModule(sqlDB *sql.DB) *Module {
	return &Module{
		repo:     core.NewRepository(sqlDB),
		stopped:  make(chan struct{}),
		interval: time.Hour,
	}
}

func (m *Module) Name() string { return "billing" }

func (m *Module) RegisterRoutes(chi.Router) {}

func (m *Module) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	go m.run(ctx, cancel)
}

func (m *Module) Stop() error {
	m.once.Do(func() {
		if m.cancel != nil {
			m.cancel()
		}
	})
	select {
	case <-m.stopped:
	case <-time.After(15 * time.Second):
		slog.WarnContext(context.Background(), "billing.trial-sweeper: shutdown timed out")
	}
	return nil
}

func (m *Module) run(parent context.Context, cancel context.CancelFunc) {
	defer cancel()
	defer close(m.stopped)
	m.sweep(parent)
	t := time.NewTicker(m.interval)
	defer t.Stop()
	for {
		select {
		case <-parent.Done():
			return
		case <-t.C:
			m.sweep(parent)
		}
	}
}

func (m *Module) sweep(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, m.interval)
	defer cancel()
	suspended, err := m.repo.SuspendExpiredTrials(ctx, time.Now().UTC())
	if err != nil {
		slog.WarnContext(ctx, "billing.trial-sweeper: sweep failed", slog.Any("error", err))
		return
	}
	if suspended > 0 {
		slog.InfoContext(ctx, "billing.trial-sweeper: suspended expired trials",
			slog.Int64("count", suspended))
	}
}
