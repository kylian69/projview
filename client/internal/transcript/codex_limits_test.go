package transcript

import "testing"

func TestCodexQuotas(t *testing.T) {
	five := &codexWindow{Used: 78, Minutes: 300, Resets: 1797895494}
	week := &codexWindow{Used: 34, Minutes: 10080, Resets: 1798445778}
	const ts = "2026-12-22T09:00:00.000Z"
	st := (&codexLimits{ID: "codex", Primary: five, Secondary: week}).status("codex-a", "/w", ts)
	if st == nil || st.FiveHour.UsedPercentage != 78 || st.SevenDay.ResetsAt != 1798445778 {
		t.Fatalf("%+v", st)
	}
	// Une seule fenêtre, en deuxième ou première place.
	if st := (&codexLimits{Primary: week}).status("codex-a", "/w", ts); st == nil || st.FiveHour != nil || st.SevenDay == nil {
		t.Errorf("semaine seule : %+v", st)
	}
	for name, l := range map[string]*codexLimits{"absent": nil, "vide": {ID: "codex"}, "autre produit": {ID: "autre", Primary: five},
		"fenêtre inconnue": {Primary: &codexWindow{Used: 1, Minutes: 60}}, "hors bornes": {Primary: &codexWindow{Used: -1, Minutes: 300}}} {
		if st := l.status("codex-a", "/w", ts); st != nil {
			t.Errorf("%s : %+v", name, st)
		}
	}
}
