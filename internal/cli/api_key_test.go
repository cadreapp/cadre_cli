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
