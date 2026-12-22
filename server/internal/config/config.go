// Package config lit la configuration du serveur dans les variables d'environnement.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/server/internal/mobiletls"
	"github.com/kylian69/projview/server/internal/pin"
	"github.com/kylian69/projview/server/internal/webpush"
)

// Config du serveur.
type Config struct {
	Addr       string // adresse d'écoute, par ex. ":8090"
	DBPath     string // chemin du fichier SQLite
	WriteToken string // jeton d'écriture (machines émettrices)
	ReadToken  string // jeton de lecture (interface, API de lecture)
	// MobileToken ouvre le seul résumé de l'iPhone (D45) ; vide : route désactivée.
	MobileToken string
	// MobileTLS est la clé du port HTTPS local de l'app (D46), écouté sur
	// MobileTLSAddr ; nil : port fermé.
	MobileTLS     *mobiletls.Identity
	MobileTLSAddr string

	DiscordWebhook string          // URL du webhook Discord (secret), vide : pas d'alerte
	PublicURL      string          // URL de l'interface, pour le lien des alertes
	AlertDelay     time.Duration   // attente avant d'alerter (5 s par défaut)
	AlertReasons   map[string]bool // motifs d'attente qui déclenchent une alerte

	ContextAlert  float64 // seuil d'alerte de contexte en %, 0 : désactivée
	PricingFile   string  // tarifs remplaçant ou complétant la table intégrée
	RetentionDays int     // durée de conservation des événements, 0 : sans limite
	// HistoryRetentionDays borne l'historique (D39), 0 : sans limite.
	HistoryRetentionDays int

	Location *time.Location // fuseau des jours et des heures des statistiques

	// PermissionPIN vérifie le PIN des autorisations depuis l'interface (D40) ;
	// nil : aucune autorisation n'est accordée depuis l'interface.
	PermissionPIN *pin.Checker

	// VAPID signe les notifications Web Push (phase 10, D42) ; nil : push désactivé.
	VAPID *webpush.VAPID

	// DigestAt est l'heure du résumé quotidien sur Discord, en minutes après
	// minuit dans le fuseau Location (phase 10, F3) ; -1 : pas de résumé.
	DigestAt int
}

