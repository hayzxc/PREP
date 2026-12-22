package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/approval"
	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/avatar"
	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/hris"
	"inventaris-kantor.local/internal/notify"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/task"
)

type services struct {
	hub      *chat.Hub
	audit    *audit.Service
	notify   *notify.Service
	chat     *chat.Service
	task     *task.Service
	auth     *auth.Service
	org      *org.Service
	approval *approval.Service
	hris     *hris.Service
}

func newServices(cfg platform.Config, pool *pgxpool.Pool) (services, error) {
	hub := chat.NewHub()
	auditSvc := audit.NewService(pool)
	notifySvc := notify.NewService(pool)
	chatSvc := chat.NewService(pool, hub, notifySvc, auditSvc)
	approvalSvc := approval.NewService(pool, hub, notifySvc)
	hrisSvc, err := hris.NewService(pool, chatSvc, approvalSvc, approvalSvc, auditSvc, cfg.Office)
	if err != nil {
		return services{}, err
	}
	return services{
		hub:      hub,
		audit:    auditSvc,
		notify:   notifySvc,
		chat:     chatSvc,
		task:     task.NewService(pool, hub, notifySvc),
		auth:     auth.NewService(pool, auditSvc),
		org:      org.NewService(pool, chatSvc, hrisSvc, approvalSvc, hub, auditSvc),
		approval: approvalSvc,
		hris:     hrisSvc,
	}, nil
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

const requestReadTimeout = 30 * time.Second

func noSniff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func isLongLived(r *http.Request) bool {
	return platform.IsWebSocketUpgrade(r) || (r.Method == http.MethodPost && r.URL.Path == "/api/v1/files")
}

func limitReadTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLongLived(r) {
			err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(requestReadTimeout))
			if err != nil && !errors.Is(err, http.ErrNotSupported) {
				platform.WriteError(w, r, fmt.Errorf("set read deadline: %w", err))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func trustProxyExposed(cfg platform.Config) bool {
	if !cfg.TrustProxy {
		return false
	}
	host, _, err := net.SplitHostPort(cfg.ListenAddr)
	if err != nil {
		return true
	}
	if host == "localhost" {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback()
}

func newRouter(cfg platform.Config, pool *pgxpool.Pool, storage file.Storage, scanner file.Scanner) (http.Handler, error) {
	svc, err := newServices(cfg, pool)
	if err != nil {
		return nil, err
	}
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
		approval.NewHandler(svc.approval),
		hris.NewHandler(svc.hris),
		avatar.NewHandler(avatar.NewService(pool, storage, scanner)),
		notify.NewHandler(svc.notify),
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(noSniff)
	r.Use(limitReadTime)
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
	return r, nil
}
