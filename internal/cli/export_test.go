package cli

import (
	"testing"
	"time"
)

// SetVercelWhoamiTimeout makes cadre wait d for vercel whoami until the test ends.
func SetVercelWhoamiTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	old := vercelWhoamiTimeout
	vercelWhoamiTimeout = d
	t.Cleanup(func() { vercelWhoamiTimeout = old })
}

// SetRecordTimeout gives skills record only d to ask git and read the skill, until the test ends.
func SetRecordTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	old := recordTimeout
	recordTimeout = d
	t.Cleanup(func() { recordTimeout = old })
}
