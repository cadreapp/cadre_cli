package cli_test

import (
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

func TestSpecMilestoneNumberTooLarge(t *testing.T) {
	var got specRequest
	srv := pullServer(t, 200, pulledBody, &got)
	h := newHarness(t, srv, colette(), nil)

	if code := cli.Run([]string{"spec", "pull", "wish-reminders/99999999999999999999"}, h.deps); code != 2 || h.errb.String() != usageSpecPull {
		t.Errorf("code = %d, stderr %q", code, h.errb)
	}
	if got.method != "" {
		t.Errorf("the server was called: %+v", got)
	}
}
