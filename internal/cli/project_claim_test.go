package cli_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

// claimedAnswer is the server's answer to a claim of wish-reminders/2, whose project ada owns. owner is the
// milestone's, as JSON.
func claimedAnswer(claimed string, yours, underWay bool, owner string) string {
	return fmt.Sprintf(`{"slug":"wish-reminders","milestone":2,"claimed":%q,"yours":%t,"under_way":%t,"project_owner":{"email":"ada@colette.club","since":"2026-12-16T09:30:00Z"},"milestone_owner":%s}`,
		claimed, yours, underWay, owner)
}

const (
	ownedByAda  = `{"email":"ada@colette.club","since":"2026-12-16T09:30:00Z"}`
	ownedByTheo = `{"email":"theo@colette.club","since":"2026-12-24T23:30:00Z"}`
)

func TestProjectClaimSaysWhoseTheMilestoneIs(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
	}{
		{"the project and the milestone", claimedAnswer("project", true, false, ownedByAda),
			"You own wish-reminders now.\n"},
		{"the project alone, the milestone under way", claimedAnswer("project", false, true, ownedByTheo),
			"You own wish-reminders now.\ntheo@colette.club owns milestone 2 of wish-reminders since Dec 24; it's under way, so it stays theirs.\n"},
		{"the project alone", claimedAnswer("project", false, false, ownedByTheo),
			"You own wish-reminders now.\ntheo@colette.club owns milestone 2 of wish-reminders since Dec 24.\n"},
		{"the milestone", claimedAnswer("milestone", true, false, ownedByAda),
			"Milestone 2 of wish-reminders is yours now.\n"},
		{"nothing, already yours", claimedAnswer("nothing", true, false, ownedByAda),
			"You already own milestone 2 of wish-reminders.\n"},
		{"nothing, someone else's", claimedAnswer("nothing", false, false, ownedByTheo),
			"theo@colette.club owns milestone 2 of wish-reminders since Dec 24.\n"},
		{"nothing, someone else's and under way", claimedAnswer("nothing", false, true, ownedByTheo),
			"theo@colette.club owns milestone 2 of wish-reminders since Dec 24; it's under way, so it stays theirs.\n"},
		{"nothing, done and nobody's", claimedAnswer("nothing", false, false, "null"),
			"Milestone 2 of wish-reminders is done, and nobody owns it.\n"},
		{"an email that drives the terminal", claimedAnswer("nothing", false, false, `{"email":"theo\u001b[2J@colette.club","since":"2026-12-24T23:30:00Z"}`),
			"theo[2J@colette.club owns milestone 2 of wish-reminders since Dec 24.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got linkRequest
			srv := linkServer(t, 200, c.body, &got)
			h := newHarness(t, srv, colette(), nil)

			if code := cli.Run([]string{"project", "claim", "wish-reminders", "--milestone", "2"}, h.deps); code != 0 {
				t.Fatalf("code = %d, stderr %q", code, h.errb)
			}
			if h.out.String() != c.want {
				t.Errorf("stdout = %q\nwant     %q", h.out, c.want)
			}
			if got.method != "POST" || got.path != "/api/projects/wish-reminders/claim" || got.auth != "Bearer cadre_abc" {
				t.Errorf("request = %+v", got)
			}
			if len(got.body) != 2 || got.body["milestone"] != 2.0 || got.body["anyway"] != false {
				t.Errorf("body = %v", got.body)
			}
		})
	}
}

// The slug printed is the answer's, without what could drive the terminal.
func TestProjectClaimPrintsTheAnswersSlug(t *testing.T) {
	for _, c := range []struct {
		body, want string
	}{
		{claimedAnswer("project", false, false, ownedByTheo), "You own gifts[2J now.\ntheo@colette.club owns milestone 2 of gifts[2J since Dec 24.\n"},
		{claimedAnswer("milestone", true, false, ownedByAda), "Milestone 2 of gifts[2J is yours now.\n"},
		{claimedAnswer("nothing", true, false, ownedByAda), "You already own milestone 2 of gifts[2J.\n"},
		{claimedAnswer("nothing", false, false, "null"), "Milestone 2 of gifts[2J is done, and nobody owns it.\n"},
	} {
		var got linkRequest
		srv := linkServer(t, 200, strings.Replace(c.body, "wish-reminders", `gifts\u001b[2J`, 1), &got)
		h := newHarness(t, srv, colette(), nil)

		cli.Run([]string{"project", "claim", "wish-reminders", "--milestone", "2"}, h.deps)

		if h.out.String() != c.want {
			t.Errorf("stdout = %q, want %q", h.out, c.want)
		}
	}
}

func TestProjectClaimSinceIsADayInUTCWhateverTheZone(t *testing.T) {
	zone := time.Local
	time.Local = time.FixedZone("ahead", 14*60*60)
	t.Cleanup(func() { time.Local = zone })
	var got linkRequest
	srv := linkServer(t, 200, claimedAnswer("nothing", false, false, `{"email":"theo@colette.club","since":"2026-12-25T01:00:00+02:00"}`), &got)
	h := newHarness(t, srv, colette(), nil)

	cli.Run([]string{"project", "claim", "wish-reminders", "--milestone", "2"}, h.deps)

	if want := "theo@colette.club owns milestone 2 of wish-reminders since Dec 24.\n"; h.out.String() != want {
		t.Errorf("stdout = %q, want %q", h.out, want)
	}
}

