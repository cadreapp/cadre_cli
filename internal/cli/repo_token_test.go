package cli_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

const (
	reportURL     = "https://acme.usecadre.app/api/repositories/shop/apps/api/deploys"
	madeTokenBody = `{"token":"cadredeploy_s3cret","url":"` + reportURL + `"}`
	hasTokenBody  = `{"error":"token_exists","made_at":"2026-12-26T09:30:00.000000Z","last_reported_at":"2026-12-27T14:02:00.000000Z"}`

	hasTokenLine    = "shop's app api already has a token, made Dec 26, 09:30 UTC. Its deploy last reported Dec 27, 14:02 UTC.\n"
	replaceQuestion = "Replace it? The old one stops working at once. [y/N] "
	keptLine        = "Kept the token.\n"
	keptUnasked     = "Kept it. To replace it, run cadre repo token shop --name api in your own terminal.\n"
	oldMayBeDead    = "The old token may have stopped working. Run cadre repo token shop --name api again.\n"

	madeTokenText = `The token of shop's app api, shown only this once:

  cadredeploy_s3cret

1. Save it where api's deploy runs, as the secret CADRE_DEPLOY_TOKEN.
2. Make this call once a production deploy has succeeded, from the commit it deployed:

curl --fail-with-body --retry 3 --max-time 30 \
  'https://acme.usecadre.app/api/repositories/shop/apps/api/deploys' \
  -H "Authorization: Bearer $CADRE_DEPLOY_TOKEN" \
  -d commit="$(git rev-parse HEAD)"

It needs curl 7.76 or later. Run shop's deploys one at a time: the last report wins, so two that overlap can read as a rollback.
`
)

// tokenAnswer is one answer of a tokenServer. A zero status closes the connection with no answer.
type tokenAnswer struct {
	status int
	body   string
}

// tokenCalls is what a tokenServer was sent, in order.
type tokenCalls struct {
	paths    []string
	replaces []any
}

// tokenServer gives each call its answer in turn, and the last one again after that.
func tokenServer(t *testing.T, calls *tokenCalls, answers ...tokenAnswer) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("body %q: %v", raw, err)
		}
		answer := answers[min(len(calls.paths), len(answers)-1)]
		calls.paths = append(calls.paths, r.Method+" "+r.URL.EscapedPath())
		calls.replaces = append(calls.replaces, body["replace"])
		if answer.status == 0 {
			panic(http.ErrAbortHandler)
		}
		writeJSON(w, answer.status, answer.body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// tokenHarness is a harness on a tokenServer whose person types typed at a terminal.
func tokenHarness(t *testing.T, calls *tokenCalls, typed string, answers ...tokenAnswer) *harness {
	t.Helper()
	h := newHarness(t, tokenServer(t, calls, answers...), colette(), nil)
	h.deps.Stdin = strings.NewReader(typed)
	h.deps.Terminal = func() bool { return true }
	return h
}

func (h *harness) assertOutput(t *testing.T, code, wantCode int, stdout, stderr string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("code = %d, want %d", code, wantCode)
	}
	if h.out.String() != stdout {
		t.Errorf("stdout = %q\nwant     %q", h.out, stdout)
	}
	if h.errb.String() != stderr {
		t.Errorf("stderr = %q\nwant     %q", h.errb, stderr)
	}
}

func TestRepoTokenGivesTheTokenAndTheCall(t *testing.T) {
	var calls tokenCalls
	h := tokenHarness(t, &calls, "", tokenAnswer{201, madeTokenBody})

	code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

	h.assertOutput(t, code, 0, madeTokenText, "")
	if want := []string{"POST /api/repositories/shop/apps/api/deploy-token"}; !slices.Equal(calls.paths, want) {
		t.Errorf("calls = %q, want %q", calls.paths, want)
	}
	if want := []any{false}; !slices.Equal(calls.replaces, want) {
		t.Errorf("replace = %v, want %v", calls.replaces, want)
	}
}

// Left out, the app's name is the repo's, as repo set names a webhook app.
func TestRepoTokenTakesTheReposNameForTheApp(t *testing.T) {
	var calls tokenCalls
	h := tokenHarness(t, &calls, "", tokenAnswer{201, madeTokenBody})

	code := cli.Run([]string{"repo", "token", "shop"}, h.deps)

	if want := "The token of shop's app shop, shown only this once:\n"; code != 0 || !strings.HasPrefix(h.out.String(), want) {
		t.Errorf("code = %d, stdout %q, stderr %q", code, h.out, h.errb)
	}
	if want := []string{"POST /api/repositories/shop/apps/shop/deploy-token"}; !slices.Equal(calls.paths, want) {
		t.Errorf("calls = %q, want %q", calls.paths, want)
	}
}

