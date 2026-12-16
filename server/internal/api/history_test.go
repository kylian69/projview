package api

import "testing"

func TestHistoryRoute(t *testing.T) {
	ts := newTestServer(t)
	for _, f := range []string{"pre_tool_use.json", "stop.json"} {
		if code, m := do(t, "POST", ts.URL+"/api/events", writeTok, fixture(t, f)); code != 201 {
			t.Fatalf("%s : %d %v", f, code, m)
		}
	}
	if code, _ := do(t, "GET", ts.URL+"/api/history", writeTok, nil); code != 401 {
		t.Errorf("jeton d'écriture : %d, attendu 401", code)
	}
	code, m := do(t, "GET", ts.URL+"/api/history", readTok, nil)
	if code != 200 || len(m["sessions"].([]any)) != 1 {
		t.Fatalf("journal : %d %v", code, m)
	}
	for _, q := range []string{"q=%22%28NEAR", "q=ls&kind=command,file", "project=none&from=2026-12-01&to=2026-12-31"} {
		if code, m := do(t, "GET", ts.URL+"/api/history?"+q, readTok, nil); code != 200 {
			t.Errorf("%s : %d %v", q, code, m)
		}
	}
	for _, q := range []string{"kind=lecture", "project=x", "from=hier", "limit=500"} {
		if code, m := do(t, "GET", ts.URL+"/api/history?"+q, readTok, nil); code != 400 {
			t.Errorf("%s : %d %v", q, code, m)
		}
	}
}
