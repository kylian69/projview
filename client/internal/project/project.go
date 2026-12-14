// Package project détecte le projet d'un dossier et en prend un instantané :
// racine, identité (remote normalisé), branche, commits, dossiers, langages,
// stack, description, cases à cocher et TODO (PLAN.md §2 et §3, D25, D26).
//
// La détection n'exécute que la commande git, en lecture et sans verrou
// optionnel (GIT_OPTIONAL_LOCKS=0) : elle ne gêne pas le travail en cours
// dans le dépôt. Elle respecte le délai du contexte : délai dépassé, elle
// rend ce qu'elle a (Partial) au lieu d'une erreur.
package project

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/projectdata"
)

// Options règle une détection.
type Options struct {
	Machine  string           // nom de la machine (clé d'un dépôt sans remote)
	Commits  int              // commits envoyés (100 par défaut)
	MaxFiles int              // fichiers examinés (50 000 par défaut)
	Now      func() time.Time // horloge (tests)
	Git      string           // commande git ("git" par défaut)
}

func (o *Options) defaults() {
	if o.Commits <= 0 {
		o.Commits = 100
	}
	if o.Commits > projectdata.MaxCommits {
		o.Commits = projectdata.MaxCommits
	}
	if o.MaxFiles <= 0 {
		o.MaxFiles = 50_000
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Git == "" {
		o.Git = "git"
	}
}

// Dossiers jamais parcourus ni comptés.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true,
	".venv": true, "venv": true, "__pycache__": true, ".terraform": true,
	"target": true, ".cache": true, ".next": true, ".svelte-kit": true,
}

// ErrNoDir signale un dossier absent ou illisible.
var ErrNoDir = errors.New("dossier introuvable")

// Root renvoie la racine Git qui contient dir (worktree compris), ou "" hors
// dépôt.
func Root(ctx context.Context, dir string, o Options) string {
	o.defaults()
	out, err := git(ctx, o, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return filepath.Clean(strings.TrimSpace(out))
}

// Detect prend l'instantané du projet qui contient dir. Hors dépôt Git, le
// dossier lui-même est le projet (clé machine:chemin).
func Detect(ctx context.Context, dir string, o Options) (*projectdata.Snapshot, error) {
	o.defaults()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, ErrNoDir
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return nil, ErrNoDir
	}
	s := &projectdata.Snapshot{
		Event: projectdata.EventSnapshot,
		TS:    o.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
	}
	root := Root(ctx, abs, o)
	var files []string
	if root != "" {
		s.Git = true
		s.Root = root
		files = gitFiles(ctx, o, root, s)
	} else {
		s.Root = abs
		files = walkFiles(ctx, abs, o.MaxFiles, s)
	}
	s.Name = filepath.Base(s.Root)
	s.Key = LocalKey(o.Machine, s.Root)
	if s.Git {
		gitIdentity(ctx, o, s)
		gitCommits(ctx, o, s)
	}
	recent := map[string]int{}
	if s.Git {
		recent = gitRecent(ctx, o, s.Root, o.Now())
	}
	s.FileCount = len(files)
	s.Dirs = dirs(s.Root, files, recent)
	s.Languages = languages(files)
	s.Stack = stack(s.Root, files)
	s.Description = description(s.Root, files)
	s.HasClaudeMD = contains(files, "CLAUDE.md")
	s.Sections, s.Checked, s.Total = checkboxes(s.Root, files)
	if s.Git {
		s.Todos, s.TodoCount = gitTodos(ctx, o, s.Root)
	}
	if ctx.Err() != nil {
		s.Partial = true
	}
	Fit(s)
	return s, nil
}

// LocalKey est la clé d'un projet sans remote : machine et chemin absolu.
func LocalKey(machine, root string) string {
	if machine == "" {
		machine = "machine"
	}
	return machine + ":" + filepath.ToSlash(projectdata.NormPath(root))
}