func TestRepoTokenJSONIsTheAnswerAsReceived(t *testing.T) {
	var calls tokenCalls
	h := tokenHarness(t, &calls, "y\n", tokenAnswer{409, hasTokenBody}, tokenAnswer{201, madeTokenBody})

	code := cli.Run([]string{"repo", "token", "shop", "--name", "api", "--json"}, h.deps)

	h.assertOutput(t, code, 0, madeTokenBody, hasTokenLine+replaceQuestion)
}

func TestRepoTokenReplacesOnAYes(t *testing.T) {
	for _, typed := range []string{"y\n", "yes\n", "Y\n"} {
		var calls tokenCalls
		h := tokenHarness(t, &calls, typed, tokenAnswer{409, hasTokenBody}, tokenAnswer{201, madeTokenBody})

		code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

		h.assertOutput(t, code, 0, madeTokenText, hasTokenLine+replaceQuestion)
		if want := []any{false, true}; !slices.Equal(calls.replaces, want) {
			t.Errorf("%q: replace = %v, want %v", typed, calls.replaces, want)
		}
	}
}

func TestRepoTokenKeepsTheTokenOnAnythingElse(t *testing.T) {
	for typed, afterQuestion := range map[string]string{"n\n": "", "\n": "", "y": "\n"} {
		var calls tokenCalls
		h := tokenHarness(t, &calls, typed, tokenAnswer{409, hasTokenBody}, tokenAnswer{201, madeTokenBody})

		code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

		h.assertOutput(t, code, 1, "", hasTokenLine+replaceQuestion+afterQuestion+keptLine)
		if len(calls.paths) != 1 {
			t.Errorf("%q: calls = %q, want one", typed, calls.paths)
		}
	}
}

// Only a person at a terminal replaces a token: a piped yes, as an agent would send, isn't read.
func TestRepoTokenAsksNobodyWithoutATerminal(t *testing.T) {
	for _, piped := range []string{"y\n", ""} {
		var calls tokenCalls
		h := tokenHarness(t, &calls, piped, tokenAnswer{409, hasTokenBody}, tokenAnswer{201, madeTokenBody})
		h.deps.Terminal = func() bool { return false }

		code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

		h.assertOutput(t, code, 1, "", hasTokenLine+keptUnasked)
		if len(calls.paths) != 1 {
			t.Errorf("%q: calls = %q, want one", piped, calls.paths)
		}
	}
}

func TestRepoTokenOfAnAppThatNeverReported(t *testing.T) {
	var calls tokenCalls
	h := tokenHarness(t, &calls, "n\n", tokenAnswer{409, `{"error":"token_exists","made_at":"2026-12-27T01:30:00+02:00","last_reported_at":null}`})

	code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

	h.assertOutput(t, code, 1, "", "shop's app api already has a token, made Dec 26, 23:30 UTC. Its deploy never reported.\n"+replaceQuestion+keptLine)
}

func TestRepoTokenRefusals(t *testing.T) {
	const onFly = `{"errors":[{"path":"app","message":"api deploys through Fly, so Cadre reads its deploys itself"}]}`
	named, unnamed := []string{"repo", "token", "shop", "--name", "api"}, []string{"repo", "token", "shop"}
	for _, tc := range []struct {
		name   string
		args   []string
		answer tokenAnswer
		want   func(server string) string
	}{
		{"no such repo", named, tokenAnswer{404, `{"error":"repository_not_found"}`}, func(server string) string { return "No repo shop on " + server + ".\n" }},
		{"no such app", named, tokenAnswer{404, `{"error":"target_not_found"}`}, func(string) string { return "shop has no app api. Run cadre repo show shop.\n" }},
		{"no app named as the repo", unnamed, tokenAnswer{404, `{"error":"target_not_found"}`}, func(string) string {
			return "shop has no app shop. Run cadre repo show shop, then pass --name <app>.\n"
		}},
		{"an app on Fly", named, tokenAnswer{422, onFly}, func(string) string { return "app: api deploys through Fly, so Cadre reads its deploys itself\n" }},
		{"an app on Fly, not named", unnamed, tokenAnswer{422, onFly}, func(string) string {
			return "app: api deploys through Fly, so Cadre reads its deploys itself\nPass --name <app> to name another app.\n"
		}},
		{"a refused key", named, tokenAnswer{401, `{"error":"unauthorized"}`}, func(string) string { return msgKeyRefused }},
		{"a server with no such endpoint", named, tokenAnswer{404, `{"errors":{"detail":"Not Found"}}`}, func(server string) string {
			return server + " can't make deploy tokens yet.\n"
		}},
		{"no such organization", named, tokenAnswer{404, `{"error":"not_found"}`}, func(server string) string {
			return "Could not complete the request to " + server + ": the server answered with an unexpected status 404\n"
		}},
		{"a broken server", named, tokenAnswer{500, `oops`}, func(server string) string {
			return "Could not complete the request to " + server + ": the server answered with an unexpected status 500\n"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls tokenCalls
			h := tokenHarness(t, &calls, "", tc.answer)
			server := h.load(t).Logins[0].URL

			code := cli.Run(tc.args, h.deps)

			h.assertOutput(t, code, 1, "", tc.want(server))
		})
	}
}

