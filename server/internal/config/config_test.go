package config

import (
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/mobiletls"
	"github.com/kylian69/projview/server/internal/pin"
	"github.com/kylian69/projview/server/internal/webpush"
)

func setTokens(t *testing.T) {
	t.Setenv("PROJVIEW_WRITE_TOKEN", "0123456789abcdef-ecriture")
	t.Setenv("PROJVIEW_READ_TOKEN", "0123456789abcdef-lecture")
}

func TestDefaults(t *testing.T) {
	setTokens(t)
	c, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8090" || c.AlertDelay != 5*time.Second || !c.AlertReasons["permission"] || !c.AlertReasons["idle"] || c.DiscordWebhook != "" {
		t.Fatalf("%+v", c)
	}
}

func TestAlertSettings(t *testing.T) {
	setTokens(t)
	t.Setenv("PROJVIEW_DISCORD_WEBHOOK", "https://discord.com/api/webhooks/1/abc")
	t.Setenv("PROJVIEW_PUBLIC_URL", "http://192.168.1.21:8090/")
	t.Setenv("PROJVIEW_ALERT_DELAY", "0s")
	t.Setenv("PROJVIEW_ALERT_REASONS", "permission, input")
	c, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "http://192.168.1.21:8090" || c.AlertDelay != 0 || c.AlertReasons["idle"] || !c.AlertReasons["input"] {
		t.Fatalf("%+v", c)
	}
}

func TestInvalid(t *testing.T) {
	setTokens(t)
	t.Setenv("PROJVIEW_DISCORD_WEBHOOK", "http://discord.com/api/webhooks/1/secret-xyz")
	t.Setenv("PROJVIEW_ALERT_DELAY", "bientôt")
	_, err := FromEnv()
	if err == nil || !strings.Contains(err.Error(), "WEBHOOK") || !strings.Contains(err.Error(), "ALERT_DELAY") {
		t.Fatalf("%v", err)
	}
	if strings.Contains(err.Error(), "secret-xyz") {
		t.Fatal("URL du webhook dans l'erreur")
	}
	t.Setenv("PROJVIEW_WRITE_TOKEN", "court")
	if _, err := FromEnv(); err == nil {
		t.Fatal("jeton court accepté")
	}
}

func TestUsageSettings(t *testing.T) {
	setTokens(t)
	c, err := FromEnv()
	if err != nil || c.ContextAlert != 0 || c.RetentionDays != 30 || c.PricingFile != "" {
		t.Fatalf("défauts : %+v %v", c, err)
	}
	t.Setenv("PROJVIEW_CONTEXT_ALERT", "80%")
	t.Setenv("PROJVIEW_EVENTS_RETENTION_DAYS", "0")
	t.Setenv("PROJVIEW_PRICING_FILE", "/data/tarifs.json")
	c, err = FromEnv()
	if err != nil || c.ContextAlert != 80 || c.RetentionDays != 0 || c.PricingFile != "/data/tarifs.json" {
		t.Fatalf("%+v %v", c, err)
	}
	t.Setenv("PROJVIEW_CONTEXT_ALERT", "150")
	t.Setenv("PROJVIEW_EVENTS_RETENTION_DAYS", "-1")
	_, err = FromEnv()
	if err == nil || !strings.Contains(err.Error(), "CONTEXT_ALERT") || !strings.Contains(err.Error(), "RETENTION") {
		t.Fatalf("%v", err)
	}
}

func TestTimeZone(t *testing.T) {
	setTokens(t)
	c, err := FromEnv()
	if err != nil || c.Location.String() != "Europe/Paris" {
		t.Fatalf("défaut : %v, %v", c.Location, err)
	}
	t.Setenv("PROJVIEW_TZ", "America/New_York")
	if c, err = FromEnv(); err != nil || c.Location.String() != "America/New_York" {
		t.Fatalf("réglé : %v, %v", c.Location, err)
	}
	t.Setenv("PROJVIEW_TZ", "Mars/Olympus")
	if _, err = FromEnv(); err == nil || !strings.Contains(err.Error(), "PROJVIEW_TZ") {
		t.Fatalf("invalide : %v", err)
	}
}

func TestHistoryRetention(t *testing.T) {
	setTokens(t)
	if c, err := FromEnv(); err != nil || c.HistoryRetentionDays != 0 {
		t.Fatalf("défaut : %d, %v", c.HistoryRetentionDays, err)
	}
	t.Setenv("PROJVIEW_HISTORY_RETENTION_DAYS", "365")
	if c, err := FromEnv(); err != nil || c.HistoryRetentionDays != 365 {
		t.Fatalf("réglé : %d, %v", c.HistoryRetentionDays, err)
	}
	t.Setenv("PROJVIEW_HISTORY_RETENTION_DAYS", "-1")
	if _, err := FromEnv(); err == nil {
		t.Fatal("valeur négative acceptée")
	}
}

