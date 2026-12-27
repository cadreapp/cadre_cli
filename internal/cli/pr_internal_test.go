package cli

import "testing"

func TestTypedAddress(t *testing.T) {
	for _, c := range []struct{ address, shown, host string }{
		{"https://git.acme.com:8443/a/b/pulls/7", "https://git.acme.com:8443/a/b/pulls/7", "git.acme.com:8443"},
		{"https://ada:secret@git.acme.com/a/b/pulls/7", "https://git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"https://ada@git.acme.com/a/b/pulls/7", "https://git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"https://ada:sec@ret@git.acme.com/a/b/pulls/7", "https://git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"https://ada:sec%ret@git.acme.com/a/b/pulls/7?q=100%", "https://git.acme.com/a/b/pulls/7?q=100%", "git.acme.com"},
		{"ada:secret@git.acme.com/a/b/pulls/7", "git.acme.com/a/b/pulls/7", "git.acme.com"},
		{" https://ada:secret@git.acme.com/a/b/pulls/7", " https://git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"//ada:secret@git.acme.com/a/b/pulls/7", "//git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"https:/ada:secret@git.acme.com/a/b/pulls/7", "https:/git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"\u00a0https://ada:secret@git.acme.com/a/b/pulls/7", "\u00a0https://git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"<https://ada:secret@git.acme.com/a/b/pulls/7>", "<https://git.acme.com/a/b/pulls/7>", "git.acme.com"},
		{"ada:secret@git.acme.com:/a/b/pulls/7", "git.acme.com:/a/b/pulls/7", "git.acme.com:"},
		{"https://github.com/a/b/pull/4?next=https://git.acme.com/a", "https://github.com/a/b/pull/4?next=https://git.acme.com/a", "github.com"},
		{"https://github.com/a/b/pull/4#note@ada", "https://github.com/a/b/pull/4#note@ada", "github.com"},
		{"https://git.acme.com/a/b/pulls/7\n", "https://git.acme.com/a/b/pulls/7", "git.acme.com"},
		{"https://ada:secret@\x1b[31mgit.acme.com/a", "https://[31mgit.acme.com/a", "[31mgit.acme.com"},
	} {
		if shown, host := typedAddress(c.address); shown != c.shown || host != c.host {
			t.Errorf("typedAddress(%q) = %q, %q, want %q, %q", c.address, shown, host, c.shown, c.host)
		}
	}
}
