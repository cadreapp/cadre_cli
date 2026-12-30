package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An ssh that never answers, or that ends with something of its own still holding its output, isn't waited for.
func TestServerStopsWaitingForSSH(t *testing.T) {
	for _, tc := range []struct {
		name, script   string
		timeout, delay time.Duration
	}{
		{"it never answers", "exec /bin/sleep 30", 50 * time.Millisecond, time.Minute},
		{"it leaves something running", "/bin/sleep 30 &\nexit 0", time.Minute, 50 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			defer func(timeout, delay time.Duration) { sshTimeout, sshWaitDelay = timeout, delay }(sshTimeout, sshWaitDelay)
			sshTimeout, sshWaitDelay = tc.timeout, tc.delay
			remote, ok := ParseRemote("git@gitlab-work:acme/shop-api.git")
			if !ok {
				t.Fatal("ParseRemote = false")
			}

			began := time.Now()
			if got := remote.Server(context.Background()); got != "gitlab-work" {
				t.Errorf("Server = %q, want gitlab-work", got)
			}
			if took := time.Since(began); took > 20*time.Second {
				t.Errorf("Server took %s", took)
			}
		})
	}
}
