package cli_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// at is a moment of Dec 29, 2026, in this computer's zone, which the test sets to one that isn't UTC.
func at(t *testing.T, clock string) time.Time {
	t.Helper()
	old := time.Local
	time.Local = time.FixedZone("Brussels", 3600)
	t.Cleanup(func() { time.Local = old })
	moment, err := time.ParseInLocation("2006-01-02 15:04", "2026-12-29 "+clock, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return moment
}

// seen records a load on wish-reminders/3 in api at clock, by the agent and in time, but for what change says.
func (r *skillsRig) seen(clock string, skill outbox.Skill, change func(e *outbox.Entry)) {
	r.t.Helper()
	inTime := false
	e := outbox.Entry{
		Kind: outbox.Seen, At: at(r.t, clock), Organization: "colette", Project: "wish-reminders", Milestone: 3, Repo: "api",
		Skill: skill, CodeBefore: &inTime,
	}
	if change != nil {
		change(&e)
	}
	if err := outbox.Write(r.outbox(), e); err != nil {
		r.t.Fatal(err)
	}
}

// reviewed records a verdict on wish-reminders/3 in api at clock.
func (r *skillsRig) reviewed(clock string, skill outbox.Skill, verdict string, files int, rules ...outbox.Rule) {
	r.t.Helper()
	r.seen(clock, skill, func(e *outbox.Entry) {
		e.Kind, e.CodeBefore, e.Verdict, e.Files, e.Rules = outbox.Reviewed, nil, verdict, files, rules
	})
}

var (
	conventions = outbox.Skill{Name: "elixir-phoenix-conventions:elixir-phoenix-conventions", Marketplace: "colette-club", Version: "0.8.0", Fingerprint: "c1", Commit: "b10ca93d00d"}
	oban        = outbox.Skill{Name: "elixir-phoenix-guide:oban-essentials", Marketplace: "elixir-phoenix-guide", Version: "2.6.1", Fingerprint: "o1", Commit: "d602f03ad29"}
	ash         = outbox.Skill{Name: "ash-framework", Repository: "https://github.com/colette-club/api", Folder: ".agents/skills/ash-framework", Fingerprint: "a1", Commit: "0a1b2c3d4e5"}
	breakCheck  = outbox.Skill{Name: "engineering-review:break-check", Marketplace: "cadre", Version: "0.37.1", Fingerprint: "b1", Commit: "0e1044aef65"}
)

func late(e *outbox.Entry) {
	late := true
	e.CodeBefore = &late
}

func TestSkillsSeen(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	// Written in another order than they happened.
	r.reviewed("17:00", conventions, outbox.Broken, 6, outbox.Rule{Rule: "#21", About: "Return the result of a call that can fail"})
	r.reviewed("17:00", oban, outbox.Followed, 2)
	r.reviewed("17:00", breakCheck, outbox.Nothing, 0)
	r.seen("16:40", breakCheck, func(e *outbox.Entry) { late(e); e.AfterReview = true })
	r.seen("15:10", oban, func(e *outbox.Entry) { late(e); e.Subagent = true })
	r.seen("14:05", ash, func(e *outbox.Entry) { e.Typed = true })
	r.seen("14:02", conventions, nil)
	r.seen("15:30", conventions, late) // again: only the first load counts
	for _, other := range []func(e *outbox.Entry){
		func(e *outbox.Entry) { e.Milestone = 4 },
		func(e *outbox.Entry) { e.Project = "gift-wrapping" },
		func(e *outbox.Entry) { e.Organization = "northwind" },
		func(e *outbox.Entry) { e.Repo = "web" },
	} {
		r.seen("14:00", outbox.Skill{Name: "other:other"}, other)
	}

	const want = `wish-reminders/3 in api

elixir-phoenix-conventions:elixir-phoenix-conventions
  0.8.0 at b10ca93, first loaded Dec 29 14:02 by the agent, in time
  The review says rule #21 was broken: Return the result of a call that can fail
ash-framework
  committed at 0a1b2c3, first loaded Dec 29 14:05 by you, in time
  Not reviewed yet
elixir-phoenix-guide:oban-essentials
  2.6.1 at d602f03, first loaded Dec 29 15:10 by a subagent, late
  The review says it was followed, in 2 files
engineering-review:break-check
  0.37.1 at 0e1044a, first loaded Dec 29 16:40 by the agent, after a review started
  The review says it had nothing to apply to
`
	r.assertOutput(t, r.run("skills", "seen"), 0, want, "")
	mustGit(t, r.clone, "switch", "main") // a milestone is asked for once its branch is gone
	r.assertOutput(t, r.run("skills", "seen", "wish-reminders/3", "--org", "colette"), 0, want, "")
	if n := r.calls.Load(); n != 0 {
		t.Errorf("Cadre was called %d times", n)
	}
}

func TestSkillsSeenOfOneSkill(t *testing.T) {
	version := func(version, fingerprint, commit string) outbox.Skill {
		return outbox.Skill{Name: "greet:hello", Marketplace: "acme", Version: version, Fingerprint: fingerprint, Commit: commit}
	}
	for _, c := range []struct {
		name   string
		record func(r *skillsRig)
		want   string // what follows the first two lines
	}{
		{"two texts", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "f1", "aaaaaaaaa"), nil)
			r.seen("15:00", version("1.1.0", "f2", "bbbbbbbbb"), late)
		}, "greet:hello\n  1.0.0 at aaaaaaa, first loaded Dec 29 14:00 by the agent, in time\n" +
			"  1.1.0 at bbbbbbb, first loaded Dec 29 15:00 by the agent, late\n  Not reviewed yet\n"},
		{"one text in two versions", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "f1", ""), nil)
			r.seen("15:00", version("1.0.1", "f1", ""), nil)
		}, "greet:hello\n  1.0.0, first loaded Dec 29 14:00 by the agent, in time\n  Not reviewed yet\n"},
		{"two versions of unknown text", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "", ""), nil)
			r.seen("15:00", version("1.0.1", "", "abc"), nil)
			r.seen("16:00", version("1.0.1", "", "abc"), nil)
		}, "greet:hello\n  1.0.0, first loaded Dec 29 14:00 by the agent, in time\n" +
			"  1.0.1 at abc, first loaded Dec 29 15:00 by the agent, in time\n  Not reviewed yet\n"},
		{"a known text and an unknown one", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "f1", ""), nil)
			r.seen("15:00", version("1.0.0", "", ""), nil)
		}, "greet:hello\n  1.0.0, first loaded Dec 29 14:00 by the agent, in time\n" +
			"  1.0.0, first loaded Dec 29 15:00 by the agent, in time\n  Not reviewed yet\n"},
		{"nothing known", func(r *skillsRig) {
			r.seen("14:00", outbox.Skill{Name: "greet:hello"}, func(e *outbox.Entry) { e.CodeBefore = nil })
		}, "greet:hello\n  version not known, first loaded Dec 29 14:00 by the agent, timing not known\n  Not reviewed yet\n"},
		{"a committed skill whose commit isn't known", func(r *skillsRig) {
			r.seen("14:00", outbox.Skill{Name: "ash", Folder: ".claude/skills/ash", Fingerprint: "f1"}, nil)
		}, "ash\n  committed, commit not known, first loaded Dec 29 14:00 by the agent, in time\n  Not reviewed yet\n"},
		{"the newest verdict wins, on a skill nobody saw", func(r *skillsRig) {
			r.reviewed("15:00", version("1.0.0", "f1", ""), outbox.Followed, 1)
			r.reviewed("14:00", version("1.0.0", "f1", ""), outbox.Nothing, 0)
		}, "greet:hello\n  Not seen loading\n  The review says it was followed, in 1 file\n"},
		{"followed in no file named, then two rules broken", func(r *skillsRig) {
			r.reviewed("14:00", outbox.Skill{Name: "a:a"}, outbox.Followed, 0)
			r.reviewed("15:00", outbox.Skill{Name: "b:b"}, outbox.Broken, 3, outbox.Rule{Rule: "#1", About: "one"}, outbox.Rule{Rule: "Names", About: "two"})
		}, "a:a\n  Not seen loading\n  The review says it was followed\n" +
			"b:b\n  Not seen loading\n  The review says rule #1 was broken: one\n  The review says rule Names was broken: two\n"},
		{"one name from two marketplaces", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "f1", ""), nil)
			r.seen("15:00", outbox.Skill{Name: "greet:hello", Marketplace: "globex", Version: "2.0.0", Fingerprint: "f1"}, nil)
		}, "greet:hello (acme)\n  1.0.0, first loaded Dec 29 14:00 by the agent, in time\n  Not reviewed yet\n" +
			"greet:hello (globex)\n  2.0.0, first loaded Dec 29 15:00 by the agent, in time\n  Not reviewed yet\n"},
		{"one name from a marketplace and from one that isn't known", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "f1", ""), nil)
			r.seen("14:30", version("1.0.0", "f1", ""), nil)
			r.seen("15:00", outbox.Skill{Name: "greet:hello"}, nil)
			r.reviewed("16:00", outbox.Skill{Name: "greet:hello"}, outbox.Followed, 2)
		}, "greet:hello\n  1.0.0, first loaded Dec 29 14:00 by the agent, in time\n" +
			"  version not known, first loaded Dec 29 15:00 by the agent, in time\n  The review says it was followed, in 2 files\n"},
		{"one name from a marketplace that isn't known, then from one that is", func(r *skillsRig) {
			r.seen("14:00", outbox.Skill{Name: "greet:hello"}, nil)
			r.reviewed("15:00", version("1.0.0", "f1", ""), outbox.Followed, 2)
		}, "greet:hello\n  version not known, first loaded Dec 29 14:00 by the agent, in time\n  The review says it was followed, in 2 files\n"},
		{"one name from two marketplaces and from one that isn't known", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "f1", ""), nil)
			r.seen("15:00", outbox.Skill{Name: "greet:hello", Marketplace: "globex", Version: "2.0.0", Fingerprint: "f1"}, nil)
			r.reviewed("16:00", outbox.Skill{Name: "greet:hello"}, outbox.Followed, 2)
		}, "greet:hello (acme)\n  1.0.0, first loaded Dec 29 14:00 by the agent, in time\n  Not reviewed yet\n" +
			"greet:hello (globex)\n  2.0.0, first loaded Dec 29 15:00 by the agent, in time\n  Not reviewed yet\n" +
			"greet:hello\n  Not seen loading\n  The review says it was followed, in 2 files\n"},
		{"a plugin's skill and a committed one of its name", func(r *skillsRig) {
			r.seen("14:00", version("1.0.0", "f1", ""), nil)
			r.seen("15:00", outbox.Skill{Name: "greet:hello", Folder: "greet/.claude/skills/hello", Fingerprint: "f2"}, nil)
		}, "greet:hello (acme)\n  1.0.0, first loaded Dec 29 14:00 by the agent, in time\n  Not reviewed yet\n" +
			"greet:hello\n  committed, commit not known, first loaded Dec 29 15:00 by the agent, in time\n  Not reviewed yet\n"},
		{"text that drives a terminal", func(r *skillsRig) {
			r.seen("14:00", outbox.Skill{Name: "x:\x1b[31mred", Marketplace: "m", Version: "1\x1b[0m", Commit: "a\x1bb"}, nil)
			r.reviewed("15:00", outbox.Skill{Name: "x:\x1b[31mred", Marketplace: "m"}, outbox.Broken, 1, outbox.Rule{Rule: "\x1b#1", About: "a\x1bb"})
		}, "x:[31mred\n  1[0m at ab, first loaded Dec 29 14:00 by the agent, in time\n  The review says rule #1 was broken: ab\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newSkillsRig(t)
			r.track("colette/wish-reminders/3")
			c.record(r)
			r.assertOutput(t, r.run("skills", "seen"), 0, "wish-reminders/3 in api\n\n"+c.want, "")
		})
	}
}

