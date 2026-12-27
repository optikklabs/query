package evaluator

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/alerting/shared/dispatch"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
)

type Module struct {
	svc      *Service
	cancel   context.CancelFunc
	stopped  chan struct{}
	once     sync.Once
	interval time.Duration
}

func NewModule(sqlDB *sql.DB, chConn clickhouse.Conn) *Module {
	repo := NewRepository(sqlDB)
	svc := NewService(repo, query.NewRegistry(chConn), dispatch.NewDefaultDispatcher())
	return &Module{
		svc:      svc,
		stopped:  make(chan struct{}),
		interval: 10 * time.Second,
	}
}

func (m *Module) Name() string { return "alerting.evaluator" }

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
		slog.WarnContext(context.Background(), "alerting.evaluator: shutdown timed out")
	}
	return nil
}

func (m *Module) run(parent context.Context, cancel context.CancelFunc) {
	defer cancel()
	defer close(m.stopped)
	t := time.NewTicker(m.interval)
	defer t.Stop()
	for {
		select {
		case <-parent.Done():
			return
		case now := <-t.C:
			ctx, cancel := context.WithTimeout(parent, m.interval)
			if err := m.svc.Tick(ctx, now.UTC()); err != nil {
				slog.WarnContext(ctx, "alerting.evaluator: tick failed", slog.Any("error", err))
			}
			cancel()
		}
	}
}
