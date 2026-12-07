package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/bemulima/ms-go-help/internal/config"
	"github.com/bemulima/ms-go-help/internal/domain"
	"github.com/bemulima/ms-go-help/internal/infrastructure/http/authority"
	"github.com/bemulima/ms-go-help/internal/infrastructure/persistence/postgres"
	transport "github.com/bemulima/ms-go-help/internal/transport/http"
	"github.com/bemulima/ms-go-help/internal/usecase/resolution"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Server(ctx context.Context) (*http.Server, func(), error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, nil, errors.New("DATABASE_URL is required")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, nil, errors.New("invalid Help database configuration")
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, errors.New("Help database unavailable")
	}
	closePool := pool.Close
	var registry domain.ActorRegistryReader
	registryOrigin, registryToken := os.Getenv("HELP_TEACHER_REGISTRY_ORIGIN"), os.Getenv("HELP_TEACHER_REGISTRY_TOKEN")
	if registryOrigin != "" || registryToken != "" {
		if registryToken == os.Getenv("HELP_TEACHER_TOKEN") || registryToken == os.Getenv("HELP_MCP_TOKEN") || registryToken == os.Getenv("RBAC_HELP_ACCESS_TOKEN") {
			closePool()
			return nil, nil, errors.New("Teacher registry token must be distinct")
		}
		client, e := authority.NewActorRegistry(registryOrigin, registryToken)
		if e != nil {
			closePool()
			return nil, nil, e
		}
		registry = client
	}
	store := postgres.Store{Pool: pool, Registry: registry}
	var identity transport.Identity
	flag := os.Getenv("HELP_AUTH_ENABLED")
	if flag != "" && flag != "false" && flag != "true" {
		closePool()
		return nil, nil, errors.New("HELP_AUTH_ENABLED must be true or false")
	}
	if flag == "true" {
		client, e := authority.New(os.Getenv("HELP_AUTH_ORIGIN"), os.Getenv("HELP_RBAC_ORIGIN"), os.Getenv("RBAC_HELP_ACCESS_TOKEN"))
		if e != nil {
			closePool()
			return nil, nil, e
		}
		identity = client
	}
	teacher, mcp := os.Getenv("HELP_TEACHER_TOKEN"), os.Getenv("HELP_MCP_TOKEN")
	if teacher != "" && !config.ValidServiceToken(teacher) || mcp != "" && !config.ValidServiceToken(mcp) || teacher != "" && teacher == mcp {
		closePool()
		return nil, nil, errors.New("invalid distinct Help service tokens")
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	h := transport.NewRouter(transport.Dependencies{Reader: resolution.Service{Store: store}, Editor: store, Registry: registry, Usage: store, Analytics: store, Identity: identity, TeacherToken: teacher, MCPToken: mcp, Ready: func(ctx context.Context) error { _, e := store.Status(ctx); return e }})
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}, closePool, nil
}
