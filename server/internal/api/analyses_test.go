package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kylian69/projview/internal/analysisdata"
	"github.com/kylian69/projview/internal/hookdata"
)

func analysisEnv(t *testing.T, key, at string, pct float64, extra string) []byte {
	t.Helper()
	a := analysisdata.Analysis{
		Event: analysisdata.EventAnalysis, Key: key, Root: "/home/dev/p", CreatedAt: at, Trigger: analysisdata.Manual,
		Model: "claude-opus-5-5", CostUSD: 0.2, DurationMS: 19000, NumTurns: 4,
		Result: analysisdata.Result{
			Phase: "Phase 2", Summary: "Résumé " + extra, ProgressPct: pct,
			Milestones: []analysisdata.Milestone{{Title: "Socle", Status: analysisdata.Done, Evidence: "CI"}},
			Risks:      []string{}, NextSteps: []string{"tester"},
		},
	}
	b, _ := json.Marshal(a)
	env, _ := json.Marshal(hookdata.Envelope{Machine: "vm", User: "dev", SentAt: at, Event: b})
	return env
}

func TestAnalysesAPI(t *testing.T) {
	ts := newTestServer(t)
	// Projet inconnu : la recherche et l'envoi répondent 404.
	if code, _ := do(t, "GET", ts.URL+"/api/projects/lookup?key=github.com/moi/p", writeTok, nil); code != 404 {
		t.Fatalf("recherche d'un projet inconnu : %d", code)
	}
	if code, _ := do(t, "POST", ts.URL+"/api/analyses", writeTok, analysisEnv(t, "github.com/moi/p", "2026-12-11T09:00:00Z", 40, "")); code != 404 {
		t.Fatalf("analyse d'un projet inconnu : %d", code)
	}
	code, m := do(t, "POST", ts.URL+"/api/projects", writeTok, snapshotEnv(t, true, "x"))
	if code != 200 {
		t.Fatalf("enregistrement : %d %v", code, m)
	}
	pid := m["id"].(float64)

	// Recherche : jeton d'écriture seulement.
	if code, _ := do(t, "GET", ts.URL+"/api/projects/lookup?key=github.com/moi/p", readTok, nil); code != 401 {
		t.Fatalf("recherche avec le jeton de lecture : %d", code)
	}
	code, m = do(t, "GET", ts.URL+"/api/projects/lookup?key=github.com/moi/p", writeTok, nil)
	if code != 200 || m["id"] != pid || m["registered"] != true {
		t.Fatalf("recherche : %d %v", code, m)
	}

	secret := "ghp_" + strings.Repeat("c", 36)
	if code, _ := do(t, "POST", ts.URL+"/api/analyses", readTok, analysisEnv(t, "github.com/moi/p", "2026-12-11T09:00:00Z", 40, "")); code != 401 {
		t.Fatalf("analyse avec le jeton de lecture : %d", code)
	}
	for _, at := range []struct {
		ts  string
		pct float64
	}{{"2026-12-10T09:00:00Z", 30}, {"2026-12-11T09:00:00Z", 45}} {
		code, m = do(t, "POST", ts.URL+"/api/analyses", writeTok, analysisEnv(t, "github.com/moi/p", at.ts, at.pct, secret))
		if code != 201 {
			t.Fatalf("analyse : %d %v", code, m)
		}
	}
	// Refus : état inconnu, champ inconnu.
	bad := strings.Replace(string(analysisEnv(t, "github.com/moi/p", "2026-12-11T09:00:00Z", 40, "")), `"done"`, `"fini"`, 1)
	if code, _ := do(t, "POST", ts.URL+"/api/analyses", writeTok, []byte(bad)); code != 400 {
		t.Fatalf("état inconnu accepté : %d", code)
	}
	bad = strings.Replace(string(analysisEnv(t, "github.com/moi/p", "2026-12-11T09:00:00Z", 40, "")), `"trigger"`, `"autre":1,"trigger"`, 1)
	if code, _ := do(t, "POST", ts.URL+"/api/analyses", writeTok, []byte(bad)); code != 400 {
		t.Fatalf("champ inconnu accepté : %d", code)
	}

	code, m = do(t, "GET", ts.URL+fmt.Sprintf("/api/projects/%d/analyses", int64(pid)), readTok, nil)
	list, _ := m["analyses"].([]any)
	if code != 200 || len(list) != 2 {
		t.Fatalf("liste : %d %v", code, m)
	}
	first := list[0].(map[string]any)
	res := first["result"].(map[string]any)
	if first["created_at"] != "2026-12-11T09:00:00.000Z" || res["progress_pct"] != float64(45) || first["model"] != "claude-opus-5-5" {
		t.Fatalf("plus récente d'abord : %v", first)
	}
	if strings.Contains(res["summary"].(string), "cccc") {
		t.Fatal("secret non masqué")
	}
	if code, _ := do(t, "GET", ts.URL+fmt.Sprintf("/api/projects/%d/analyses?limit=0", int64(pid)), readTok, nil); code != 400 {
		t.Fatalf("limit=0 : %d", code)
	}
}