func TestSkillsSeenWithNothingRecorded(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.assertOutput(t, r.run("skills", "seen"), 0, "No skill recorded on wish-reminders/3 in api yet.\n", "")
	r.assertOutput(t, r.run("skills", "seen", "gift-wrapping/1"), 0, "No skill recorded on gift-wrapping/1 in api yet.\n", "")
	r.assertOutput(t, r.run("skills", "seen", "--json"), 0, "[]\n", "")
}

func TestSkillsSeenOfSeveralOrganizations(t *testing.T) {
	r := newSkillsRig(t)
	r.seen("14:00", conventions, func(e *outbox.Entry) { e.Organization = "northwind" })
	r.seen("15:00", conventions, nil)
	r.seen("16:00", ash, nil)
	r.seen("17:00", ash, func(e *outbox.Entry) { e.Organization, e.Milestone = "acme", 4 })

	r.assertOutput(t, r.run("skills", "seen", "wish-reminders/3"), 1, "",
		"wish-reminders/3 is recorded for colette, northwind. Add --org <slug> to say which organization.\n")
	if code := r.run("skills", "seen", "wish-reminders/3", "--org", "northwind"); code != 0 || !strings.Contains(r.out.String(), "14:00") || strings.Contains(r.out.String(), "ash-framework") {
		t.Errorf("code = %d, stdout %q, want northwind's one load", code, r.out)
	}
	getenv := r.deps.Getenv
	r.deps.Getenv = func(key string) string {
		if key == "CADRE_ORG" {
			return "not an organization"
		}
		return getenv(key)
	}
	r.assertOutput(t, r.run("skills", "seen", "wish-reminders/3"), 2, "", "CADRE_ORG must be an organization's address name, such as colette.\n")
}