// Once the person said yes, a call that got no clear refusal may have replaced the token, whose text is lost.
func TestRepoTokenWhenReplacingFails(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answer  tokenAnswer
		mayDead bool
	}{
		{"no answer", tokenAnswer{}, true},
		{"a broken server", tokenAnswer{500, `oops`}, true},
		{"an answer without the token", tokenAnswer{201, `{}`}, true},
		{"a refused key", tokenAnswer{401, `{"error":"unauthorized"}`}, false},
		{"the repo removed", tokenAnswer{404, `{"error":"repository_not_found"}`}, false},
		{"the app removed", tokenAnswer{404, `{"error":"target_not_found"}`}, false},
		{"a server rolled back", tokenAnswer{404, `{"errors":{"detail":"Not Found"}}`}, false},
		{"the organization removed", tokenAnswer{404, `{"error":"not_found"}`}, false},
		{"the app moved to Fly", tokenAnswer{422, `{"errors":[{"path":"app","message":"no"}]}`}, false},
		{"too many requests", tokenAnswer{429, `{"error":"rate_limited"}`}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls tokenCalls
			h := tokenHarness(t, &calls, "y\n", tokenAnswer{409, hasTokenBody}, tc.answer)

			code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

			said := strings.TrimPrefix(h.errb.String(), hasTokenLine+replaceQuestion)
			if code != 1 || h.out.Len() != 0 || said == "" {
				t.Errorf("code = %d, stdout %q, stderr %q", code, h.out, h.errb)
			}
			if got := strings.HasSuffix(said, "\n"+oldMayBeDead); got != tc.mayDead {
				t.Errorf("says the old token may be dead: %v, want %v: %q", got, tc.mayDead, said)
			}
		})
	}
}

func TestRepoTokenPrintsNothingThatDrivesTheTerminal(t *testing.T) {
	var calls tokenCalls
	h := tokenHarness(t, &calls, "", tokenAnswer{201, `{"token":"cadredeploy_\u001b[2Js3cret","url":"https://acme.test/a\u001b[2J\nFake: line"}`})

	cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

	if out := h.out.String(); strings.Contains(out, "\x1b") || !strings.Contains(out, "\n  cadredeploy_[2Js3cret\n") || !strings.Contains(out, "\nPut in the address yourself: https://acme.test/a[2JFake: line\n") {
		t.Errorf("stdout = %q", out)
	}
}

// The call is pasted into a shell, with an address the server chose. One that means nothing to a shell reaches curl as
// one argument.
func TestRepoTokenCallRunsAsPrinted(t *testing.T) {
	for _, address := range []string{reportURL, `https://acme.test/$(touch$IFS$9owned)/a;b?c=d&e=*`} {
		dir := t.TempDir()
		writeStub(t, dir, "curl", `for a in "$@"; do printf '%s\n' "$a"; done`)
		writeStub(t, dir, "git", `[ "$*" = "rev-parse HEAD" ] && echo 3c9e1f2abc`)
		body, err := json.Marshal(map[string]string{"token": "cadredeploy_s3cret", "url": address})
		if err != nil {
			t.Fatal(err)
		}
		var calls tokenCalls
		h := tokenHarness(t, &calls, "", tokenAnswer{201, string(body)})
		cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)
		_, call, _ := strings.Cut(h.out.String(), "deployed:\n\n")
		call, _, _ = strings.Cut(call, "\n\nIt needs")

		shell := exec.Command("/bin/sh", "-c", call)
		shell.Dir = dir
		shell.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "CADRE_DEPLOY_TOKEN=cadredeploy_s3cret"}
		out, err := shell.CombinedOutput()

		want := "--fail-with-body\n--retry\n3\n--max-time\n30\n" + address + "\n-H\nAuthorization: Bearer cadredeploy_s3cret\n-d\ncommit=3c9e1f2abc\n"
		if err != nil || string(out) != want {
			t.Errorf("%s: err %v, curl got %q\nwant %q", address, err, out, want)
		}
		if _, err := os.Stat(filepath.Join(dir, "owned")); err == nil {
			t.Errorf("%s: the shell ran what the address holds", address)
		}
	}
}

