package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"

	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/internal/shared/config"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/internal/shared/outbox"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityInfra "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	identityHttp "github.com/dexotic/dexotic-lms/internal/identity/transport/http"
	orgInfra "github.com/dexotic/dexotic-lms/internal/organization/infrastructure/postgres"

	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	provisionPolicy "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/policy"
	tenancyInfra "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/postgres"
	tenancyHttp "github.com/dexotic/dexotic-lms/internal/tenancy/transport/http"
)

// Version is the provisional API version (reversible at G1).
const Version = "v0.0.0-wp01-provisional"

func main() {
	// Local-only .env loading; production uses secret store. Missing file is fine.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	policy, err := provisionPolicy.Parse(cfg.ProvisioningPolicyJSON)
	if err != nil {
		log.Fatalf("provisioning configuration: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	clk := clock.SystemClock{}
	ob := outbox.NoopPublisher{}

	identityUserRepo := identityInfra.NewUserRepo(pool.Inner())
	identitySessionRepo := identityInfra.NewSessionRepo(pool.Inner())
	userSvc := identityApp.NewUserService(identityUserRepo, identitySessionRepo, clk)
	identityHandler := identityHttp.NewHandler(userSvc)

	tenancyTenantRepo := tenancyInfra.NewTenantRepo(pool.Inner())
	tenancyMembershipRepo := tenancyInfra.NewMembershipRepo(pool.Inner())
	tenancyInvitationRepo := tenancyInfra.NewInvitationRepo(pool.Inner())
	var selector tenancyApp.InitialPlanSelector
	var bootstrap tenancyInfra.InitialOrganizationBootstrapper
	if policy != nil {
		selector = policy
		bootstrap = orgInfra.NewOrganizationBootstrapper(policy)
	}
	tenancySvc := tenancyApp.NewTenantService(
		tenancyTenantRepo,
		tenancyMembershipRepo,
		tenancyInvitationRepo,
		ob,
		clk,
		tenancyInfra.NewProvisioner(pool.Inner(), bootstrap),
		selector,
	)
	tenancyHandler := tenancyHttp.NewHandler(tenancySvc)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(10 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		httpapi.WriteJSON(w, req, http.StatusOK, httpapi.Health{Status: "ok", Version: Version})
	})

	r.Route("/api/v1", func(v chi.Router) {
		v.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
			httpapi.WriteJSON(w, req, http.StatusOK, httpapi.Health{Status: "ok", Version: Version})
		})
		identityHandler.Route(v)
		tenancyHandler.Route(v)
	})

	srv := &http.Server{Addr: cfg.APIAddr, Handler: r}

	go func() {
		log.Printf("api listening addr=%s env=%s version=%s", cfg.APIAddr, cfg.Env, Version)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}