func TestSkillsSeenWithFilesItCannotRead(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.write(filepath.Join(r.outbox(), "1-a.json"), "{")
	r.assertOutput(t, r.run("skills", "seen"), 0, "No skill recorded on wish-reminders/3 in api yet.\n\n1 file couldn't be read.\n", "")
	r.write(filepath.Join(r.outbox(), "2-b.json"), `{"format":2}`)
	r.assertOutput(t, r.run("skills", "seen"), 0, "No skill recorded on wish-reminders/3 in api yet.\n\n2 files couldn't be read.\n", "")
	r.assertOutput(t, r.run("skills", "seen", "--json"), 0, "[]\n", "2 files couldn't be read.\n")
}

func TestSkillsSeenAsJSON(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.seen("14:00", conventions, nil)
	r.seen("14:01", ash, func(e *outbox.Entry) { e.Milestone = 4 })

	if code := r.run("skills", "seen", "--json"); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, r.errb)
	}
	var got []outbox.Entry
	if err := json.Unmarshal([]byte(r.out.String()), &got); err != nil {
		t.Fatal(err)
	}
	if want := r.entries()[:1]; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	// Only one organization has the milestone in this repo, so nobody is asked which.
	r.seen("14:02", ash, func(e *outbox.Entry) { e.Milestone, e.Organization, e.Repo = 4, "northwind", "web" })
	if code := r.run("skills", "seen", "wish-reminders/4"); code != 0 || !strings.Contains(r.out.String(), "ash-framework") {
		t.Errorf("milestone 4: code = %d, stdout %q, stderr %q", code, r.out, r.errb)
	}
}

