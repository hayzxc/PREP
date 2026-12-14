package main

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/notify"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/task"
)

type services struct {
	hub    *chat.Hub
	audit  *audit.Service
	notify *notify.Service
	chat   *chat.Service
	task   *task.Service
	auth   *auth.Service
	org    *org.Service
}

func newServices(pool *pgxpool.Pool) services {
	hub := chat.NewHub()
	auditSvc := audit.NewService(pool)
	notifySvc := notify.NewService(pool)
	chatSvc := chat.NewService(pool, hub, notifySvc, auditSvc)
	return services{
		hub:    hub,
		audit:  auditSvc,
		notify: notifySvc,
		chat:   chatSvc,
		task:   task.NewService(pool, hub, notifySvc),
		auth:   auth.NewService(pool, auditSvc),
		org:    org.NewService(pool, chatSvc, hub, auditSvc),
	}
}

func newStorage(cfg platform.Config) (*file.S3Storage, error) {
	storage, err := file.NewS3Storage(file.S3Config{
		Endpoint:  cfg.S3Endpoint,
		Bucket:    cfg.S3Bucket,
		AccessKey: cfg.S3AccessKey,
		SecretKey: cfg.S3SecretKey,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: %w", err)
	}
	return storage, nil
}

func newRouter(cfg platform.Config, pool *pgxpool.Pool, storage file.Storage, scanner file.Scanner) http.Handler {
	svc := newServices(pool)
	fileSvc := file.NewService(pool, storage, scanner, file.ConfigFrom(cfg), file.Deps{
		Messenger:  svc.chat,
		TaskAccess: svc.task,
		Publisher:  svc.hub,
		Notifier:   svc.notify,
		Auditor:    svc.audit,
	})

	authHandler := auth.NewHandler(svc.auth, cfg.TrustProxy, svc.hub)
	protected := []interface{ Routes(chi.Router) }{
		org.NewHandler(svc.org),
		audit.NewHandler(svc.audit),
		chat.NewHandler(svc.chat, svc.hub, cfg.AppOrigin),
		file.NewHandler(fileSvc),
		task.NewHandler(svc.task),
		notify.NewHandler(svc.notify),
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.NotFound(platform.NotFoundHandler)
	r.MethodNotAllowed(platform.MethodNotAllowedHandler)
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(platform.RequireOrigin(cfg.AppOrigin))
		authHandler.Routes(api)
		api.Group(func(g chi.Router) {
			g.Use(platform.RequireSession(svc.auth.ResolveSession))
			for _, m := range protected {
				m.Routes(g)
			}
		})
	})
	return r
}