func git(ctx context.Context, o Options, dir string, args ...string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	cmd := exec.CommandContext(ctx, o.Git, append([]string{"-C", dir}, args...)...) //nolint:gosec // arguments fixes, dossier du projet
	cmd.Env = append(os.Environ(),
		"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
	)
	var out bytes.Buffer
	cmd.Stdout = &limitWriter{w: &out, n: 32 << 20}
	if err := cmd.Run(); err != nil {
		return out.String(), err
	}
	return out.String(), nil
}

// limitWriter coupe la sortie d'une commande au-delà de n octets.
type limitWriter struct {
	w *bytes.Buffer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.w.Len()+len(p) > l.n {
		p = p[:max(0, l.n-l.w.Len())]
	}
	l.w.Write(p)
	return len(p), nil
}

func gitFiles(ctx context.Context, o Options, root string, s *projectdata.Snapshot) []string {
	out, err := git(ctx, o, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil && out == "" {
		return nil
	}
	var files []string
	for _, f := range strings.Split(out, "\x00") {
		if f == "" || skipped(f) {
			continue
		}
		if len(files) >= o.MaxFiles {
			s.Partial = true
			break
		}
		files = append(files, f)
	}
	return files
}

func walkFiles(ctx context.Context, root string, maxFiles int, s *projectdata.Snapshot) []string {
	var files []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil || len(files) >= maxFiles {
			s.Partial = true
			return filepath.SkipAll
		}
		if d.IsDir() {
			if p != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err == nil {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func skipped(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if skipDirs[part] {
			return true
		}
	}
	return false
}

func contains(files []string, name string) bool {
	for _, f := range files {
		if f == name {
			return true
		}
	}
	return false
}

func gitIdentity(ctx context.Context, o Options, s *projectdata.Snapshot) {
	if out, err := git(ctx, o, s.Root, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		s.Branch = strings.TrimSpace(out)
	}
	remotes, _ := git(ctx, o, s.Root, "remote")
	name := ""
	for _, r := range strings.Fields(remotes) {
		if name == "" || r == "origin" {
			name = r
		}
	}
	if name == "" {
		return
	}
	out, err := git(ctx, o, s.Root, "remote", "get-url", name)
	if err != nil {
		return
	}
	if key, web := NormalizeRemote(strings.TrimSpace(out)); key != "" {
		s.Key = key
		s.WebURL = web
		s.Name = path.Base(key)
	}
}

var scpRe = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

// NormalizeRemote rend la clé d'un remote Git (hôte/chemin, sans schéma,
// identifiants, port ni .git) et son adresse web pour les hébergeurs
// connus. Tout identifiant présent dans l'URL est retiré.
func NormalizeRemote(raw string) (key, web string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	var host, p string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", ""
		}
		if u.Scheme == "file" {
			return "", ""
		}
		host, p = u.Hostname(), u.Path
	} else if m := scpRe.FindStringSubmatch(raw); m != nil && !strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, ".") {
		host, p = m[1], m[2]
	} else {
		return "", "" // chemin local
	}
	host = strings.ToLower(host)
	p = strings.Trim(p, "/")
	p = strings.TrimSuffix(p, ".git")
	p = strings.Trim(p, "/")
	if host == "" || p == "" || strings.ContainsAny(host+p, "@ \t") {
		return "", ""
	}
	key = host + "/" + p
	if host == "github.com" || host == "gitlab.com" || host == "codeberg.org" || strings.HasPrefix(host, "gitea.") || strings.HasPrefix(host, "gitlab.") {
		web = "https://" + key
	}
	return key, web
}

const sep = "\x1f"

