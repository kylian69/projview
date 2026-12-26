// Commande projview-server : API d'ingestion, base et interface web.
//
//	projview-server [serve]     démarre le serveur
//	projview-server healthcheck interroge /api/health en local (healthcheck Docker)
//	projview-server pin-hash    lit le PIN deux fois sur stdin, affiche son empreinte (D40)
//	projview-server vapid-keys  fabrique les clés des notifications Web Push (phase 10)
//	projview-server backup SRC DST  copie cohérente de la base (VACUUM INTO), sans migration
//	projview-server version     affiche la version
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // fuseaux embarqués (PROJVIEW_TZ), l'image n'en fournit pas forcément

	"github.com/kylian69/projview/server/internal/alerts"
	"github.com/kylian69/projview/server/internal/api"
	"github.com/kylian69/projview/server/internal/config"
	"github.com/kylian69/projview/server/internal/live"
	"github.com/kylian69/projview/server/internal/mobiletls"
	"github.com/kylian69/projview/server/internal/pin"
	"github.com/kylian69/projview/server/internal/store"
	"github.com/kylian69/projview/server/internal/ui"
	"github.com/kylian69/projview/server/internal/usage"
	"github.com/kylian69/projview/server/internal/webpush"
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
	case "pin-hash":
		os.Exit(pinHash(os.Stdin, os.Stdout, os.Stderr))
	case "vapid-keys":
		os.Exit(vapidKeys(os.Stdout, os.Stderr))
	case "mobile-key":
		os.Exit(mobileKey(os.Stdout, os.Stderr))
	case "backup":
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage : projview-server backup <base> <copie>")
			os.Exit(2)
		}
		if err := store.Backup(context.Background(), os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintln(os.Stderr, "sauvegarde :", err)
			os.Exit(1)
		}
	case "version", "--version", "-v":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, "commande inconnue : %s (serve, healthcheck, pin-hash, vapid-keys, mobile-key, backup, version)\n", cmd)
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
	// Les heures des messages Discord (reprise, blocage du PIN) suivent
	// PROJVIEW_TZ : l'image n'a pas de fuseau, time.Local y serait UTC.
	time.Local = cfg.Location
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
	if cfg.VAPID != nil {
		al.Push = &alerts.Pusher{Store: st, Sender: &webpush.Sender{VAPID: cfg.VAPID},
			PublicURL: cfg.PublicURL, Location: cfg.Location, Log: log}
	}
	hub := live.NewHub()
	al.OnNotification = func(n store.Notification) { hub.Publish("notification", n) }
	go al.Run(ctx)
	go al.RunDigest(ctx, cfg.DigestAt, cfg.Location)
	go al.RunAppExpiry(ctx, cfg.Location)

	pricing, err := usage.Load(cfg.PricingFile)
	if err != nil {
		return err
	}
	if n, err := st.Reprice(ctx, pricing.Cost); err != nil {
		return fmt.Errorf("recalcul des coûts : %w", err)
	} else if n > 0 {
		log.Info("coûts recalculés", "messages", n)
	}
	go checkpointLoop(ctx, log, st)
	if cfg.RetentionDays > 0 {
		go purgeLoop(ctx, log, "événements", time.Duration(cfg.RetentionDays)*24*time.Hour, st.PurgeEvents)
	}
	go purgeLoop(ctx, log, "patchs non traités", time.Hour, st.PurgePatches)
	go purgeLoop(ctx, log, "connexions de l'interface", api.CookieMaxAge, st.PurgeUISessions)
	go purgeLoop(ctx, log, "envois push", 30*24*time.Hour, st.PurgePushDeliveries)
	if cfg.HistoryRetentionDays > 0 {
		go purgeLoop(ctx, log, "historique", time.Duration(cfg.HistoryRetentionDays)*24*time.Hour, st.PurgeHistory)
	}

	app := &api.Server{
		Store: st, WriteToken: cfg.WriteToken, ReadToken: cfg.ReadToken, MobileToken: cfg.MobileToken,
		Version: version, UI: ui.FS(), Log: log, Alerts: al, Hub: hub,
		Pricing: pricing, ContextAlert: cfg.ContextAlert, PIN: cfg.PermissionPIN,
	}
	h := app.Handler()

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
			"alertes_discord", cfg.DiscordWebhook != "", "resume_quotidien", digestAt(cfg), "push", cfg.VAPID != nil, "mobile", cfg.MobileToken != "", "mobile_tls", mobilePin(cfg), "delai_alerte", cfg.AlertDelay.String(),
			"alerte_contexte", cfg.ContextAlert, "retention_jours", cfg.RetentionDays,
			"retention_historique_jours", cfg.HistoryRetentionDays,
			"tarifs", cfg.PricingFile != "", "pin_autorisations", cfg.PermissionPIN != nil)
		errc <- srv.ListenAndServe()
	}()
	var mobile *http.Server
	if cfg.MobileTLS != nil {
		tlsConf, err := cfg.MobileTLS.Config(time.Now())
		if err != nil {
			return err
		}
		mobile = &http.Server{
			Addr: cfg.MobileTLSAddr, Handler: app.MobileHandler(), TLSConfig: tlsConf,
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
			WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
		}
		go func() {
			// Port facultatif : son échec n'arrête pas projview.
			if err := mobile.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("port HTTPS de l'app", "addr", cfg.MobileTLSAddr, "err", err)
			}
		}()
	}
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("arrêt demandé")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if mobile != nil {
		_ = mobile.Shutdown(shutdownCtx)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// slowCheckpoint est la durée au-delà de laquelle une recopie du journal est
// signalée : le disque de la VM est alors saturé.
const slowCheckpoint = time.Second

// checkpointLoop recopie chaque minute le journal WAL dans la base, hors des
// envois des clients.
func checkpointLoop(ctx context.Context, log *slog.Logger, st *store.Store) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		start := time.Now()
		pages, copied, err := st.Checkpoint(ctx)
		d := time.Since(start)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			log.Error("recopie du journal", "err", err, "duree_ms", d.Milliseconds())
		case d > slowCheckpoint:
			log.Warn("recopie du journal lente", "duree_ms", d.Milliseconds(), "blocs", pages, "recopies", copied)
		}
	}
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