func TestPermissionPIN(t *testing.T) {
	setTokens(t)
	c, err := FromEnv()
	if err != nil || c.PermissionPIN != nil {
		t.Fatalf("sans empreinte : %v %v", c.PermissionPIN, err)
	}
	h, err := pin.HashWith("123456", pin.MinIterations)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROJVIEW_PERMISSION_PIN_HASH", h)
	if c, err = FromEnv(); err != nil || c.PermissionPIN == nil || !c.PermissionPIN.Check("123456").OK {
		t.Fatalf("avec empreinte : %v", err)
	}
	t.Setenv("PROJVIEW_PERMISSION_PIN_HASH", "123456")
	if _, err := FromEnv(); err == nil || strings.Contains(err.Error(), "123456") {
		t.Fatalf("empreinte invalide : %v", err)
	}
}

func TestVAPID(t *testing.T) {
	setTokens(t)
	priv, pub, err := webpush.GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROJVIEW_PUBLIC_URL", "https://projview.example")
	t.Setenv("PROJVIEW_VAPID_PRIVATE_KEY", priv)
	c, err := FromEnv()
	if err != nil || c.VAPID == nil || c.VAPID.PublicKey() != pub || c.VAPID.Subject != "https://projview.example" {
		t.Fatalf("VAPID : %+v %v", c.VAPID, err)
	}
	// Clé invalide : refusée, sans être recopiée dans l'erreur.
	t.Setenv("PROJVIEW_VAPID_PRIVATE_KEY", "clé-secrète-invalide")
	if _, err := FromEnv(); err == nil || strings.Contains(err.Error(), "clé-secrète") {
		t.Fatalf("clé invalide : %v", err)
	}
	// Sans sujet ni adresse publique : refusée.
	t.Setenv("PROJVIEW_VAPID_PRIVATE_KEY", priv)
	t.Setenv("PROJVIEW_PUBLIC_URL", "")
	if _, err := FromEnv(); err == nil {
		t.Fatal("clé sans sujet acceptée")
	}
}

func TestDigestAt(t *testing.T) {
	setTokens(t)
	c, err := FromEnv()
	if err != nil || c.DigestAt != -1 {
		t.Fatalf("défaut : %d %v", c.DigestAt, err)
	}
	t.Setenv("PROJVIEW_DIGEST_AT", "08:30")
	if c, err = FromEnv(); err != nil || c.DigestAt != 8*60+30 {
		t.Fatalf("08:30 : %d %v", c.DigestAt, err)
	}
	for _, bad := range []string{"8h30", "25:00", "08:61"} {
		t.Setenv("PROJVIEW_DIGEST_AT", bad)
		if _, err := FromEnv(); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

func TestMobileToken(t *testing.T) {
	setTokens(t)
	if c, err := FromEnv(); err != nil || c.MobileToken != "" {
		t.Fatalf("défaut : %v", err)
	}
	good := strings.Repeat("ab", 32)
	t.Setenv("PROJVIEW_MOBILE_TOKEN", " "+good+" ")
	if c, err := FromEnv(); err != nil || c.MobileToken != good {
		t.Fatalf("jeton valide refusé : %v", err)
	}
	t.Setenv("PROJVIEW_MOBILE_TOKEN", "trop-court-xyz")
	if _, err := FromEnv(); err == nil || strings.Contains(err.Error(), "trop-court-xyz") {
		t.Fatalf("jeton court : %v", err)
	}
	t.Setenv("PROJVIEW_READ_TOKEN", good)
	t.Setenv("PROJVIEW_MOBILE_TOKEN", good)
	if _, err := FromEnv(); err == nil || strings.Contains(err.Error(), good) {
		t.Fatal("jeton de lecture accepté comme jeton mobile, ou jeton dans l'erreur")
	}
}

func TestMobileTLS(t *testing.T) {
	setTokens(t)
	if c, err := FromEnv(); err != nil || c.MobileTLS != nil || c.MobileTLSAddr != ":8443" {
		t.Fatalf("défaut : %v", err)
	}
	key, err := mobiletls.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROJVIEW_MOBILE_TLS_KEY", key)
	if _, err := FromEnv(); err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("clé acceptée sans jeton mobile : %v", err)
	}
	t.Setenv("PROJVIEW_MOBILE_TOKEN", strings.Repeat("ab", 32))
	if c, err := FromEnv(); err != nil || c.MobileTLS == nil {
		t.Fatalf("clé valide refusée : %v", err)
	}
	t.Setenv("PROJVIEW_MOBILE_TLS_KEY", "cle-illisible-xyz")
	if _, err := FromEnv(); err == nil || strings.Contains(err.Error(), "cle-illisible-xyz") {
		t.Fatalf("clé illisible : %v", err)
	}
}