func gitCommits(ctx context.Context, o Options, s *projectdata.Snapshot) {
	if out, err := git(ctx, o, s.Root, "rev-list", "--count", "HEAD"); err == nil {
		s.CommitCount, _ = strconv.Atoi(strings.TrimSpace(out))
	}
	out, err := git(ctx, o, s.Root, "log", "-n", strconv.Itoa(o.Commits), "--no-color",
		"--format=\x1e%H"+sep+"%cI"+sep+"%s", "--name-only")
	if err != nil && out == "" {
		return
	}
	for _, block := range strings.Split(out, "\x1e") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		head, rest, _ := strings.Cut(block, "\n")
		parts := strings.SplitN(head, sep, 3)
		if len(parts) != 3 {
			continue
		}
		ts, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			continue
		}
		c := projectdata.Commit{
			Hash:    parts[0],
			TS:      ts.UTC().Format("2006-01-02T15:04:05Z"),
			Subject: projectdata.Text(parts[2], projectdata.MaxSubject),
		}
		for _, l := range strings.Split(rest, "\n") {
			if strings.TrimSpace(l) != "" {
				c.Files++
			}
		}
		s.Commits = append(s.Commits, c)
	}
	if len(s.Commits) > 0 {
		h := s.Commits[0]
		s.Head = &h
	}
}

// gitRecent compte, par fichier, les modifications des 30 derniers jours.
func gitRecent(ctx context.Context, o Options, root string, now time.Time) map[string]int {
	since := now.Add(-30 * 24 * time.Hour).UTC().Format(time.RFC3339)
	out, _ := git(ctx, o, root, "log", "-n", "2000", "--since="+since, "--no-color", "--format=", "--name-only")
	recent := map[string]int{}
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			recent[l]++
		}
	}
	return recent
}

// dirOf coupe le dossier d'un fichier à depth niveaux ("" pour la racine).
func dirOf(file string, depth int) string {
	d := path.Dir(file)
	if d == "." {
		return ""
	}
	parts := strings.Split(d, "/")
	if len(parts) > depth {
		parts = parts[:depth]
	}
	return strings.Join(parts, "/")
}

func dirs(root string, files []string, recent map[string]int) []projectdata.Dir {
	sizes := map[string]int64{}
	for i, f := range files {
		if i >= 20_000 { // au-delà, la taille n'est pas mesurée
			break
		}
		if st, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f))); err == nil && st.Mode().IsRegular() {
			sizes[f] = st.Size()
		}
	}
	for depth := 3; depth >= 1; depth-- {
		agg := map[string]*projectdata.Dir{}
		for _, f := range files {
			d := dirOf(f, depth)
			e := agg[d]
			if e == nil {
				e = &projectdata.Dir{Path: d}
				agg[d] = e
			}
			e.Files++
			e.Bytes += sizes[f]
			e.Recent += recent[f]
		}
		if len(agg) <= projectdata.MaxDirs || depth == 1 {
			out := make([]projectdata.Dir, 0, len(agg))
			for _, e := range agg {
				out = append(out, *e)
			}
			sort.Slice(out, func(i, j int) bool {
				if out[i].Files != out[j].Files {
					return out[i].Files > out[j].Files
				}
				return out[i].Path < out[j].Path
			})
			if len(out) > projectdata.MaxDirs {
				out = out[:projectdata.MaxDirs]
			}
			return out
		}
	}
	return nil
}

// langByExt donne le langage d'une extension. Comme GitHub, la prose et les
// données (Markdown, JSON, TOML) ne comptent pas comme langages ; YAML compte,
// car c'est le code des projets Ansible.
var langByExt = map[string]string{
	".go": "Go", ".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".ts": "TypeScript", ".tsx": "TypeScript", ".jsx": "JavaScript", ".svelte": "Svelte",
	".vue": "Vue", ".py": "Python", ".rs": "Rust", ".java": "Java", ".kt": "Kotlin",
	".rb": "Ruby", ".php": "PHP", ".c": "C", ".h": "C", ".cpp": "C++", ".cc": "C++",
	".hpp": "C++", ".cs": "C#", ".swift": "Swift", ".sh": "Shell", ".bash": "Shell",
	".zsh": "Shell", ".ps1": "PowerShell", ".tf": "HCL", ".tfvars": "HCL", ".hcl": "HCL",
	".tofu": "HCL", ".yml": "YAML", ".yaml": "YAML", ".html": "HTML", ".css": "CSS", ".scss": "CSS", ".sql": "SQL",
	".j2": "Jinja", ".jinja": "Jinja", ".lua": "Lua", ".nix": "Nix",
}