// pinHash lit le PIN deux fois sur stdin (une ligne chacun) et affiche son
// empreinte, à ranger dans Vault puis dans PROJVIEW_PERMISSION_PIN_HASH. Pour
// ne pas afficher le PIN à la saisie :
//
//	read -rsp 'PIN : ' p; echo; printf '%s\n%s\n' "$p" "$p" | projview-server pin-hash; unset p
func pinHash(in io.Reader, out, errOut io.Writer) int {
	sc := bufio.NewScanner(io.LimitReader(in, 1024))
	var lines []string
	for sc.Scan() && len(lines) < 2 {
		lines = append(lines, strings.TrimSpace(sc.Text()))
	}
	if len(lines) != 2 || lines[0] != lines[1] {
		_, _ = fmt.Fprintln(errOut, "le PIN doit être donné deux fois, identique (une ligne chacun)")
		return 1
	}
	h, err := pin.Hash(lines[0])
	if err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 1
	}
	if _, err := fmt.Fprintln(out, h); err != nil {
		return 1
	}
	return 0
}

// vapidKeys affiche une paire de clés VAPID : la clé privée va dans Vault puis
// dans le .env du serveur (PROJVIEW_VAPID_PRIVATE_KEY) ; la clé publique est
// donnée aux navigateurs par le serveur lui-même.
func vapidKeys(stdout, stderr io.Writer) int {
	priv, pub, err := webpush.GenerateKeys()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "clés VAPID :", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "PROJVIEW_VAPID_PRIVATE_KEY=%s\n# clé publique (pour information) : %s\n", priv, pub)
	return 0
}

// mobileKey affiche une clé pour le port HTTPS local de l'app iOS (D46) : la
// clé va dans Vault puis dans le .env du serveur, l'empreinte dans l'app.
func mobileKey(stdout, stderr io.Writer) int {
	priv, err := mobiletls.GenerateKey()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "clé du port HTTPS :", err)
		return 1
	}
	id, err := mobiletls.Parse(priv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "clé du port HTTPS :", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "PROJVIEW_MOBILE_TLS_KEY=%s\n# empreinte publique, à inscrire dans l'app : %s\n", priv, id.Pin())
	return 0
}

// mobilePin donne l'empreinte publique du port HTTPS pour le journal de démarrage.
func mobilePin(cfg config.Config) string {
	if cfg.MobileTLS == nil {
		return "désactivé"
	}
	return cfg.MobileTLS.Pin()
}

// digestAt donne l'heure du résumé quotidien pour le journal de démarrage.
func digestAt(cfg config.Config) string {
	if cfg.DigestAt < 0 || cfg.DiscordWebhook == "" {
		return "désactivé"
	}
	return fmt.Sprintf("%02d:%02d", cfg.DigestAt/60, cfg.DigestAt%60)
}
