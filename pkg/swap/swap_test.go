// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/blairham/go-claude-swap/internal/mappings"
	"github.com/blairham/go-claude-swap/internal/session"
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// testEnv pins every store to a temp HOME on the file backend, so no test
// touches a real login, backup root or the macOS Keychain, and stubs the
// engine wake. It returns the temp HOME and a wake counter.
func testEnv(t *testing.T) (string, *int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CSWAP_DISABLE_KEYCHAIN", "1")
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	wakes := 0
	t.Cleanup(SetWaker(func() { wakes++ }))
	// No test reaches the real token endpoint.
	prev := switcher.RefreshClient
	switcher.RefreshClient = &http.Client{Transport: &counting{}}
	t.Cleanup(func() { switcher.RefreshClient = prev })
	return home, &wakes
}

// counting answers every request 503 (transient) and counts them.
type counting struct{ n atomic.Int64 }

func (c *counting) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
}

// fakeLogin stands in for Claude Code's /login on the file backend.
func fakeLogin(t *testing.T, home, email string) {
	t.Helper()
	cfg := `{"oauthAccount":{"emailAddress":"` + email + `","accountUuid":"uuid-` + email + `","organizationUuid":""}}`
	cred := `{"claudeAiOauth":{"accessToken":"at-` + email + `","refreshToken":"rt-` + email +
		`","expiresAt":9999999999000}}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte(cred), 0o600); err != nil {
		t.Fatal(err)
	}
}

// addTwo manages a@b.co (slot 1) and c@d.co (slot 2, the live login).
func addTwo(t *testing.T, home string) {
	t.Helper()
	for _, email := range []string{"a@b.co", "c@d.co"} {
		fakeLogin(t, home, email)
		if _, err := Add(AddOptions{}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRosterChangesWake(t *testing.T) {
	home, wakes := testEnv(t)
	expect := func(what string, want int) {
		t.Helper()
		if *wakes != want {
			t.Fatalf("after %s: %d wakes, want %d", what, *wakes, want)
		}
	}

	if _, err := Add(AddOptions{}); err == nil {
		t.Fatal("Add with no Claude Code login must fail")
	}
	expect("failed add", 0)

	fakeLogin(t, home, "a@b.co")
	ref, err := Add(AddOptions{Alias: "work"})
	if err != nil || ref != (Ref{Slot: 1, Email: "a@b.co"}) {
		t.Fatalf("Add = %+v, %v", ref, err)
	}
	expect("add", 1)

	tok, err := AddToken("sk-ant-oat01-x", AddTokenOptions{Email: "t@example.com"})
	if err != nil || tok.Slot != 2 || tok.APIKey {
		t.Fatalf("AddToken = %+v, %v", tok, err)
	}
	expect("add-token", 2)

	if _, err = SetDisabled("work", true); err != nil {
		t.Fatal(err)
	}
	expect("disable (never a reason to switch sooner)", 2)
	if _, err = SetDisabled("work", false); err != nil {
		t.Fatal(err)
	}
	expect("enable", 3)

	export := filepath.Join(t.TempDir(), "export.json")
	n, err := Export(export, ExportOptions{Version: "test"})
	if err != nil || n != 2 {
		t.Fatalf("Export = %d, %v", n, err)
	}
	res, err := Import(export, ImportOptions{})
	if err != nil || res.Imported+res.Overwritten != 0 {
		t.Fatalf("re-import = %+v, %v", res, err)
	}
	expect("import that skipped every account", 3)
	if err = os.RemoveAll(filepath.Join(home, ".claude-swap-backup")); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(filepath.Join(home, ".local", "share", "claude-swap")); err != nil {
		t.Fatal(err)
	}
	if res, err = Import(export, ImportOptions{}); err != nil || res.Imported != 2 {
		t.Fatalf("import = %+v, %v", res, err)
	}
	expect("import", 4)
}

func TestSetWakerRestores(t *testing.T) {
	testEnv(t)
	calls := 0
	restore := SetWaker(func() { calls++ })
	wake()
	restore()
	wake() // the testEnv stub again
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestRosterEdits(t *testing.T) {
	home, _ := testEnv(t)
	addTwo(t, home)

	if ref, err := SetAlias("1", "work"); err != nil || ref.Email != "a@b.co" {
		t.Fatalf("SetAlias = %+v, %v", ref, err)
	}
	mv, err := Move("work", 2)
	if err != nil || !mv.Swapped || mv.OtherEmail != "c@d.co" {
		t.Fatalf("Move = %+v, %v", mv, err)
	}
	seq, err := LoadRoster()
	if err != nil {
		t.Fatal(err)
	}
	if a := seq.Get(2); a == nil || a.Email != "a@b.co" || a.Alias != "work" {
		t.Fatalf("slot 2 after move = %+v", a)
	}
	rm, err := Remove("work")
	if err != nil || rm.Slot != 2 || rm.Email != "a@b.co" {
		t.Fatalf("Remove = %+v, %v", rm, err)
	}
	if seq, _ = LoadRoster(); len(seq.Accounts) != 1 {
		t.Fatalf("%d accounts after remove, want 1", len(seq.Accounts))
	}
}

func TestSwitchAndRotateRecordHistory(t *testing.T) {
	home, _ := testEnv(t)
	addTwo(t, home) // c@d.co (slot 2) is live

	res, err := Switch("a@b.co", SwitchOptions{})
	if err != nil || res.Reason != "switched" || res.ToSlot != 1 {
		t.Fatalf("Switch = %+v, %v", res, err)
	}
	res, err = Rotate(RotateOptions{Origin: Origin{Trigger: "rotate", Source: "sb", Reason: "test"}})
	if err != nil || res.Reason != "switched" || res.ToSlot != 2 {
		t.Fatalf("Rotate = %+v, %v", res, err)
	}
	if res, err = Switch("2", SwitchOptions{}); err != nil || res.Reason != "already-active" {
		t.Fatalf("Switch to the live account = %+v, %v", res, err)
	}

	recs, err := History(HistoryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("%d history records, want 2 (a no-op switch records nothing): %+v", len(recs), recs)
	}
	first, second := recs[0], recs[1]
	if first.Trigger != "manual" || first.Source != "cli" || first.To.Number != 1 ||
		first.From == nil || first.From.Number != 2 {
		t.Errorf("default-origin record = %+v", first)
	}
	if second.Trigger != "rotate" || second.Source != "sb" || second.Reason != "test" || second.To.Email != "c@d.co" {
		t.Errorf("explicit-origin record = %+v", second)
	}
	if recs, _ = History(HistoryQuery{Limit: 1}); len(recs) != 1 || recs[0].Source != "sb" {
		t.Errorf("Limit 1 = %+v", recs)
	}
}

// StoreOnly must never spend the usage request budget. The same call
// without it is the positive control: it proves the counter can fire.
func TestListStoreOnlyMakesNoRequests(t *testing.T) {
	home, _ := testEnv(t)
	addTwo(t, home)

	stub := &counting{}
	client := &http.Client{Transport: stub}
	_, snaps, err := List(UsageOptions{StoreOnly: true, Client: client, Models: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 2 || !snaps[1].Active || snaps[0].Active {
		t.Fatalf("snapshots = %+v", snaps)
	}
	if n := stub.n.Load(); n != 0 {
		t.Fatalf("store-only List made %d requests", n)
	}

	if _, _, err := List(UsageOptions{Client: client, Models: []string{}}); err != nil {
		t.Fatal(err)
	}
	if stub.n.Load() == 0 {
		t.Fatal("positive control: a fetching List made no requests, so the counter proves nothing")
	}
}

func TestStatus(t *testing.T) {
	home, _ := testEnv(t)
	st, err := Status(UsageOptions{StoreOnly: true})
	if err != nil || st.Identity != nil || st.Managed {
		t.Fatalf("no login: %+v, %v", st, err)
	}

	fakeLogin(t, home, "x@y.co")
	if st, err = Status(UsageOptions{StoreOnly: true}); err != nil || st.Identity == nil || st.Managed {
		t.Fatalf("unmanaged login: %+v, %v", st, err)
	}

	addTwo(t, home)
	st, err = Status(UsageOptions{StoreOnly: true})
	if err != nil || !st.Managed || st.Slot != 2 || st.Account.Email != "c@d.co" || st.TotalManaged != 2 {
		t.Fatalf("managed login: %+v, %v", st, err)
	}
	if st.Snapshot == nil || st.Snapshot.Slot != 2 {
		t.Fatalf("snapshot = %+v", st.Snapshot)
	}
}

// fakeLoginUI records the prompt and pastes a fixed code.
type fakeLoginUI struct {
	err  error
	got  LoginPrompt
	code string
}

func (f *fakeLoginUI) PromptCode(_ context.Context, p LoginPrompt) (string, error) {
	f.got = p
	return f.code, f.err
}

// tokenEndpoint answers the code exchange for email.
type tokenEndpoint struct {
	email  string
	status int
}

func (e tokenEndpoint) RoundTrip(*http.Request) (*http.Response, error) {
	if e.status != 0 {
		return &http.Response{
			StatusCode: e.status,
			Body:       io.NopCloser(strings.NewReader(`{"error":"invalid_grant"}`)),
			Header:     http.Header{},
		}, nil
	}
	body := `{"access_token":"sk-ant-oat01-new","refresh_token":"sk-ant-ort01-new","expires_in":28800,` +
		`"scope":"user:inference user:profile",` +
		`"account":{"uuid":"uuid-` + e.email + `","email_address":"` + e.email + `"}}`
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func TestLogin(t *testing.T) {
	home, wakes := testEnv(t)
	addTwo(t, home)

	ui := &fakeLoginUI{code: "the-code"}
	res, err := Login(context.Background(), "a@b.co", ui, LoginOptions{
		Client: &http.Client{Transport: tokenEndpoint{email: "a@b.co"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Slot != 1 || res.Created || res.Activated {
		t.Fatalf("relogin of an inactive account = %+v", res)
	}
	if ui.got.Selector != "a@b.co" || !strings.Contains(ui.got.URL, "code_challenge=") {
		t.Fatalf("prompt = %+v", ui.got)
	}
	if *wakes != 3 { // two adds and the login
		t.Fatalf("%d wakes, want 3", *wakes)
	}

	res, err = Login(context.Background(), "", &fakeLoginUI{code: "c"}, LoginOptions{
		Client: &http.Client{Transport: tokenEndpoint{email: "new@b.co"}},
	})
	if err != nil || !res.Created || res.Slot != 3 {
		t.Fatalf("login of a new account = %+v, %v", res, err)
	}
}

func TestLoginErrors(t *testing.T) {
	testEnv(t)
	ctx := context.Background()

	if _, err := Login(ctx, "", &fakeLoginUI{code: "  "}, LoginOptions{}); !errors.Is(err, ErrLoginCodeMismatch) {
		t.Errorf("empty code: %v", err)
	}
	if _, err := Login(
		ctx,
		"",
		&fakeLoginUI{code: "c#wrong-state"},
		LoginOptions{},
	); !errors.Is(
		err,
		ErrLoginCodeMismatch,
	) {
		t.Errorf("foreign state: %v", err)
	}
	transient := &http.Client{Transport: &counting{}}
	if _, err := Login(ctx, "", &fakeLoginUI{code: "c"}, LoginOptions{Client: transient}); !errors.Is(
		err, ErrLoginTransient,
	) {
		t.Errorf("503: %v", err)
	}
	rejecting := &http.Client{Transport: tokenEndpoint{status: 400}}
	var rej *LoginRejectedError
	if _, err := Login(ctx, "", &fakeLoginUI{code: "c"}, LoginOptions{Client: rejecting}); !errors.As(err, &rej) {
		t.Errorf("400: %v", err)
	}
	uiErr := errors.New("canceled by user")
	if _, err := Login(ctx, "", &fakeLoginUI{err: uiErr}, LoginOptions{}); !errors.Is(err, uiErr) {
		t.Errorf("UI error: %v", err)
	}
	seq, _ := LoadRoster()
	if len(seq.Accounts) != 0 {
		t.Fatalf("a failed login stored %d accounts", len(seq.Accounts))
	}
}

func TestMappings(t *testing.T) {
	home, _ := testEnv(t)
	addTwo(t, home)
	repo := filepath.Join(home, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o700); err != nil {
		t.Fatal(err)
	}

	res, err := Map("a@b.co", repo)
	if err != nil || res.Account.Slot != 1 || !res.DirExists || res.Previous != nil {
		t.Fatalf("Map = %+v, %v", res, err)
	}
	if res, err = Map("2", repo); err != nil || res.Previous == nil || res.Previous.Email != "a@b.co" {
		t.Fatalf("remap = %+v, %v", res, err)
	}
	if res, err = Map("1", filepath.Join(home, "missing")); err != nil || res.DirExists {
		t.Fatalf("map of a missing dir = %+v, %v", res, err)
	}

	slot, _, err := SlotForDirectory(filepath.Join(repo, "src"))
	if err != nil || slot != 2 {
		t.Fatalf("SlotForDirectory = %d, %v", slot, err)
	}
	all, err := Mappings()
	if err != nil || len(all) != 2 || !slices.IsSortedFunc(all, func(a, b Mapping) int {
		return strings.Compare(a.Path, b.Path)
	}) {
		t.Fatalf("Mappings = %+v, %v", all, err)
	}

	if _, removed, err := Unmap(filepath.Join(repo, "src")); err != nil || removed {
		t.Fatalf("Unmap of an unmapped child removed=%v, %v", removed, err)
	}
	if _, removed, err := Unmap(repo); err != nil || !removed {
		t.Fatalf("Unmap removed=%v, %v", removed, err)
	}
}

// stubProbe makes every session profile read as valid, so PrepareRun
// never runs a real `claude auth status`.
func stubProbe(t *testing.T) {
	t.Helper()
	prev := session.Probe
	session.Probe = func(dir string) (session.Verdict, session.Status) {
		in := session.ReadCredentials(dir) != ""
		email, _, _ := session.Identity(dir)
		return session.Valid, session.Status{LoggedIn: &in, AuthMethod: "claude.ai", Email: email}
	}
	t.Cleanup(func() { session.Probe = prev })
}

func envValue(env []string, name string) (string, bool) {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == name {
			return v, true
		}
	}
	return "", false
}

func TestPrepareRun(t *testing.T) {
	home, _ := testEnv(t)
	stubProbe(t)
	addTwo(t, home)
	dir := filepath.Join(home, "repo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := []string{"PATH=/bin", "ANTHROPIC_API_KEY=sk-ant-api03-hijack", "CLAUDE_CONFIG_DIR=/elsewhere"}
	opts := RunOptions{ClaudePath: "/fake/claude", Dir: dir, Environ: base, Args: []string{"--resume"}}

	plan, err := PrepareRun("", opts)
	if err != nil || !plan.Unmapped || plan.Session || !slices.Equal(plan.Env, base) {
		t.Fatalf("unmapped: %+v, %v", plan, err)
	}

	plan, err = PrepareRun("a@b.co", opts)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Session || plan.Account.Slot != 1 || plan.ConfigDir != session.Dir(1, "a@b.co") {
		t.Fatalf("session plan = %+v", plan)
	}
	if !slices.Equal(plan.Argv, []string{"/fake/claude", "--resume"}) || plan.Dir != dir {
		t.Fatalf("argv %v dir %q", plan.Argv, plan.Dir)
	}
	if v, _ := envValue(plan.Env, "CLAUDE_CONFIG_DIR"); v != plan.ConfigDir {
		t.Fatalf("CLAUDE_CONFIG_DIR = %q", v)
	}
	if _, ok := envValue(
		plan.Env,
		"ANTHROPIC_API_KEY",
	); ok ||
		!slices.Equal(plan.Scrubbed, []string{"ANTHROPIC_API_KEY"}) {
		t.Fatalf("auth override not scrubbed: env %v scrubbed %v", plan.Env, plan.Scrubbed)
	}

	// The live login runs directly rather than as a drifting second copy.
	if plan, err = PrepareRun("c@d.co", opts); err != nil || plan.Session || plan.Account.Slot != 2 {
		t.Fatalf("direct: %+v, %v", plan, err)
	}

	if _, err = Map("a@b.co", dir); err != nil {
		t.Fatal(err)
	}
	if plan, err = PrepareRun("", opts); err != nil || !plan.Session || plan.Account.Slot != 1 {
		t.Fatalf("mapped: %+v, %v", plan, err)
	}

	// A mapping to an identity that left the roster runs the default login.
	if _, _, err = mappings.Open().Set(dir, "gone@x.co", ""); err != nil {
		t.Fatal(err)
	}
	if plan, err = PrepareRun("", opts); err != nil || plan.Session || plan.MissingMappedEmail != "gone@x.co" {
		t.Fatalf("mapped to a removed account: %+v, %v", plan, err)
	}
}

func TestPrepareRunGuards(t *testing.T) {
	testEnv(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := PrepareRun("1", RunOptions{}); !errors.Is(err, ErrClaudeNotFound) {
		t.Fatalf("no claude on PATH: %v", err)
	}
	prev := goos
	goos = "windows"
	t.Cleanup(func() { goos = prev })
	if _, err := PrepareRun("1", RunOptions{ShareHistory: true}); !errors.Is(err, ErrShareHistoryUnsupported) {
		t.Fatalf("share-history on windows: %v", err)
	}
}

func TestConfig(t *testing.T) {
	testEnv(t)
	if got := ConfigGet("autoswitch.threshold"); got.IsSet {
		t.Fatalf("fresh setting reads as set: %+v", got)
	}
	if _, err := ConfigSet("autoswitch.threshold", "500"); err == nil {
		t.Fatal("out-of-range value accepted")
	}
	v, err := ConfigSet("autoswitch.threshold", "85")
	if err != nil || FormatSettingValue(v) != "85" {
		t.Fatalf("ConfigSet = %v, %v", v, err)
	}
	if got := ConfigGet("autoswitch.threshold"); !got.IsSet || FormatSettingValue(got.Value) != "85" {
		t.Fatalf("after set: %+v", got)
	}
	if len(ConfigList()) != len(ConfigRegistry()) {
		t.Fatal("ConfigList does not cover the registry")
	}
	removed, def, err := ConfigUnset("autoswitch.threshold")
	if err != nil || !removed || FormatSettingValue(def) != "90" {
		t.Fatalf("ConfigUnset = %v, %v, %v", removed, def, err)
	}
	if removed, _, err = ConfigUnset("autoswitch.threshold"); err != nil || removed {
		t.Fatalf("second unset = %v, %v", removed, err)
	}
	if !strings.HasPrefix(ConfigPath(), os.Getenv("HOME")) {
		t.Fatalf("ConfigPath %q escapes the temp HOME", ConfigPath())
	}
}

// collectSink records events.
type collectSink struct{ events []Event }

func (c *collectSink) Emit(e Event) { c.events = append(c.events, e) }

func TestAutoRunOnceKeepsSnapshots(t *testing.T) {
	home, _ := testEnv(t)
	addTwo(t, home)

	stub := &counting{}
	sink := &collectSink{}
	cfg := AutoConfigFromSettings()
	cfg.DryRun = true
	cfg.Models = []string{"none"}
	auto := NewAuto(cfg, AutoOptions{Sink: sink, Client: &http.Client{Transport: stub}})
	events, cancel := auto.Subscribe()
	defer cancel()

	if snaps, at := auto.LatestSnapshots(); snaps != nil || !at.IsZero() {
		t.Fatalf("snapshots before the first tick: %v at %v", snaps, at)
	}
	auto.RunOnce()
	snaps, at := auto.LatestSnapshots()
	if len(snaps) != 2 || at.IsZero() {
		t.Fatalf("after a tick: %d snapshots at %v", len(snaps), at)
	}
	if len(sink.events) == 0 || sink.events[0].Kind != "poll" {
		t.Fatalf("sink events = %+v", sink.events)
	}
	select {
	case e := <-events:
		if e.Kind != sink.events[0].Kind {
			t.Fatalf("subscriber saw %q first, sink %q", e.Kind, sink.events[0].Kind)
		}
	default:
		t.Fatal("subscriber saw no events")
	}
	if recs, _ := History(HistoryQuery{}); len(recs) != 0 {
		t.Fatalf("a dry run recorded %d switches", len(recs))
	}
}

func TestDefaultServiceSpec(t *testing.T) {
	spec := DefaultServiceSpec("/usr/local/bin/cswap", []string{"--json"})
	if spec.Label != "com.blairham.cswap-auto" || spec.Unit != "cswap-auto.service" {
		t.Fatalf("names = %q, %q", spec.Label, spec.Unit)
	}
	if spec.Args[0] != "/usr/local/bin/cswap" || spec.Args[1] != "auto" || spec.Args[len(spec.Args)-1] != "--json" {
		t.Fatalf("args = %v", spec.Args)
	}
}