func languages(files []string) []projectdata.Language {
	count := map[string]int{}
	for _, f := range files {
		name := langByExt[strings.ToLower(path.Ext(f))]
		if base := path.Base(f); base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") {
			name = "Dockerfile"
		}
		if name == "" {
			continue
		}
		count[name]++
	}
	out := make([]projectdata.Language, 0, len(count))
	for n, c := range count {
		out = append(out, projectdata.Language{Name: n, Files: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Files != out[j].Files {
			return out[i].Files > out[j].Files
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > projectdata.MaxLanguages {
		out = out[:projectdata.MaxLanguages]
	}
	return out
}

// stack déduit les technologies d'indices fixes (fichiers présents,
// dépendances de package.json) ; rien n'est exécuté.
func stack(root string, files []string) []string {
	has := map[string]bool{}
	var tf, tofu, ansibleYAML bool
	var pkgs []string
	for _, f := range files {
		base := path.Base(f)
		has[base] = true
		parts := strings.Split(f, "/")
		for _, p := range parts[:len(parts)-1] {
			has[p+"/"] = true
		}
		switch ext := path.Ext(f); ext {
		case ".tf", ".tfvars":
			tf = true
		case ".tofu":
			tofu = true
		}
		if strings.HasPrefix(f, ".github/workflows/") {
			has[".github/workflows/"] = true
		}
		if base == "package.json" && len(pkgs) < 10 {
			pkgs = append(pkgs, f)
		}
		if (strings.Contains(f, "playbook") || strings.HasPrefix(f, "roles/")) && (path.Ext(f) == ".yml" || path.Ext(f) == ".yaml") {
			ansibleYAML = true
		}
	}
	var out []string
	add := func(cond bool, name string) {
		if cond {
			out = append(out, name)
		}
	}
	add(has["go.mod"], "Go")
	if len(pkgs) > 0 {
		out = append(out, "Node")
		deps := packageDeps(root, pkgs)
		for _, fw := range []struct{ dep, name string }{
			{"svelte", "Svelte"}, {"react", "React"}, {"vue", "Vue"}, {"next", "Next.js"},
			{"vite", "Vite"}, {"express", "Express"}, {"echarts", "ECharts"},
		} {
			add(deps[fw.dep], fw.name)
		}
	}
	add(has["pyproject.toml"] || has["requirements.txt"] || has["setup.py"], "Python")
	add(has["uv.lock"], "uv")
	add(has["Cargo.toml"], "Rust")
	tofuLike := tofu || has["opentofu/"] || has["tofu/"]
	add((tf || tofu) && tofuLike, "OpenTofu")
	add(tf && !tofuLike, "Terraform")
	add(has["docker-compose.yml"] || has["docker-compose.yaml"] || has["compose.yml"] || has["compose.yaml"], "Docker Compose")
	add(has["Dockerfile"], "Docker")
	add(has["Chart.yaml"], "Helm")
	add(has["ansible.cfg"] || has["ansible/"] || has["playbooks/"] || ansibleYAML, "Ansible")
	add(has[".github/workflows/"], "GitHub Actions")
	add(has["Makefile"], "Make")
	if len(out) > projectdata.MaxStack {
		out = out[:projectdata.MaxStack]
	}
	return out
}

func packageDeps(root string, pkgs []string) map[string]bool {
	deps := map[string]bool{}
	for _, p := range pkgs {
		b, err := readLimited(filepath.Join(root, filepath.FromSlash(p)), 512<<10)
		if err != nil {
			continue
		}
		var pkg struct {
			Deps    map[string]any `json:"dependencies"`
			DevDeps map[string]any `json:"devDependencies"`
		}
		if json.Unmarshal(b, &pkg) != nil {
			continue
		}
		for d := range pkg.Deps {
			deps[d] = true
		}
		for d := range pkg.DevDeps {
			deps[d] = true
		}
	}
	return deps
}

func readLimited(p string, n int64) ([]byte, error) {
	f, err := os.Open(p) //nolint:gosec // fichier du projet, lecture bornée
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("pas un fichier")
	}
	return io.ReadAll(io.LimitReader(f, n))
}

var (
	badgeRe = regexp.MustCompile(`^\s*(\[!\[|!\[|<)`)
	linkRe  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdRe    = regexp.MustCompile("[*_`]+")
)

// description rend le premier paragraphe du README (hors titres, badges,
// images et HTML).
func description(root string, files []string) string {
	var readme string
	for _, f := range files {
		if strings.Contains(f, "/") {
			continue
		}
		if l := strings.ToLower(f); l == "readme.md" || l == "readme" || l == "readme.txt" || l == "readme.rst" {
			readme = f
			break
		}
	}
	if readme == "" {
		return ""
	}
	b, err := readLimited(filepath.Join(root, readme), 64<<10)
	if err != nil && len(b) == 0 {
		return ""
	}
	var para []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64<<10), 64<<10)
	fence := false
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "```") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if l == "" || strings.HasPrefix(l, ">") || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "---") || strings.HasPrefix(l, "===") || badgeRe.MatchString(l) {
			if len(para) > 0 {
				break
			}
			continue
		}
		para = append(para, l)
	}
	text := linkRe.ReplaceAllString(strings.Join(para, " "), "$1")
	text = mdRe.ReplaceAllString(text, "")
	return projectdata.Text(text, projectdata.MaxDescription)
}

