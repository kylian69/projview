package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const exe = "/home/dev/.local/bin/projview"

func sample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "settings", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("JSON invalide : %v\n%s", err, b)
	}
	return m
}

func TestInstallKeepsEverything(t *testing.T) {
	orig := sample(t)
	out, err := Merge(orig, exe, true)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	// Ordre des clés conservé, valeurs intactes (y compris 1.50 et les caractères spéciaux).
	order := []string{`"tui"`, `"theme"`, `"agentPushNotifEnabled"`, `"autoMode"`, `"hooks"`, `"zzz": 1.50`}
	last := -1
	for _, k := range order {
		i := strings.Index(s, k)
		if i < 0 || i < last {
			t.Fatalf("clé %s absente ou déplacée :\n%s", k, s)
		}
		last = i
	}
	if !strings.Contains(s, `<exemple> & \"guillemets\"`) {
		t.Errorf("chaîne altérée :\n%s", s)
	}
	m := decode(t, out)
	hooks := m["hooks"].(map[string]any)
	for _, ev := range Events {
		groups, ok := hooks[ev].([]any)
		if !ok {
			t.Fatalf("%s absent", ev)
		}
		var g map[string]any
		for _, gr := range groups {
			h := gr.(map[string]any)["hooks"].([]any)[0].(map[string]any)
			if h["command"] == `"`+exe+`" hook` {
				g = h
			}
		}
		if g == nil || g["async"] != true || g["type"] != "command" {
			t.Errorf("%s : %v", ev, groups)
		}
	}
	pre := hooks["PreToolUse"].([]any)
	if len(pre) != 2 || pre[0].(map[string]any)["matcher"] != "Bash" {
		t.Errorf("hook existant perdu : %v", pre)
	}
	// Deuxième installation : rien ne change, octet pour octet.
	again, err := Merge(out, exe, true)
	if err != nil || string(again) != s {
		t.Fatalf("installation non idempotente : %v\n%s", err, Diff("a", "b", s, string(again)))
	}
	// Nouveau chemin : mise à jour sans doublon.
	moved, _ := Merge(out, "/opt/projview", true)
	if strings.Contains(string(moved), exe) || strings.Count(string(moved), "/opt/projview") != len(Events)+1 {
		t.Errorf("chemin non mis à jour")
	}
	// Désinstallation : retour au fichier d'origine.
	back, err := Merge(out, exe, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(back) != string(orig) {
		t.Fatalf("désinstallation incomplète :\n%s", Diff("origine", "après", string(orig), string(back)))
	}
}

func TestResumeHook(t *testing.T) {
	out, err := Merge(nil, exe, true)
	if err != nil {
		t.Fatal(err)
	}
	groups := decode(t, out)["hooks"].(map[string]any)["StopFailure"].([]any)
	if len(groups) != 2 {
		t.Fatalf("StopFailure : %v", groups)
	}
	g := groups[1].(map[string]any)
	h := g["hooks"].([]any)[0].(map[string]any)
	if g["matcher"] != "rate_limit" || h["command"] != `"`+exe+`" resume-wait` || h["asyncRewake"] != true ||
		h["timeout"] != float64(ResumeTimeout) || h["async"] != nil {
		t.Fatalf("hook de reprise : %v", g)
	}
	// Installation d'avant la phase 3 ter : le hook de reprise s'ajoute après
	// le hook d'envoi, une seule fois.
	old, _ := Merge(nil, exe, true, Options{NoResume: true})
	if strings.Contains(string(old), "resume-wait") {
		t.Fatal("NoResume ignoré")
	}
	up, _ := Merge(old, exe, true)
	if string(up) != string(out) {
		t.Fatalf("mise à niveau :\n%s", Diff("a", "b", string(out), string(up)))
	}
	// NoResume retire un hook de reprise déjà installé ; la désinstallation aussi.
	if down, _ := Merge(out, exe, true, Options{NoResume: true}); string(down) != string(old) {
		t.Fatalf("NoResume après installation :\n%s", Diff("a", "b", string(old), string(down)))
	}
	if back, _ := Merge(out, exe, false); strings.TrimSpace(string(back)) != "{}" {
		t.Fatalf("désinstallation : %s", back)
	}
}

func TestInstallOnEmptyAndUninstallRemovesHooksKey(t *testing.T) {
	out, err := Merge(nil, exe, true)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Merge(out, exe, false)
	if err != nil || strings.TrimSpace(string(back)) != "{}" {
		t.Fatalf("%v %s", err, back)
	}
}

func TestMixedGroup(t *testing.T) {
	in := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"notify-send fin"},{"type":"command","command":"\"/x/projview\" hook"}]}]}}`
	out, err := Merge([]byte(in), exe, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "projview") || !strings.Contains(string(out), "notify-send fin") {
		t.Fatalf("%s", out)
	}
	out, _ = Merge([]byte(in), exe, true)
	stop := decode(t, out)["hooks"].(map[string]any)["Stop"].([]any)
	if len(stop) != 2 || strings.Count(string(out), "projview") != len(Events)+1 { // +1 : hook de reprise
		t.Fatalf("groupe mixte : %s", out)
	}
}

func TestInvalidRefused(t *testing.T) {
	for _, in := range []string{"{", "[]", `{"hooks":[]}`, `{"a":1} {"b":2}`, `{"hooks":{"Stop":{}}}`} {
		if _, err := Merge([]byte(in), exe, true); err == nil {
			t.Errorf("%q accepté", in)
		}
	}
}

func TestWriteBackupAndMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	orig := sample(t)
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := Merge(orig, exe, true)
	now := time.Date(2026, 12, 11, 14, 5, 9, 0, time.UTC)
	backup, err := Write(path, orig, out, now)
	if err != nil {
		t.Fatal(err)
	}
	if backup != path+".bak-20261211-140509" {
		t.Errorf("sauvegarde : %s", backup)
	}
	b, _ := os.ReadFile(backup)
	st, _ := os.Stat(backup)
	if string(b) != string(orig) || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
		t.Errorf("sauvegarde incorrecte (%v)", st.Mode().Perm())
	}
	st, _ = os.Stat(path)
	got, _ := os.ReadFile(path)
	if string(got) != string(out) || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o644) {
		t.Errorf("écriture incorrecte (%v)", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Errorf("fichiers restants : %d", len(entries))
	}
	// Seconde écriture dans la même seconde : la première sauvegarde est gardée.
	back, _ := Merge(out, exe, false)
	backup2, err := Write(path, out, back, now)
	if err != nil || backup2 != backup+"-2" {
		t.Fatalf("seconde sauvegarde : %q %v", backup2, err)
	}
	if b, _ := os.ReadFile(backup); string(b) != string(orig) {
		t.Fatal("première sauvegarde écrasée")
	}
}

func TestDiff(t *testing.T) {
	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	b := "1\n2\n3\n4\nX\n6\n7\n8\n9\n10\n"
	d := Diff("a", "b", a, b)
	for _, want := range []string{"--- a\n+++ b\n", "-5\n+X\n", "+10\n", " 4\n"} {
		if !strings.Contains(d, want) {
			t.Errorf("différentiel sans %q :\n%s", want, d)
		}
	}
	if Diff("a", "b", a, a) != "" {
		t.Error("différentiel non vide pour deux textes égaux")
	}
}

func TestStatusLineInstallUninstall(t *testing.T) {
	orig := sample(t)
	sl := Options{StatusLine: true}
	out, err := Merge(orig, exe, true, sl)
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, out)
	line := m["statusLine"].(map[string]any)
	if line["type"] != "command" || line["command"] != `"`+exe+`" statusline` {
		t.Fatalf("statusLine : %v", line)
	}
	again, _ := Merge(out, exe, true, sl)
	if string(again) != string(out) {
		t.Error("deuxième installation : changement")
	}
	// Sans l'option : la barre n'est pas touchée à l'installation.
	if noSL, _ := Merge(orig, exe, true); strings.Contains(string(noSL), "statusLine") {
		t.Error("barre installée sans l'option")
	}
	back, err := Merge(out, exe, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(back) != string(orig) {
		t.Errorf("désinstallation : fichier différent de l'original\n%s", Diff("orig", "back", string(orig), string(back)))
	}
}

func TestStatusLineWrapsExisting(t *testing.T) {
	orig := []byte(`{
  "statusLine": {
    "type": "command",
    "command": "~/.claude/barre.sh --mode \"a & b\" <x>",
    "padding": 2,
    "refreshInterval": 10
  },
  "theme": "dark"
}
`)
	out, err := Merge(orig, exe, true, Options{StatusLine: true})
	if err != nil {
		t.Fatal(err)
	}
	line := decode(t, out)["statusLine"].(map[string]any)
	ours, wrap := IsStatusCommand(line["command"].(string))
	if !ours || wrap != `~/.claude/barre.sh --mode "a & b" <x>` {
		t.Fatalf("enveloppe : %v %q", ours, wrap)
	}
	if line["padding"] != float64(2) || line["refreshInterval"] != float64(10) {
		t.Errorf("clés perdues : %v", line)
	}
	if strings.Contains(string(out), `&`) {
		t.Error("échappement HTML dans le fichier")
	}
	// Réinstallation avec un autre chemin : enveloppe conservée.
	out2, _ := Merge(out, "/opt/projview", true, Options{StatusLine: true})
	line = decode(t, out2)["statusLine"].(map[string]any)
	if ours, w := IsStatusCommand(line["command"].(string)); !ours || w != wrap || !strings.HasPrefix(line["command"].(string), `"/opt/projview"`) {
		t.Errorf("réinstallation : %v", line)
	}
	back, err := Merge(out2, exe, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(back) != string(orig) {
		t.Errorf("restitution : %s", back)
	}
}

func TestStatusLineOddCases(t *testing.T) {
	if _, err := Merge([]byte(`{"statusLine":{"type":"static","text":"x"}}`), exe, true, Options{StatusLine: true}); err == nil {
		t.Error("type inconnu accepté")
	}
	if _, err := Merge([]byte(`{"statusLine":"x"}`), exe, true, Options{StatusLine: true}); err == nil {
		t.Error("statusLine non objet accepté")
	}
	// Une barre étrangère n'est pas touchée par la désinstallation.
	other := []byte(`{"statusLine":{"type":"command","command":"ma-barre"}}` + "\n")
	if back, _ := Merge(other, exe, false); string(back) != string(other) {
		t.Errorf("barre étrangère modifiée : %s", back)
	}
	for _, c := range []string{`"/x/projview" statusline --wrap-b64 !!!`, `"/x/autre" statusline`, `projview statusline-x`} {
		if ours, _ := IsStatusCommand(c); ours {
			t.Errorf("%q reconnue", c)
		}
	}
}

func TestWindowsExecForm(t *testing.T) {
	const win = `C:\Users\dev\AppData\Local\Programs\projview\projview.exe`
	opt := Options{StatusLine: true, Windows: true}
	out, err := Merge(nil, win, true, opt)
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, out)
	hooks := m["hooks"].(map[string]any)
	h := hooks["PreToolUse"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	const slashed = "C:/Users/dev/AppData/Local/Programs/projview/projview.exe"
	if h["command"] != slashed || len(h["args"].([]any)) != 1 || h["args"].([]any)[0] != "hook" || h["async"] != true {
		t.Fatalf("hook Windows : %v", h)
	}
	r := hooks["StopFailure"].([]any)[1].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if r["command"] != slashed || r["args"].([]any)[0] != "resume-wait" {
		t.Fatalf("reprise Windows : %v", r)
	}
	if sl := m["statusLine"].(map[string]any)["command"]; sl != `"`+slashed+`" statusline` {
		t.Fatalf("barre Windows : %v", sl)
	}
	// Seconde installation : rien à écrire ; passage de la forme shell à la
	// forme exécutable sans doublon ; désinstallation complète.
	if again, _ := Merge(out, win, true, opt); string(again) != string(out) {
		t.Fatalf("réinstallation :\n%s", Diff("a", "b", string(out), string(again)))
	}
	shell, _ := Merge(nil, win, true, Options{StatusLine: true})
	if up, _ := Merge(shell, win, true, opt); string(up) != string(out) {
		t.Fatalf("forme shell → exécutable :\n%s", Diff("a", "b", string(out), string(up)))
	}
	if back, _ := Merge(out, win, false); strings.TrimSpace(string(back)) != "{}" {
		t.Fatalf("désinstallation : %s", back)
	}
	// Sans Git Bash, PowerShell demande l'opérateur d'appel.
	ps, _ := Merge(nil, win, true, Options{StatusLine: true, Windows: true, PowerShell: true})
	if sl := decode(t, ps)["statusLine"].(map[string]any)["command"]; sl != `& "`+slashed+`" statusline` {
		t.Fatalf("barre PowerShell : %v", sl)
	}
	if back, _ := Merge(ps, win, false); strings.TrimSpace(string(back)) != "{}" {
		t.Fatalf("désinstallation PowerShell : %s", back)
	}
}

func TestCRLFKept(t *testing.T) {
	orig := []byte(strings.ReplaceAll(strings.ReplaceAll(string(sample(t)), "\r\n", "\n"), "\n", "\r\n"))
	out, err := Merge(orig, exe, true, Options{StatusLine: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(out), "\n") != strings.Count(string(out), "\r\n") {
		t.Fatal("fins de ligne mélangées")
	}
	if again, _ := Merge(out, exe, true, Options{StatusLine: true}); string(again) != string(out) {
		t.Fatal("réinstallation non idempotente")
	}
	if back, _ := Merge(out, exe, false); string(back) != string(orig) {
		t.Fatalf("désinstallation :\n%s", Diff("a", "b", string(orig), string(back)))
	}
}

func TestPermissionHook(t *testing.T) {
	base, _ := Merge(nil, exe, true)
	if HasPermissionHook(base) || strings.Contains(string(base), " permission") {
		t.Fatal("hook de réponse installé sans être demandé")
	}
	out, err := Merge(base, exe, true, Options{Permissions: true})
	if err != nil {
		t.Fatal(err)
	}
	groups := decode(t, out)["hooks"].(map[string]any)["PermissionRequest"].([]any)
	if len(groups) != 2 {
		t.Fatalf("PermissionRequest : %v", groups)
	}
	h := groups[1].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if h["command"] != `"`+exe+`" permission` || h["timeout"] != float64(PermissionTimeout) || h["async"] != nil {
		t.Fatalf("hook de réponse : %v", h)
	}
	if !HasPermissionHook(out) {
		t.Fatal("HasPermissionHook")
	}
	if again, _ := Merge(out, exe, true, Options{Permissions: true}); string(again) != string(out) {
		t.Fatal("réinstallation non idempotente")
	}
	if down, _ := Merge(out, exe, true); string(down) != string(base) {
		t.Fatalf("retrait :\n%s", Diff("a", "b", string(base), string(down)))
	}
	if back, _ := Merge(out, exe, false); strings.TrimSpace(string(back)) != "{}" {
		t.Fatalf("désinstallation : %s", back)
	}
	// Windows : forme exécutable.
	win, _ := Merge(nil, `C:\p\projview.exe`, true, Options{Permissions: true, Windows: true})
	if !HasPermissionHook(win) || !strings.Contains(string(win), `"permission"`) {
		t.Fatalf("Windows : %s", win)
	}
}
