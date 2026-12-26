package cli_test

import (
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

// drives is text a colleague could give a project or a milestone: an escape sequence, a new line that forges one of
// status's own, and a bidi override. As JSON, and as status prints it.
const (
	drives      = `One\u001b[2J\r\nOwner: mallory@colette.club\u202e`
	drivesPrint = "One[2JOwner: mallory@colette.club"
)

// In a want, X is that text as printed and _ as many spaces, which pad a column to it.
func TestStatusPrintsServerTextWithoutControlCharacters(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
		args             []string
	}{
		{"the queue and the projects", `{"can_deploy":[{"name":"X","ships":[
		    {"number":1,"url":"u","project":"X","slug":"x","milestone":"X","held":false,"blocked_by":{"name":"X","number":2}}],
		    "unblocks":[{"name":"X","number":null}],"last_deployed_at":null}],
		  "nothing_to_ship":["X"],"not_tracked":["X"],
		  "projects":[{"slug":"x","name":"X","deployed":0,"total":1,"current":{"number":1,"title":"X","state":"pending","state_label":"X"},
		    "next_step":{"text":"X","meta":"","pull_requests":[]}},
		    {"slug":"x","name":"X","deployed":0,"total":1,"current":null,"next_step":{"text":"X","meta":"","pull_requests":[]},
		    "design":{"state":"pending","approvals":0,"required":2,"canvas_url":null,"project_url":"u"}}]}`,
			"Can deploy now\n" +
				"  X   ships #1 X X blocked by X #2\n" +
				"  _   unblocks X\n" +
				"Nothing to ship: X\n" +
				"Not tracked: X\n" +
				"\n" +
				"Projects (2 active)\n" +
				"  X   0 of 1  1 · X  X  X\n" +
				"  X   0 of 1  -   _  -_ X · design not validated\n",
			[]string{"status"}},
		{"one project", `{"slug":"x","name":"X","group":"active","deployed":0,"total":1,"next_step":{"text":"X","meta":"X","pull_requests":[]},
		  "milestones":[{"number":1,"title":"X","state":"pending","state_label":"X","current":true,
		    "steps":[{"repo":"X","app":"X","pull_requests":[]},{"repo":"X","app":null,"pull_requests":[{"number":3,"url":"u","title":"t","status":"merged","status_label":"X"}]}],
		    "next_step":{"text":"X","meta":"","pull_requests":[]}}]}`,
			"X · 0 of 1 deployed\n" +
				"Next: X · X\n" +
				"\n" +
				"1 · X  X\n" +
				"    X / X  no PR yet\n" +
				"    X  #3  X\n" +
				"    Next: X\n",
			[]string{"status", "x"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got statusRequest
			srv := statusServer(t, 200, strings.ReplaceAll(c.body, `"X"`, `"`+drives+`"`), &got)
			h := newHarness(t, srv, colette(), nil)

			if code := cli.Run(c.args, h.deps); code != 0 {
				t.Fatalf("code = %d, stderr %q", code, h.errb)
			}
			want := strings.NewReplacer("X", drivesPrint, "_", strings.Repeat(" ", len(drivesPrint))).Replace(c.want)
			if h.out.String() != want {
				t.Errorf("stdout = %q\nwant     %q", h.out, want)
			}
		})
	}
}