var (
	boxRe     = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+\[([ xX])\]\s+(.*)$`)
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
)

// checkboxes lit les cases à cocher des fichiers Markdown, rangées par
// fichier et par titre de section.
func checkboxes(root string, files []string) ([]projectdata.Section, int, int) {
	var mds []string
	for _, f := range files {
		if strings.EqualFold(path.Ext(f), ".md") {
			mds = append(mds, f)
		}
	}
	// Les fichiers de plan d'abord, puis la racine, puis docs/.
	rank := func(f string) int {
		up := strings.ToUpper(path.Base(f))
		switch {
		case strings.Contains(up, "PLAN") || strings.Contains(up, "TODO") || strings.Contains(up, "AVANCEMENT") || strings.Contains(up, "ROADMAP"):
			return 0
		case !strings.Contains(f, "/"):
			return 1
		case strings.HasPrefix(f, "docs/"):
			return 2
		}
		return 3
	}
	sort.SliceStable(mds, func(i, j int) bool { return rank(mds[i]) < rank(mds[j]) })
	if len(mds) > 100 {
		mds = mds[:100]
	}
	var out []projectdata.Section
	checked, total, items := 0, 0, 0
	for _, f := range mds {
		b, err := readLimited(filepath.Join(root, filepath.FromSlash(f)), 256<<10)
		if err != nil && len(b) == 0 {
			continue
		}
		var cur *projectdata.Section
		title := ""
		fence := false
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 0, 64<<10), 256<<10)
		for sc.Scan() {
			l := sc.Text()
			if strings.HasPrefix(strings.TrimSpace(l), "```") {
				fence = !fence
				continue
			}
			if fence {
				continue
			}
			if m := headingRe.FindStringSubmatch(l); m != nil {
				title = m[2]
				cur = nil
				continue
			}
			m := boxRe.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			if cur == nil {
				if len(out) >= projectdata.MaxSections {
					continue
				}
				out = append(out, projectdata.Section{File: f, Title: projectdata.Text(title, projectdata.MaxItemText)})
				cur = &out[len(out)-1]
			}
			done := m[1] != " "
			cur.Total++
			total++
			if done {
				cur.Done++
				checked++
			}
			if items < projectdata.MaxItems {
				cur.Items = append(cur.Items, projectdata.Item{Text: projectdata.Text(m[2], projectdata.MaxItemText), Done: done})
				items++
			}
		}
	}
	return out, checked, total
}

