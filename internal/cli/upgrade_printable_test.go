package cli_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
	"github.com/cadreapp/cadre_cli/internal/release"
)

// failingTransport fails each request whose path ends in path with err, and sends every other one.
type failingTransport struct {
	path string
	err  error
	next http.RoundTripper
}

func (f failingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, f.path) {
		return nil, f.err
	}
	return f.next.RoundTrip(req)
}

func TestUpgradePrintsANetworkErrorWithoutControlCharacters(t *testing.T) {
	sums := release.ChecksumsName("0.5.0")
	for _, c := range []struct{ name, path, said string }{
		{"finding the release", latestPath, "Could not find the latest cadre on GitHub"},
		{"downloading the archive", "/download/" + hostAsset(), "Could not download " + hostAsset()},
		{"downloading the checksums", "/download/" + sums, "Could not download " + sums},
	} {
		t.Run(c.name, func(t *testing.T) {
			gh := newFakeGitHub(t, newRelease(t, "v0.5.0"))
			h := newUpgradeHarness(t, gh.srv, "0.4.0")
			hostile := errors.New("bad \x1b[2J\u202eanswer\nUpgraded cadre")
			h.env.HTTP = &http.Client{Transport: failingTransport{c.path, hostile, gh.srv.Client().Transport}}

			if code := cli.Run([]string{"upgrade"}, h.env); code != 1 {
				t.Fatalf("code = %d, want 1", code)
			}
			want := c.said + `: Get "` + gh.srv.URL + c.path + `": bad [2JanswerUpgraded cadre` + "\n"
			if got := h.errb.String(); got != want {
				t.Errorf("stderr = %q\nwant     %q", got, want)
			}
			if got := h.binary(t); got != oldBinary {
				t.Errorf("binary = %q, want it unchanged", got)
			}
		})
	}
}
