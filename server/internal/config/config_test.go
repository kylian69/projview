package config

import (
	"strings"
	"testing"
	"time"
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