// todoRe ne retient que les TODO et FIXME écrits en commentaire (#, //, /*,
// <!--, --, ;, *) : une constante nommée TODO n'en est pas un.
var todoRe = regexp.MustCompile(`(?:^|\s)(?:#+|//+|/\*+|<!--|--|;+|\*)\s*(?:TODO|FIXME)\b`)

func gitTodos(ctx context.Context, o Options, root string) ([]projectdata.Todo, int) {
	// -w plutôt que \b, que l'ERE de macOS ne connaît pas.
	out, _ := git(ctx, o, root, "grep", "-n", "-I", "-w", "-E", `TODO|FIXME`, "--",
		".", ":(exclude)node_modules", ":(exclude)vendor", ":(exclude)dist", ":(exclude)*.min.js")
	var todos []projectdata.Todo
	count := 0
	for _, l := range strings.Split(out, "\n") {
		file, rest, ok := strings.Cut(l, ":")
		if !ok || skipped(file) {
			continue
		}
		num, text, ok := strings.Cut(rest, ":")
		if !ok || !todoRe.MatchString(text) {
			continue
		}
		count++
		if len(todos) < projectdata.MaxTodos {
			n, _ := strconv.Atoi(num)
			todos = append(todos, projectdata.Todo{Path: file, Line: n, Text: projectdata.Text(text, projectdata.MaxTodoText)})
		}
	}
	return todos, count
}

// Fit ramène l'instantané sous projectdata.MaxSnapshotBytes : moins de
// commits, puis moins d'intitulés de cases, puis moins de dossiers.
func Fit(s *projectdata.Snapshot) {
	size := func() int {
		b, _ := json.Marshal(s)
		return len(b)
	}
	if size() <= projectdata.MaxSnapshotBytes {
		return
	}
	s.Partial = true
	for len(s.Commits) > 20 && size() > projectdata.MaxSnapshotBytes {
		s.Commits = s.Commits[:len(s.Commits)/2]
	}
	for i := range s.Sections {
		if size() <= projectdata.MaxSnapshotBytes {
			return
		}
		s.Sections[len(s.Sections)-1-i].Items = nil
	}
	for len(s.Dirs) > 10 && size() > projectdata.MaxSnapshotBytes {
		s.Dirs = s.Dirs[:len(s.Dirs)/2]
	}
	for len(s.Sections) > 0 && size() > projectdata.MaxSnapshotBytes {
		s.Sections = s.Sections[:len(s.Sections)/2]
	}
	if size() > projectdata.MaxSnapshotBytes {
		s.Todos = nil
		s.Commits = nil
	}
}

// Worktrees renvoie les racines de tous les worktrees du dépôt de root
// (le principal compris), ou root seul hors dépôt.
func Worktrees(ctx context.Context, root string, o Options) []string {
	o.defaults()
	out, err := git(ctx, o, root, "worktree", "list", "--porcelain")
	roots := []string{root}
	if err != nil {
		return roots
	}
	rootInfo, _ := os.Stat(root)
	for _, l := range strings.Split(out, "\n") {
		p, ok := strings.CutPrefix(l, "worktree ")
		if !ok {
			continue
		}
		p = filepath.Clean(filepath.FromSlash(p))
		// git écrit le chemin réel : /private/var au lieu de /var sous macOS,
		// nom long au lieu du nom court 8.3 sous Windows.
		if p == root || (rootInfo != nil && sameFile(rootInfo, p)) {
			continue
		}
		roots = append(roots, p)
	}
	return roots
}

func sameFile(a os.FileInfo, path string) bool {
	b, err := os.Stat(path)
	return err == nil && os.SameFile(a, b)
}
