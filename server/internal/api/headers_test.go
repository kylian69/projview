package api

import (
	"net/http"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{"/", "/api/health", "/api/sessions", "/api/inconnue"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		for k, want := range map[string]string{
			"Content-Security-Policy": contentSecurityPolicy,
			"X-Content-Type-Options":  "nosniff",
			"X-Frame-Options":         "DENY",
			"Referrer-Policy":         "same-origin",
		} {
			if got := resp.Header.Get(k); got != want {
				t.Errorf("%s : %s = %q, attendu %q", path, k, got, want)
			}
		}
	}
}

func TestUICacheControl(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got := resp.Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("index : Cache-Control = %q", got)
	}
	if got := uiCacheControl("/assets/index-D6oqumim.js"); got != "public, max-age=31536000, immutable" {
		t.Errorf("assets : %q", got)
	}
}
