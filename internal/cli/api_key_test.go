package cli_test

import (
	"bytes"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
	"github.com/cadreapp/cadre_cli/internal/config"
)

const envKeyHost = "colette.usecadre.app"

// meAtColette answers GET /api/me as ada at Colette, on any address.
func meAtColette(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/me" {
		writeJSON(w, 404, `{"error":"not_found"}`)
		return
	}
	writeJSON(w, 200, `{"email":"ada@colette.club","organization":{"slug":"colette","name":"Colette","url":"https://colette.usecadre.app"}}`)
}

// keyHarness is a pickHarness with CADRE_API_KEY set to key, and env's other variables.
func keyHarness(t *testing.T, f *fakeCadre, cfg *config.Config, key string, env map[string]string) *harness {
	t.Helper()
	vars := map[string]string{"CADRE_API_KEY": key}
	for k, v := range env {
		vars[k] = v
	}
	return pickHarness(t, f, cfg, vars)
}

// assertKeyNotPrinted fails when the key from the environment, cadre_env, shows on stdout or stderr.
func assertKeyNotPrinted(t *testing.T, h *harness) {
	t.Helper()
	if strings.Contains(h.out.String()+h.errb.String(), "cadre_env") {
		t.Errorf("the key was printed: stdout %q, stderr %q", h.out, h.errb)
	}
}

