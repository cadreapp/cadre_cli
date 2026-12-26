package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

// hostileJSON is text a colleague could store, as JSON: a cleared screen, a C1 control, a bidi override, a carriage
// return, a tab, new lines and an emoji whose two parts a joiner holds together. hostileText is the same text decoded,
// and hostileShown what a terminal is given of it.
const (
	hostileJSON  = `# A\u001b[2J\u009b\u202eB\r\n\n\tC \ud83d\udc69\u200d\ud83d\udcbb \u06cc\u200c\u062e\n`
	hostileText  = "# A\x1b[2J\u009b\u202eB\r\n\n\tC \U0001F469\u200d\U0001F4BB \u06cc\u200c\u062e\n"
	hostileShown = "# A[2JB\n\n\tC \U0001F469\u200d\U0001F4BB \u06cc\u200c\u062e\n"
)

const hostileSpecBody = `{"slug":"wish-reminders","milestone":2,"url":"u","spec":"` + hostileJSON + `","version":"v1","updated_by":null,"updated_at":null}`

// The answer's end goal holds what JSON's encoder leaves as it is: a C1 control, a bidi override and a joiner.
const hostileProjectBody = `{"slug":"wish-reminders","name":"Wish","end_goal":"A\u009b\u202eB \ud83d\udc69\u200d\ud83d\udcbb","home_repo":"colette/wish","canvas_url":null,"version":4,"archived":false,"url":"u","milestones":[]}`

func hostileProjectFile(endGoal string) string {
	return "{\n  \"slug\": \"wish-reminders\",\n  \"name\": \"Wish\",\n  \"end_goal\": \"" + endGoal +
		"\",\n  \"home_repo\": \"colette/wish\",\n  \"canvas_url\": null,\n  \"version\": 4,\n  \"milestones\": []\n}\n"
}

func TestPullPrintsNoControlCharactersOnATerminalAndTheStoredBytesElsewhere(t *testing.T) {
	storedProject := hostileProjectFile("A\u009b\u202eB \U0001F469\u200d\U0001F4BB")
	for _, c := range []struct {
		name, body, stored, shown string
		args                      []string
	}{
		{"spec pull", hostileSpecBody, hostileText, hostileShown, []string{"spec", "pull", "wish-reminders/2"}},
		{"project pull", hostileProjectBody, storedProject, hostileProjectFile("AB \U0001F469\u200d\U0001F4BB"), []string{"project", "pull", "wish-reminders"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got statusRequest
			srv := statusServer(t, 200, c.body, &got)
			pull := func(terminal bool, extra ...string) string {
				h := newHarness(t, srv, colette(), nil)
				h.deps.StdoutTerminal = func() bool { return terminal }
				if code := cli.Run(append(c.args, extra...), h.deps); code != 0 {
					t.Fatalf("%q: code = %d, stderr %q", extra, code, h.errb)
				}
				return h.out.String()
			}

			if out := pull(true); out != c.shown {
				t.Errorf("on a terminal: stdout = %q\nwant %q", out, c.shown)
			}
			if out := pull(false); out != c.stored {
				t.Errorf("piped: stdout = %q\nwant %q", out, c.stored)
			}
			if out := pull(true, "--json"); out != c.body {
				t.Errorf("--json on a terminal: stdout = %q\nwant %q", out, c.body)
			}
			file := filepath.Join(t.TempDir(), "pulled")
			pull(true, "-o", file)
			if b, err := os.ReadFile(file); err != nil || string(b) != c.stored {
				t.Errorf("-o on a terminal: file = %q, %v\nwant %q", b, err, c.stored)
			}
		})
	}
}

// With no StdoutTerminal, as in the real cadre, stdout's own mode decides: a redirect to a file gets the stored bytes.
func TestPullRedirectedToAFileKeepsTheStoredBytes(t *testing.T) {
	var got statusRequest
	srv := statusServer(t, 200, hostileSpecBody, &got)
	h := newHarness(t, srv, colette(), nil)
	file, err := os.Create(filepath.Join(t.TempDir(), "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	h.deps.Stdout = file

	if code := cli.Run([]string{"spec", "pull", "wish-reminders/2"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	if b, err := os.ReadFile(file.Name()); err != nil || string(b) != hostileText {
		t.Errorf("file = %q, %v\nwant %q", b, err, hostileText)
	}
}