func TestTheBranchsMilestoneIsOfOneOrganization(t *testing.T) {
	const another = "This branch is tracked for colette. Leave out --org, or name the milestone.\n"
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	file := r.reviewOf(followedSkill)
	r.assertOutput(t, r.run("skills", "seen", "--org", "northwind"), 2, "", another)
	r.assertOutput(t, r.run("skills", "review", "--file", file, "--org", "northwind"), 2, "", another)
	if got := r.entries(); len(got) != 0 {
		t.Errorf("entries = %+v, want none", got)
	}
	for _, args := range [][]string{{"skills", "seen", "--org", "colette"}, {"skills", "review", "--file", file, "--org", "colette"}} {
		if code := r.run(args...); code != 0 {
			t.Errorf("%q: code = %d, stderr %q", args, code, r.errb)
		}
	}
}

func TestSkillsSeenRefuses(t *testing.T) {
	r := newSkillsRig(t)
	r.assertOutput(t, r.run("skills", "seen"), 1, "", "This branch isn't tracked. Run cadre skills track <project>/<n> first, or name the milestone.\n")
	r.assertOutput(t, r.run("skills", "seen", "--check"), 1, "", "This branch isn't tracked. Run cadre skills track <project>/<n> first, or name the milestone.\n")

	r.write(r.outbox(), "a file where the folder goes")
	if code := r.run("skills", "seen", "wish-reminders/3"); code != 1 || r.out.Len() != 0 || r.errb.Len() == 0 {
		t.Errorf("code = %d, stdout %q, stderr %q, want a refusal", code, r.out, r.errb)
	}

	getenv := r.deps.Getenv
	r.deps.Getenv = func(string) string { return "" }
	if code := r.run("skills", "seen", "wish-reminders/3"); code != 1 || r.out.Len() != 0 || r.errb.Len() == 0 {
		t.Errorf("no home folder: code = %d, stdout %q, stderr %q, want a refusal", code, r.out, r.errb)
	}
	r.deps.Getenv = getenv
	t.Chdir(t.TempDir())
	r.assertOutput(t, r.run("skills", "seen", "wish-reminders/3"), 1, "", "This folder isn't a checkout with an origin. Run cadre skills seen in one.\n")
}
