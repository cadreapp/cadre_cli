package cli_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

// ownedProject is a project's status with its owner and its only milestone's, each as JSON.
func ownedProject(projectOwner, milestoneOwner string) string {
	return fmt.Sprintf(`{"slug":"w","name":"Wish","group":"active","deployed":0,"total":1,"owner":%s,
	  "next_step":{"text":"Open the PR","meta":"","pull_requests":[]},
	  "design":{"state":"pending","approvals":1,"required":2,"canvas_url":null,"project_url":"u"},
	  "milestones":[{"number":1,"title":"One","state":"planned","state_label":"Planned","current":true,"owner":%s,
	    "steps":[{"repo":"colette-api","app":null,"pull_requests":[]}],
	    "next_step":{"text":"Open the PR","meta":"","pull_requests":[]}}]}`, projectOwner, milestoneOwner)
}

func TestProjectStatusNamesTheOwners(t *testing.T) {
	const (
		header    = "Wish · 0 of 1 deployed\n"
		rest      = "Design not validated · 1 of 2 approvals\nNext: Open the PR\n\n1 · One  Planned\n"
		milestone = "    colette-api  no PR yet\n    Next: Open the PR\n"
	)
	for _, c := range []struct {
		name, projectOwner, milestoneOwner, want string
	}{
		{"the milestone follows the project", ownedByAda, ownedByAda,
			header + "Owner: ada@colette.club since Dec 16\n" + rest + milestone},
		{"the milestone is the same person's, since another day", ownedByAda, `{"email":"ada@colette.club","since":"2026-12-20T09:30:00Z"}`,
			header + "Owner: ada@colette.club since Dec 16\n" + rest + milestone},
		{"the milestone is another person's", ownedByAda, ownedByTheo,
			header + "Owner: ada@colette.club since Dec 16\n" + rest + "    Owner: theo@colette.club since Dec 24\n" + milestone},
		{"the milestone is nobody's", ownedByAda, "null",
			header + "Owner: ada@colette.club since Dec 16\n" + rest + "    Owner: nobody\n" + milestone},
		{"the project is nobody's, its milestone is someone's", "null", ownedByTheo,
			header + rest + "    Owner: theo@colette.club since Dec 24\n" + milestone},
		{"nobody owns either", "null", "null",
			header + rest + milestone},
		{"an email that drives the terminal", `{"email":"ada\u001b[2J@colette.club","since":"2026-12-16T09:30:00Z"}`, ownedByTheo,
			header + "Owner: ada[2J@colette.club since Dec 16\n" + rest + "    Owner: theo@colette.club since Dec 24\n" + milestone},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got statusRequest
			srv := statusServer(t, 200, ownedProject(c.projectOwner, c.milestoneOwner), &got)
			h := newHarness(t, srv, colette(), nil)

			if code := cli.Run([]string{"status", "w"}, h.deps); code != 0 {
				t.Fatalf("code = %d, stderr %q", code, h.errb)
			}
			if h.out.String() != c.want {
				t.Errorf("stdout = %q\nwant     %q", h.out, c.want)
			}
		})
	}
}

func TestProjectStatusOwnerSinceIsADayInUTCWhateverTheZone(t *testing.T) {
	previous := time.Local
	time.Local = time.FixedZone("ahead", 3*60*60)
	t.Cleanup(func() { time.Local = previous })
	var got statusRequest
	body := `{"slug":"w","name":"Wish","group":"active","deployed":0,"total":0,"owner":{"email":"ada@colette.club","since":"2026-12-17T01:30:00+02:00"},"next_step":null,"milestones":[]}`
	srv := statusServer(t, 200, body, &got)
	h := newHarness(t, srv, colette(), nil)

	cli.Run([]string{"status", "w"}, h.deps)

	if want := "Wish · 0 of 0 deployed\nOwner: ada@colette.club since Dec 16\n"; h.out.String() != want {
		t.Errorf("stdout = %q, want %q", h.out, want)
	}
}