// One that could end the quotes, in sh or in fish, stays out of the call. The token is still shown: it can't be again.
func TestRepoTokenLeavesOutAnAddressThatCantBeQuoted(t *testing.T) {
	for _, address := range []string{`https://acme.test/it's`, `https://acme.test/x\' ; touch owned #`, "https://acme.test/a b"} {
		body, err := json.Marshal(map[string]string{"token": "cadredeploy_s3cret", "url": address})
		if err != nil {
			t.Fatal(err)
		}
		var calls tokenCalls
		h := tokenHarness(t, &calls, "", tokenAnswer{201, string(body)})

		code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

		want := strings.Replace(madeTokenText, "'"+reportURL+"'", "'<address>'", 1) + "Put in the address yourself: " + address + "\n"
		h.assertOutput(t, code, 0, want, "")
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// A token made and not shown is lost, and the one before it is dead.
func TestRepoTokenThatCantBePrinted(t *testing.T) {
	for _, args := range [][]string{{"repo", "token", "shop", "--name", "api"}, {"repo", "token", "shop", "--name", "api", "--json"}} {
		var calls tokenCalls
		h := tokenHarness(t, &calls, "", tokenAnswer{201, madeTokenBody})
		h.deps.Stdout = fullDisk{}

		code := cli.Run(args, h.deps)

		h.assertOutput(t, code, 1, "", "The token was made, but couldn't be shown: no space left on device. Run cadre repo token shop --name api again.\n")
	}
}

// A token is sent back over https only, as an account's token is sent.
func TestRepoTokenOverPlainHTTPAsksForNothing(t *testing.T) {
	var calls tokenCalls
	srv := tokenServer(t, &calls, tokenAnswer{201, madeTokenBody})
	cfg := colette()
	cfg.Logins[0].URL = "http://colette.cadre.test"
	h := newHarness(t, srv, cfg, nil)
	h.deps.HTTP = hostClient(srv)

	code := cli.Run([]string{"repo", "token", "shop", "--name", "api"}, h.deps)

	h.assertOutput(t, code, 1, "", "Cadre sends a key or a token over https only. Sign in to an https address first.\n")
	if len(calls.paths) != 0 {
		t.Errorf("calls = %q, want none", calls.paths)
	}
}

func writeStub(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestRepoTokenUsage(t *testing.T) {
	for _, args := range [][]string{
		{"repo", "token"},
		{"repo", "token", "shop", "api"},
		{"repo", "token", "shop", "--name"},
		{"repo", "token", "shop", "--name", ""},
		{"repo", "token", "shop", "--name", "api", "--name", "web"},
	} {
		var calls tokenCalls
		h := tokenHarness(t, &calls, "", tokenAnswer{201, madeTokenBody})

		code := cli.Run(args, h.deps)

		h.assertOutput(t, code, 2, "", "Usage: cadre repo token <repo> [--name <app>]\nRun cadre help repo token for details.\n")
		if len(calls.paths) != 0 {
			t.Errorf("%q: calls = %q, want none", args, calls.paths)
		}
	}
}

// The help and the README say the same about a deploy token.
func TestRepoTokenIsDocumentedInStep(t *testing.T) {
	srv, _ := helpServer(t)
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}

	for name, text := range map[string]string{"help": helpFor(t, srv, "help", "repo", "token"), "README": strings.ReplaceAll(string(readme), "`", "")} {
		said := strings.Join(strings.Fields(text), " ")
		for _, want := range []string{
			"It prints the token once, with the call to add to the deploy.",
			"Run again, it says when the app last reported and asks before replacing the token: the old one stops working at once.",
			"Only a yes typed at a terminal replaces it.",
			"The token stops working when whoever made it leaves the organization, or the app is removed. It is sent over https only, or from a loopback address.",
			"Run a repo's deploys one at a time: the last report wins.",
		} {
			if !strings.Contains(said, want) {
				t.Errorf("%s doesn't say %q", name, want)
			}
		}
	}
}