func readConfigBytes(t *testing.T, h *harness) []byte {
	t.Helper()
	raw, err := os.ReadFile(h.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAPIKeyTalksToTheOrganizationsAddress(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, colette(), " cadre_env \n", map[string]string{"CADRE_ORG": "colette", "CADRE_URL": f.srv.URL})
	before := readConfigBytes(t, h)

	if code := cli.Run([]string{"whoami"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	want := []visit{{envKeyHost, "/api/me", "Bearer cadre_env"}}
	if got := f.all(); !equalVisits(got, want) {
		t.Errorf("visits = %v, want %v", got, want)
	}
	if got := requested(h.deps.HTTP); !slices.Equal(got, []string{"https://colette.usecadre.app/api/me"}) {
		t.Errorf("requested %v", got)
	}
	if after := readConfigBytes(t, h); !bytes.Equal(before, after) {
		t.Errorf("config changed:\n%s\nwas\n%s", after, before)
	}
	if h.errb.Len() != 0 {
		t.Errorf("stderr = %q, want none", h.errb)
	}
	assertKeyNotPrinted(t, h)
}

func TestAPIKeyOrgFlagWinsOverCadreOrg(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, nil, "cadre_env", map[string]string{"CADRE_ORG": "northwind"})

	if code := cli.Run([]string{"whoami", "--org", "colette"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	if got := f.all(); len(got) != 1 || got[0].host != envKeyHost {
		t.Errorf("visits = %v, want one to %s", got, envKeyHost)
	}
	assertKeyNotPrinted(t, h)
}

func TestAPIKeyNeedsAnOrganization(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, colette(), "cadre_env", nil)

	if code := cli.Run([]string{"whoami"}, h.deps); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if want := "CADRE_API_KEY needs CADRE_ORG or --org to say which organization.\n"; h.errb.String() != want {
		t.Errorf("stderr = %q, want %q", h.errb, want)
	}
	if got := f.all(); len(got) != 0 {
		t.Errorf("visits = %v, want none", got)
	}
	assertKeyNotPrinted(t, h)
}

func TestAPIKeyRefusesABadOrganization(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, nil, "cadre_env", map[string]string{"CADRE_ORG": "Bad--Org"})

	if code := cli.Run([]string{"whoami"}, h.deps); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if want := "CADRE_ORG must be an organization's address name, such as colette.\n"; h.errb.String() != want {
		t.Errorf("stderr = %q, want %q", h.errb, want)
	}
	if got := f.all(); len(got) != 0 {
		t.Errorf("visits = %v, want none", got)
	}
}

func TestAPIKeyRefusesABadOrgFlag(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, nil, "cadre_env", nil)

	if code := cli.Run([]string{"whoami", "--org", "Bad"}, h.deps); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if want := "--org must be an organization's address name, such as colette.\n"; h.errb.String() != want {
		t.Errorf("stderr = %q, want %q", h.errb, want)
	}
	if got := f.all(); len(got) != 0 {
		t.Errorf("visits = %v, want none", got)
	}
}

func TestAPIKeyNeverOpensTheConfig(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":     `{not json`,
		"legacy login": `{"url":"https://northwind.usecadre.app","api_key":"cadre_old","email":"ada@northwind.test"}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeCadre(t, meAtColette)
			h := keyHarness(t, f, nil, "cadre_env", map[string]string{"CADRE_ORG": "colette"})
			before := writeConfig(t, h, body)

			if code := cli.Run([]string{"whoami"}, h.deps); code != 0 {
				t.Fatalf("code = %d, stderr %q", code, h.errb)
			}
			want := []visit{{envKeyHost, "/api/me", "Bearer cadre_env"}}
			if got := f.all(); !equalVisits(got, want) {
				t.Errorf("visits = %v, want %v", got, want)
			}
			if after := readConfigBytes(t, h); !bytes.Equal(before, after) {
				t.Errorf("config changed:\n%s", after)
			}
		})
	}
}

func TestBlankAPIKeyIsUnset(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, withLogins("colette"), " \t\n", nil)

	if code := cli.Run([]string{"whoami"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	want := []visit{{"colette.cadre.test", "/api/me", "Bearer cadre_colette"}}
	if got := f.all(); !equalVisits(got, want) {
		t.Errorf("visits = %v, want %v", got, want)
	}
}

func TestProxyInjectedSendsNoAuthorization(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, colette(), "proxy-injected", map[string]string{"CADRE_ORG": "colette"})

	if code := cli.Run([]string{"whoami"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	want := []visit{{envKeyHost, "/api/me", ""}}
	if got := f.all(); !equalVisits(got, want) {
		t.Errorf("visits = %v, want %v", got, want)
	}
}

func TestAPIKeyFollowsNoRedirect(t *testing.T) {
	f := newFakeCadre(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://elsewhere.test/api/me")
		w.WriteHeader(http.StatusFound)
	})
	h := keyHarness(t, f, nil, "cadre_env", map[string]string{"CADRE_ORG": "colette"})

	if code := cli.Run([]string{"whoami"}, h.deps); code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if got := f.all(); len(got) != 1 || got[0].host != envKeyHost {
		t.Errorf("visits = %v, want one to %s", got, envKeyHost)
	}
	assertKeyNotPrinted(t, h)
}

func equalVisits(got, want []visit) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// refusing answers every request with a 401 whose body names another organization and echoes the key.
func refusing(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 401, `{"error":"unauthorized","organization":"acme","key":"cadre_env"}`)
}

const msgEnvKeyRefused = "CADRE_API_KEY is not a valid key for colette. Make a new one on https://colette.usecadre.app/keys."

func TestRefusedAPIKey(t *testing.T) {
	for _, tc := range []struct{ name, key, want string }{
		{"key", "cadre_env", msgEnvKeyRefused + "\n"},
		{"proxy-injected", "proxy-injected", msgEnvKeyRefused + " Check the network secret for colette.usecadre.app.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, command := range [][]string{{"whoami"}, {"status"}} {
				f := newFakeCadre(t, refusing)
				h := keyHarness(t, f, nil, tc.key, map[string]string{"CADRE_ORG": "colette"})

				if code := cli.Run(command, h.deps); code != 1 {
					t.Fatalf("%v: code = %d, want 1", command, code)
				}
				if h.errb.String() != tc.want {
					t.Errorf("%v: stderr = %q, want %q", command, h.errb, tc.want)
				}
				if strings.Contains(h.out.String()+h.errb.String(), "acme") {
					t.Errorf("%v: the 401 body was shown: %q", command, h.errb)
				}
				assertKeyNotPrinted(t, h)
			}
		})
	}
}

func TestWhoamiNamesTheAPIKey(t *testing.T) {
	for _, key := range []string{"cadre_env", "proxy-injected"} {
		f := newFakeCadre(t, meAtColette)
		h := keyHarness(t, f, nil, key, map[string]string{"CADRE_ORG": "colette"})

		if code := cli.Run([]string{"whoami"}, h.deps); code != 0 {
			t.Fatalf("%s: code = %d, stderr %q", key, code, h.errb)
		}
		if want := "Signed in to Colette (colette.usecadre.app) as ada@colette.club (CADRE_API_KEY).\n"; h.out.String() != want {
			t.Errorf("%s: stdout = %q, want %q", key, h.out, want)
		}
		assertKeyNotPrinted(t, h)
	}
}

func TestWhoamiJSONIsUnchangedByTheAPIKey(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, nil, "cadre_env", map[string]string{"CADRE_ORG": "colette"})

	if code := cli.Run([]string{"whoami", "--json"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	want := `{"email":"ada@colette.club","url":"https://colette.usecadre.app","organization":{"slug":"colette","name":"Colette"}}` + "\n"
	if h.out.String() != want {
		t.Errorf("stdout = %q, want %q", h.out, want)
	}
}

// assertNoVisitWithTheEnvKey fails when any request to f carried CADRE_API_KEY's key, cadre_env.
func assertNoVisitWithTheEnvKey(t *testing.T, f *fakeCadre) {
	t.Helper()
	for _, v := range f.all() {
		if strings.Contains(v.auth, "cadre_env") {
			t.Errorf("a request carried the env key: %v", v)
		}
	}
}

const msgLoginBesideAPIKey = "CADRE_API_KEY is set, so other commands use it, not this login.\n"

func TestLoginWithAPIKeySetSaysSo(t *testing.T) {
	s := loginServer(t, 600, answering(approvedColette))
	h := keyHarness(t, s.fakeCadre, nil, "cadre_env", nil)

	if code := cli.Run([]string{"login"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	if want := wwwCodeLines + signedInAsAda + msgLoginBesideAPIKey; h.out.String() != want {
		t.Errorf("stdout = %q, want %q", h.out, want)
	}
	want := []config.Login{{Organization: "colette", URL: "https://colette.usecadre.app", APIKey: "cadre_new", Email: "ada@colette.club"}}
	if got := h.load(t); !slices.Equal(got.Logins, want) {
		t.Errorf("logins = %+v, want %+v", got.Logins, want)
	}
	assertNoVisitWithTheEnvKey(t, s.fakeCadre)
	assertKeyNotPrinted(t, h)

	h = keyHarness(t, s.fakeCadre, nil, "cadre_env", nil)
	if code := cli.Run([]string{"login", "--json"}, h.deps); code != 0 {
		t.Fatalf("--json: code = %d, stderr %q", code, h.errb)
	}
	if !strings.HasSuffix(h.errb.String(), msgLoginBesideAPIKey) || strings.Contains(h.out.String(), "CADRE_API_KEY") {
		t.Errorf("--json: stdout = %q, stderr = %q, want the note on stderr alone", h.out, h.errb)
	}
}

func TestLoginWithBlankAPIKeySaysNothing(t *testing.T) {
	s := loginServer(t, 600, answering(approvedColette))
	h := keyHarness(t, s.fakeCadre, nil, "  ", nil)

	if code := cli.Run([]string{"login"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	if want := wwwCodeLines + signedInAsAda; h.out.String() != want {
		t.Errorf("stdout = %q, want %q", h.out, want)
	}
}

func TestOrgsAndLogoutIgnoreAPIKey(t *testing.T) {
	inCloneOfColetteAPI(t)
	f := newFakeCadre(t, followingColette(t))
	h := keyHarness(t, f, withLogins("northwind", "colette"), "cadre_env", nil)

	if code := cli.Run([]string{"orgs"}, h.deps); code != 0 {
		t.Fatalf("orgs: code = %d, stderr %q", code, h.errb)
	}
	if want := orgsLine("colette", " (this folder)") + orgsLine("northwind", ""); h.out.String() != want {
		t.Errorf("orgs: stdout = %q, want %q", h.out, want)
	}
	if code := cli.Run([]string{"logout"}, h.deps); code != 0 {
		t.Fatalf("logout: code = %d, stderr %q", code, h.errb)
	}
	if got := h.load(t).Slugs(); !slices.Equal(got, []string{"northwind"}) {
		t.Errorf("logins left = %v, want northwind", got)
	}
	if len(f.all()) == 0 {
		t.Fatal("no request: the followers check didn't run")
	}
	assertNoVisitWithTheEnvKey(t, f)
	assertKeyNotPrinted(t, h)
}

func TestOrgsMigratesWithTheStoredKeyUnderAPIKey(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := keyHarness(t, f, nil, "cadre_env", nil)
	writeConfig(t, h, `{"url":"https://colette.usecadre.app","api_key":"cadre_old","email":"ada@colette.club"}`)

	if code := cli.Run([]string{"orgs"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	want := []visit{{envKeyHost, "/api/me", "Bearer cadre_old"}}
	if got := f.all(); !equalVisits(got, want) {
		t.Errorf("visits = %v, want %v", got, want)
	}
	assertKeyNotPrinted(t, h)
}

func TestHelpDocumentsAPIKey(t *testing.T) {
	f := newFakeCadre(t, meAtColette)
	h := pickHarness(t, f, nil, nil)
	if code := cli.Run([]string{"help"}, h.deps); code != 0 {
		t.Fatalf("code = %d", code)
	}
	overview := h.out.String()
	env := strings.Index(overview, "\nEnvironment:\n")
	if env < 0 {
		t.Fatalf("help has no Environment part:\n%s", overview)
	}
	for _, want := range []string{"CADRE_ORG", "CADRE_API_KEY", "CADRE_CONFIG_DIR"} {
		if !strings.Contains(overview[env:], "  "+want+" ") {
			t.Errorf("Environment doesn't list %s:\n%s", want, overview[env:])
		}
	}

	h = pickHarness(t, f, nil, nil)
	if code := cli.Run([]string{"help", "whoami"}, h.deps); code != 0 {
		t.Fatalf("whoami: code = %d", code)
	}
	for _, want := range []string{"CADRE_API_KEY", "--org or CADRE_ORG", "(CADRE_API_KEY)", "proxy-injected"} {
		if !strings.Contains(squashed(h.out.String()), want) {
			t.Errorf("whoami help doesn't say %q:\n%s", want, h.out)
		}
	}
}
