// Commande projview-server : API d'ingestion, base et interface web.
//
//	projview-server [serve]     démarre le serveur
//	projview-server healthcheck interroge /api/health en local (healthcheck Docker)
//	projview-server version     affiche la version
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // fuseaux embarqués (PROJVIEW_TZ), l'image n'en fournit pas forcément

	"github.com/kylian69/projview/server/internal/alerts"
	"github.com/kylian69/projview/server/internal/api"
	"github.com/kylian69/projview/server/internal/config"
	"github.com/kylian69/projview/server/internal/store"
	"github.com/kylian69/projview/server/internal/ui"
	"github.com/kylian69/projview/server/internal/usage"
)

// version est fixée à la compilation : -ldflags "-X main.version=…".
var version = "dev"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		if err := serve(); err != nil {
			slog.Error("arrêt du serveur", "err", err)
			os.Exit(1)
		}
	case "healthcheck":
		os.Exit(healthcheck())
	case "version", "--version", "-v":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, "commande inconnue : %s (serve, healthcheck, version)\n", cmd)
		os.Exit(2)
	}
}

func serve() error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)

	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBPath, store.WithLocation(cfg.Location))
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	al := &alerts.Alerter{
		Store: st, Webhook: cfg.DiscordWebhook, PublicURL: cfg.PublicURL,
		Delay: cfg.AlertDelay, Reasons: cfg.AlertReasons, Log: log,
	}
	go al.Run(ctx)

	pricing, err := usage.Load(cfg.PricingFile)
	if err != nil {
		return err
	}
	if cfg.RetentionDays > 0 {
		go purgeLoop(ctx, log, "événements", time.Duration(cfg.RetentionDays)*24*time.Hour, st.PurgeEvents)
	}
	if cfg.HistoryRetentionDays > 0 {
		go purgeLoop(ctx, log, "historique", time.Duration(cfg.HistoryRetentionDays)*24*time.Hour, st.PurgeHistory)
	}

	h := (&api.Server{
		Store: st, WriteToken: cfg.WriteToken, ReadToken: cfg.ReadToken,
		Version: version, UI: ui.FS(), Log: log, Alerts: al,
		Pricing: pricing, ContextAlert: cfg.ContextAlert,
	}).Handler()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		// Pas de WriteTimeout : le flux SSE garde les réponses ouvertes.
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("démarrage", "addr", cfg.Addr, "db", cfg.DBPath, "version", version,
			"alertes_discord", al.Enabled(), "delai_alerte", cfg.AlertDelay.String(),
			"alerte_contexte", cfg.ContextAlert, "retention_jours", cfg.RetentionDays,
			"retention_historique_jours", cfg.HistoryRetentionDays,
			"tarifs", cfg.PricingFile != "")
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("arrêt demandé")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// purgeLoop supprime chaque jour ce qui est plus ancien que keep : les
// événements (D23), l'historique (D39) ; première purge une minute après le démarrage.
func purgeLoop(ctx context.Context, log *slog.Logger, what string, keep time.Duration,
	purge func(context.Context, time.Time) (int64, error)) {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		n, err := purge(ctx, time.Now().Add(-keep))
		if err != nil {
			log.Error("purge", "quoi", what, "err", err)
		} else if n > 0 {
			log.Info("purge", "quoi", what, "supprimés", n)
		}
		t.Reset(24 * time.Hour)
	}
}

// healthcheck renvoie 0 si /api/health répond 200 sur le port local.
func healthcheck() int {
	addr := os.Getenv("PROJVIEW_ADDR")
	if addr == "" {
		addr = ":8090"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "PROJVIEW_ADDR invalide :", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/api/health", nil) //nolint:gosec // boucle locale, port issu de la configuration
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // idem
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "statut", resp.StatusCode)
		return 1
	}
	return 0
}
