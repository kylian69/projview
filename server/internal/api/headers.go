package api

import (
	"net/http"
	"strings"
)

// contentSecurityPolicy limite la page à ses propres fichiers (revue du
// 16/12/2026). Les styles en ligne restent permis : attributs style de Svelte
// et d'ECharts. blob: sert aux sons, fabriqués en WAV dans la page (D30).
// worker-src et manifest-src : service worker des notifications et manifeste
// de l'application installable (phase 10, D42).
// frame-ancestors 'none' empêche d'insérer projview dans une autre page, et
// donc d'y piéger un clic sur « Autoriser ».
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; worker-src 'self'; manifest-src 'self'; frame-ancestors 'none'; " +
	"base-uri 'none'; form-action 'self'; object-src 'none'"

// securityHeaders ajoute les en-têtes de sécurité à toutes les réponses.
// HSTS est laissé à Cloudflare : le serveur est aussi servi en HTTP sur le LAN.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// uiCacheControl : les fichiers de assets/ portent une empreinte dans leur nom
// (Vite) et ne changent jamais ; index.html est revalidé à chaque visite.
func uiCacheControl(path string) string {
	if strings.HasPrefix(path, "/assets/") {
		return "public, max-age=31536000, immutable"
	}
	return "no-cache"
}
