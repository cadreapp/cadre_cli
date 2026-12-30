package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An ssh that never answers isn't waited for. Nor is what it leaves holding its output, and its answer counts.
func TestServerStopsWaitingForSSH(t *testing.T) {
	for _, tc := range []struct {
		name, script, want string
		timeout, delay     time.Duration
	}{
		{"it never answers", "exec /bin/sleep 30", "gitlab-work", 50 * time.Millisecond, 50 * time.Millisecond},
		{"it leaves something running", "/bin/sleep 30 &\necho 'hostname gitlab.acme.com'", "gitlab.acme.com", time.Minute, 50 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_SSH_COMMAND", "'"+filepath.Join(dir, "ssh")+"'")
			defer func(timeout, delay time.Duration) { sshTimeout, sshWaitDelay = timeout, delay }(sshTimeout, sshWaitDelay)
			sshTimeout, sshWaitDelay = tc.timeout, tc.delay
			remote, ok := ParseRemote("git@gitlab-work:acme/shop-api.git")
			if !ok {
				t.Fatal("ParseRemote = false")
			}

			began := time.Now()
			if got := (Checkout{Dir: dir}).Server(context.Background(), remote); got != tc.want {
				t.Errorf("Server = %q, want %q", got, tc.want)
			}
			if took := time.Since(began); took > 20*time.Second {
				t.Errorf("Server took %s", took)
			}
		})
	}
}