func TestProjectClaimAnyway(t *testing.T) {
	for _, args := range [][]string{
		{"project", "claim", "wish-reminders", "--milestone", "2", "--anyway"},
		{"project", "claim", "--anyway", "--milestone=2", "wish-reminders"},
	} {
		var got linkRequest
		srv := linkServer(t, 200, claimedAnswer("milestone", true, false, ownedByAda), &got)
		h := newHarness(t, srv, colette(), nil)

		if code := cli.Run(args, h.deps); code != 0 {
			t.Fatalf("%q: code = %d, stderr %q", args, code, h.errb)
		}
		if got.path != "/api/projects/wish-reminders/claim" || got.body["milestone"] != 2.0 || got.body["anyway"] != true {
			t.Errorf("%q: request = %+v", args, got)
		}
	}
}

// Someone else keeps a milestone claimed with --anyway once it is under way, or done.
func TestProjectClaimAnywaySaysWhyItStaysTheirs(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
	}{
		{"under way", claimedAnswer("nothing", false, true, ownedByTheo),
			"theo@colette.club owns milestone 2 of wish-reminders since Dec 24; it's under way, so it stays theirs.\n"},
		{"done", claimedAnswer("nothing", false, false, ownedByTheo),
			"theo@colette.club owns milestone 2 of wish-reminders since Dec 24; it's done, so it stays theirs.\n"},
		{"the project alone, the milestone under way", claimedAnswer("project", false, true, ownedByTheo),
			"You own wish-reminders now.\ntheo@colette.club owns milestone 2 of wish-reminders since Dec 24; it's under way, so it stays theirs.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got linkRequest
			srv := linkServer(t, 200, c.body, &got)
			h := newHarness(t, srv, colette(), nil)

			if code := cli.Run([]string{"project", "claim", "wish-reminders", "--milestone", "2", "--anyway"}, h.deps); code != 0 {
				t.Fatalf("code = %d, stderr %q", code, h.errb)
			}
			if h.out.String() != c.want {
				t.Errorf("stdout = %q\nwant     %q", h.out, c.want)
			}
		})
	}
}

func TestProjectClaimJSON(t *testing.T) {
	var got linkRequest
	body := claimedAnswer("nothing", false, true, ownedByTheo)
	srv := linkServer(t, 200, body, &got)
	h := newHarness(t, srv, colette(), nil)

	if code := cli.Run([]string{"project", "claim", "wish-reminders", "--milestone", "2", "--json"}, h.deps); code != 0 || h.out.String() != body {
		t.Errorf("code = %d, stdout = %q, stderr %q", code, h.out, h.errb)
	}
}

func TestProjectClaimErrors(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   func(server string) string
	}{
		{404, `{"error":"not_found"}`, func(server string) string { return "No project wish-reminders on " + server + ".\n" }},
		{404, `{"error":"milestone_not_found"}`, func(server string) string { return "No milestone wish-reminders/9 on " + server + ".\n" }},
		{404, `{"errors":{"detail":"Not Found"}}`, func(server string) string {
			return "Could not complete the request to " + server + ": the server answered with an unexpected status 404\n"
		}},
		{422, `{"errors":[{"path":"milestone","message":"is invalid"}]}`, func(string) string { return "milestone: is invalid\n" }},
		{401, `{"error":"unauthorized"}`, func(string) string { return msgKeyRefused }},
	} {
		var got linkRequest
		srv := linkServer(t, c.status, c.body, &got)
		h := newHarness(t, srv, colette(), nil)

		if code := cli.Run([]string{"project", "claim", "wish-reminders", "--milestone", "9"}, h.deps); code != 1 || h.out.Len() != 0 {
			t.Errorf("%d %s: code = %d, stdout = %q", c.status, c.body, code, h.out)
		}
		if want := c.want(srv.URL); h.errb.String() != want {
			t.Errorf("%d %s: stderr = %q, want %q", c.status, c.body, h.errb, want)
		}
	}
}

func TestProjectClaimUsage(t *testing.T) {
	var got linkRequest
	srv := linkServer(t, 200, claimedAnswer("milestone", true, false, ownedByAda), &got)
	for _, args := range [][]string{
		{},
		{"wish-reminders"},
		{"wish-reminders/2"},
		{"--milestone", "2"},
		{"wish-reminders", "--milestone"},
		{"wish-reminders", "--milestone="},
		{"wish-reminders", "--milestone", ""},
		{"wish-reminders", "--milestone", "--anyway"},
		{"wish-reminders", "--milestone", "0"},
		{"wish-reminders", "--milestone", "-1"},
		{"wish-reminders", "--milestone", "02"},
		{"wish-reminders", "--milestone", "+2"},
		{"wish-reminders", "--milestone", "2x"},
		{"wish-reminders", "--milestone", "99999999999999999999"},
		{"wish-reminders", "--milestone", "2", "--milestone", "3"},
		{"wish-reminders", "extra", "--milestone", "2"},
	} {
		h := newHarness(t, srv, colette(), nil)
		if code := cli.Run(append([]string{"project", "claim"}, args...), h.deps); code != 2 || h.errb.String() != usageProjectClaim {
			t.Errorf("%q: code = %d, stderr %q", args, code, h.errb)
		}
	}
	if got.calls != 0 {
		t.Errorf("the server was called: %+v", got)
	}
}

func TestProjectClaimNotSignedIn(t *testing.T) {
	var got linkRequest
	srv := linkServer(t, 200, claimedAnswer("milestone", true, false, ownedByAda), &got)
	h := newHarness(t, srv, nil, nil)

	if code := cli.Run([]string{"project", "claim", "wish-reminders", "--milestone", "2"}, h.deps); code != 1 ||
		!strings.Contains(h.errb.String(), "Not signed in. Run cadre login.") || got.calls != 0 {
		t.Errorf("code = %d, stderr %q, calls %d", code, h.errb, got.calls)
	}
}
