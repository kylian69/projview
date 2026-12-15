package api

import "testing"

func TestStatsRoute(t *testing.T) {
	ts := newTestServer(t)
	for _, f := range []string{"pre_tool_use.json", "notification_permission.json", "stop.json"} {
		if code, m := do(t, "POST", ts.URL+"/api/events", writeTok, fixture(t, f)); code != 201 {
			t.Fatalf("%s : %d %v", f, code, m)
		}
	}
	if code, _ := do(t, "GET", ts.URL+"/api/stats", writeTok, nil); code != 401 {
		t.Errorf("jeton d'écriture : %d, attendu 401", code)
	}
	code, m := do(t, "GET", ts.URL+"/api/stats?from=2026-12-05&to=2026-12-11", readTok, nil)
	if code != 200 || m["bucket"] != "day" || m["tz"] != "Europe/Paris" || len(m["buckets"].([]any)) != 7 {
		t.Fatalf("statistiques : %d %v", code, m)
	}
	if m["previous"] == nil || len(m["machines"].([]any)) != 1 {
		t.Errorf("période précédente ou machines : %v", m)
	}
	for _, q := range []string{"from=hier", "from=2026-12-11&to=2026-12-01", "project=abc", "project=-2"} {
		if code, m := do(t, "GET", ts.URL+"/api/stats?"+q, readTok, nil); code != 400 {
			t.Errorf("%s : %d %v", q, code, m)
		}
	}
	for _, q := range []string{"", "project=none", "project=3&machine=vm-exemple"} {
		if code, m := do(t, "GET", ts.URL+"/api/stats?"+q, readTok, nil); code != 200 {
			t.Errorf("%s : %d %v", q, code, m)
		}
	}
}