// FromEnv lit PROJVIEW_ADDR, PROJVIEW_DB, PROJVIEW_WRITE_TOKEN, PROJVIEW_READ_TOKEN,
// PROJVIEW_DISCORD_WEBHOOK, PROJVIEW_PUBLIC_URL, PROJVIEW_ALERT_DELAY et
// PROJVIEW_ALERT_REASONS, PROJVIEW_CONTEXT_ALERT, PROJVIEW_PRICING_FILE et
// PROJVIEW_EVENTS_RETENTION_DAYS, PROJVIEW_HISTORY_RETENTION_DAYS, PROJVIEW_TZ,
// PROJVIEW_PERMISSION_PIN_HASH, PROJVIEW_VAPID_PRIVATE_KEY, PROJVIEW_VAPID_SUBJECT
// PROJVIEW_DIGEST_AT, PROJVIEW_MOBILE_TOKEN, PROJVIEW_MOBILE_TLS_KEY et
// PROJVIEW_MOBILE_TLS_ADDR.
// Les deux jetons sont obligatoires.
func FromEnv() (Config, error) {
	c := Config{
		Addr:          env("PROJVIEW_ADDR", ":8090"),
		DBPath:        env("PROJVIEW_DB", "/data/projview.db"),
		WriteToken:    strings.TrimSpace(os.Getenv("PROJVIEW_WRITE_TOKEN")),
		ReadToken:     strings.TrimSpace(os.Getenv("PROJVIEW_READ_TOKEN")),
		MobileToken:   strings.TrimSpace(os.Getenv("PROJVIEW_MOBILE_TOKEN")),
		MobileTLSAddr: env("PROJVIEW_MOBILE_TLS_ADDR", ":8443"),

		DiscordWebhook: strings.TrimSpace(os.Getenv("PROJVIEW_DISCORD_WEBHOOK")),
		PublicURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("PROJVIEW_PUBLIC_URL")), "/"),
		AlertDelay:     5 * time.Second,
		AlertReasons:   map[string]bool{},
		PricingFile:    strings.TrimSpace(os.Getenv("PROJVIEW_PRICING_FILE")),
		RetentionDays:  30,
		DigestAt:       -1,
	}
	var errs []error
	tz := env("PROJVIEW_TZ", "Europe/Paris")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		errs = append(errs, fmt.Errorf("PROJVIEW_TZ invalide (%q), exemple : Europe/Paris", tz))
		loc = time.UTC
	}
	c.Location = loc
	if v := strings.TrimSpace(os.Getenv("PROJVIEW_CONTEXT_ALERT")); v != "" {
		f, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64)
		if err != nil || f <= 0 || f > 100 {
			errs = append(errs, fmt.Errorf("PROJVIEW_CONTEXT_ALERT invalide (%q), exemple : 80", v))
		}
		c.ContextAlert = f
	}
	if v := strings.TrimSpace(os.Getenv("PROJVIEW_EVENTS_RETENTION_DAYS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			errs = append(errs, fmt.Errorf("PROJVIEW_EVENTS_RETENTION_DAYS invalide (%q), exemple : 30 (0 : sans limite)", v))
		}
		c.RetentionDays = n
	}
	if v := strings.TrimSpace(os.Getenv("PROJVIEW_HISTORY_RETENTION_DAYS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			errs = append(errs, fmt.Errorf("PROJVIEW_HISTORY_RETENTION_DAYS invalide (%q), exemple : 365 (0 : sans limite)", v))
		}
		c.HistoryRetentionDays = n
	}
	if v := os.Getenv("PROJVIEW_ALERT_DELAY"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			errs = append(errs, fmt.Errorf("PROJVIEW_ALERT_DELAY invalide (%q), exemple : 5s", v))
		}
		c.AlertDelay = d
	}
	reasons := env("PROJVIEW_ALERT_REASONS", "permission,input,elicitation,idle")
	for _, r := range strings.Split(reasons, ",") {
		if r = strings.TrimSpace(r); r != "" {
			c.AlertReasons[r] = true
		}
	}
	if v := strings.TrimSpace(os.Getenv("PROJVIEW_DIGEST_AT")); v != "" {
		t, err := time.Parse("15:04", v)
		if err != nil {
			errs = append(errs, fmt.Errorf("PROJVIEW_DIGEST_AT invalide (%q), exemple : 08:30 (vide : pas de résumé)", v))
		} else {
			c.DigestAt = t.Hour()*60 + t.Minute()
		}
	}
	if c.DiscordWebhook != "" {
		// Le message d'erreur ne reprend pas l'URL : elle contient le secret du webhook.
		if u, err := url.Parse(c.DiscordWebhook); err != nil || u.Scheme != "https" || u.Host == "" {
			errs = append(errs, errors.New("PROJVIEW_DISCORD_WEBHOOK invalide (URL https attendue)"))
		}
	}
	if c.PublicURL != "" {
		if u, err := url.Parse(c.PublicURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			errs = append(errs, errors.New("PROJVIEW_PUBLIC_URL invalide (http:// ou https:// attendu)"))
		}
	}
	if v := strings.TrimSpace(os.Getenv("PROJVIEW_PERMISSION_PIN_HASH")); v != "" {
		p, err := pin.Parse(v, pin.MinIterations)
		if err != nil {
			errs = append(errs, fmt.Errorf("PROJVIEW_PERMISSION_PIN_HASH : %w (à produire avec « projview-server pin-hash »)", err))
		}
		c.PermissionPIN = p
	}
	if v := strings.TrimSpace(os.Getenv("PROJVIEW_VAPID_PRIVATE_KEY")); v != "" {
		// Sujet VAPID : l'adresse de projview par défaut, pour ne publier
		// aucune adresse e-mail auprès des services de push.
		subject := env("PROJVIEW_VAPID_SUBJECT", c.PublicURL)
		if subject == "" {
			errs = append(errs, errors.New("PROJVIEW_VAPID_SUBJECT ou PROJVIEW_PUBLIC_URL requis avec PROJVIEW_VAPID_PRIVATE_KEY"))
		} else if vp, err := webpush.ParseVAPID(v, subject); err != nil {
			// Le message ne reprend pas la clé : c'est un secret.
			errs = append(errs, fmt.Errorf("PROJVIEW_VAPID_PRIVATE_KEY : %w (clé produite par « projview-server vapid-keys » ; "+
				"sujet pris dans PROJVIEW_VAPID_SUBJECT, sinon PROJVIEW_PUBLIC_URL, en https://)", err))
		} else {
			c.VAPID = vp
		}
	}
	if len(c.WriteToken) < 16 {
		errs = append(errs, errors.New("PROJVIEW_WRITE_TOKEN absent ou trop court (16 caractères minimum)"))
	}
	if len(c.ReadToken) < 16 {
		errs = append(errs, errors.New("PROJVIEW_READ_TOKEN absent ou trop court (16 caractères minimum)"))
	}
	if c.MobileToken != "" {
		if len(c.MobileToken) < 32 {
			errs = append(errs, errors.New("PROJVIEW_MOBILE_TOKEN trop court (32 caractères minimum)"))
		}
		if c.MobileToken == c.ReadToken || c.MobileToken == c.WriteToken {
			errs = append(errs, errors.New("PROJVIEW_MOBILE_TOKEN doit être différent des jetons de lecture et d'écriture"))
		}
	}
	if v := strings.TrimSpace(os.Getenv("PROJVIEW_MOBILE_TLS_KEY")); v != "" {
		id, err := mobiletls.Parse(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("PROJVIEW_MOBILE_TLS_KEY : %w (à produire avec « projview-server mobile-key »)", err))
		}
		if c.MobileToken == "" {
			errs = append(errs, errors.New("PROJVIEW_MOBILE_TLS_KEY demande PROJVIEW_MOBILE_TOKEN"))
		}
		c.MobileTLS = id
	}
	return c, errors.Join(errs...)
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
