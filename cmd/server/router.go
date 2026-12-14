package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform"
)

type modules struct {
	publisher  contract.Publisher
	messenger  contract.Messenger
	channels   contract.DivisionChannels
	notifier   contract.Notifier
	taskAccess contract.TaskAccess
}

func stubModules() modules {
	return modules{
		publisher:  contract.StubPublisher{},
		messenger:  contract.StubMessenger{},
		channels:   contract.StubDivisionChannels{},
		notifier:   contract.StubNotifier{},
		taskAccess: contract.StubTaskAccess{},
	}
}

func newRouter(cfg platform.Config, pool *pgxpool.Pool, mods modules) http.Handler {
	auditSvc := audit.NewService(pool)
	authSvc := auth.NewService(pool, auditSvc)
	orgSvc := org.NewService(pool, mods.channels, mods.publisher, auditSvc)

	authHandler := auth.NewHandler(authSvc, cfg.TrustProxy)
	protected := []interface{ Routes(chi.Router) }{
		org.NewHandler(orgSvc),
		audit.NewHandler(auditSvc),
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.NotFound(platform.NotFoundHandler)
	r.MethodNotAllowed(platform.MethodNotAllowedHandler)
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(platform.RequireOrigin(cfg.AppOrigin))
		authHandler.Routes(api)
		api.Group(func(g chi.Router) {
			g.Use(platform.RequireSession(authSvc.ResolveSession))
			for _, m := range protected {
				m.Routes(g)
			}
		})
	})
	return r
}
