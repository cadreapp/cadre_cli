package cli_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// reviewOf is a review's file with the skills written as JSON.
func (r *skillsRig) reviewOf(skills string) string {
	r.t.Helper()
	path := filepath.Join(r.t.TempDir(), "review.json")
	r.write(path, `{"skills":[`+skills+`]}`)
	return path
}

const (
	followedSkill = `{"skill":"greet:hello","verdict":"followed","files":2}`
	brokenSkill   = `{"skill":"other:rules","verdict":"broken","files":6,"rules":[{"rule":"#21","about":"Return the result of a call that can fail"}]}`
	nothingSkill  = `{"skill":"other:tests","verdict":"nothing to apply it to","files":0}`
	personalSkill = `{"skill":"dataviz","verdict":"followed","files":1}`
)

func TestSkillsReviewWritesOneEntryPerSkill(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	before := time.Now()

	code := r.run("skills", "review", "--file", r.reviewOf(followedSkill+","+brokenSkill+","+nothingSkill))

	r.assertOutput(t, code, 0, "Recorded the review of 3 skills on wish-reminders/3.\n", "")
	if n := r.calls.Load(); n != 0 {
		t.Errorf("Cadre was called %d times", n)
	}
	got := r.entries()
	if len(got) != 3 || got[0].At.Before(before) {
		t.Fatalf("entries = %+v, want 3 from now", got)
	}
	want := map[string]outbox.Entry{
		"greet:hello": {Verdict: outbox.Followed, Files: 2, Skill: outbox.Skill{Name: "greet:hello", Marketplace: "acme", Version: "1.0.0", Commit: "sha-1.0.0"}},
		"other:rules": {Verdict: outbox.Broken, Files: 6, Skill: outbox.Skill{Name: "other:rules"},
			Rules: []outbox.Rule{{Rule: "#21", About: "Return the result of a call that can fail"}}},
		"other:tests": {Verdict: outbox.Nothing, Skill: outbox.Skill{Name: "other:tests"}},
	}
	for _, e := range got {
		w := want[e.Skill.Name]
		w.Format, w.Kind, w.At, w.Agent, w.Repo, w.Branch = 1, outbox.Reviewed, e.At, "claude", "api", "wish-reminders-3"
		w.Organization, w.Project, w.Milestone = "colette", "wish-reminders", 3
		w.Skill.Fingerprint = e.Skill.Fingerprint
		if !reflect.DeepEqual(e, w) {
			t.Errorf("entry = %+v\nwant    %+v", e, w)
		}
	}
}

func TestSkillsReviewOfANamedMilestone(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")

	code := r.run("skills", "review", "wish-reminders/4", "--file", r.reviewOf(followedSkill))
	r.assertOutput(t, code, 0, "Recorded the review of 1 skill on wish-reminders/4.\n", "")
	if got := r.entries(); len(got) != 1 || got[0].Milestone != 4 || got[0].Organization != "colette" || got[0].Branch != "" {
		t.Errorf("entries = %+v, want one on milestone 4, whose branch isn't known", got)
	}

	code = r.run("skills", "review", "wish-reminders/9", "--file", r.reviewOf(followedSkill))
	r.assertOutput(t, code, 1, "", "No milestone wish-reminders/9 on "+r.url+".\n")
	if got := r.entries(); len(got) != 1 {
		t.Errorf("%d entries, want the first alone", len(got))
	}
}

func TestSkillsReviewLeavesOutWhatTheTeamDoesNotHave(t *testing.T) {
	const why = "only an installed plugin's skill, or one committed in this repo, is recorded.\n"
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")

	code := r.run("skills", "review", "--file", r.reviewOf(personalSkill+","+followedSkill+`,{"skill":"my-notes","verdict":"followed","files":1}`))
	r.assertOutput(t, code, 0, "Recorded the review of 1 skill on wish-reminders/3.\nLeft out dataviz, my-notes: "+why, "")

	const answer = `{"organization":"colette","project":"wish-reminders","milestone":3,"recorded":["greet:hello"],"left_out":["dataviz"]}` + "\n"
	r.assertOutput(t, r.run("skills", "review", "--json", "--file", r.reviewOf(personalSkill+","+followedSkill)), 0, answer, "")

	r.assertOutput(t, r.run("skills", "review", "--file", r.reviewOf(personalSkill)), 0,
		"Recorded the review of 0 skills on wish-reminders/3.\nLeft out dataviz: "+why, "")
	if got := r.entries(); len(got) != 2 {
		t.Errorf("%d entries, want 2", len(got))
	}
}

func TestSkillsReviewRefuses(t *testing.T) {
	long := strings.Repeat("é", 201)
	hundredAndOne := make([]string, 101)
	for i := range hundredAndOne {
		hundredAndOne[i] = fmt.Sprintf(`{"skill":"greet:s%d","verdict":"followed","files":1}`, i)
	}
	rule := func(rule, about string) string {
		return fmt.Sprintf(`{"skill":"greet:hello","verdict":"broken","files":1,"rules":[{"rule":%q,"about":%q}]}`, rule, about)
	}
	for name, c := range map[string]struct{ skills, want string }{
		"no skill":                   {``, "The review names no skill.\n"},
		"101 skills":                 {strings.Join(hundredAndOne, ","), "The review names 101 skills. It can name 100 at most.\n"},
		"a skill with no name":       {followedSkill + `,{"verdict":"followed"}`, "Skill 2 of the review has no name.\n"},
		"the same skill twice":       {followedSkill + "," + followedSkill, "greet:hello is in the review twice.\n"},
		"another verdict":            {`{"skill":"greet:hello","verdict":"fine"}`, `greet:hello: the verdict "fine" isn't followed, broken or nothing to apply it to.` + "\n"},
		"broken with no rule":        {`{"skill":"greet:hello","verdict":"broken","files":1}`, "greet:hello: a broken skill needs the rules broken.\n"},
		"a rule and followed":        {`{"skill":"greet:hello","verdict":"followed","rules":[{"rule":"#1","about":"x"}]}`, "greet:hello: only a broken skill has rules.\n"},
		"fewer than no files":        {`{"skill":"greet:hello","verdict":"followed","files":-1}`, "greet:hello: files can't be less than 0.\n"},
		"a rule with no name":        {rule("", "x"), "greet:hello: a rule needs its number or heading, and a few words.\n"},
		"a rule with no words":       {rule("#1", " "), "greet:hello: a rule needs its number or heading, and a few words.\n"},
		"a rule with a long name":    {rule(long, "x"), "greet:hello: a rule's name and words take 200 characters each at most.\n"},
		"a rule with too many words": {rule("#1", long), "greet:hello: a rule's name and words take 200 characters each at most.\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSkillsRig(t)
			r.track("colette/wish-reminders/3")
			r.assertOutput(t, r.run("skills", "review", "--file", r.reviewOf(c.skills)), 1, "", c.want)
			if got := r.entries(); len(got) != 0 {
				t.Errorf("entries = %+v, want none", got)
			}
		})
	}
}

func TestSkillsReviewTakesTwoHundredCharacters(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	words := strings.Repeat("é", 200)
	file := r.reviewOf(fmt.Sprintf(`{"skill":"greet:hello","verdict":"broken","files":1,"rules":[{"rule":%q,"about":%q}]}`, words, words))
	if code := r.run("skills", "review", "--file", file); code != 0 {
		t.Errorf("code = %d, stderr %q", code, r.errb)
	}
}

func TestSkillsReviewWithoutWhatItNeeds(t *testing.T) {
	const untracked = "This branch isn't tracked. Run cadre skills track <project>/<n> first, or name the milestone.\n"
	r := newSkillsRig(t)
	file := r.reviewOf(followedSkill)
	r.assertOutput(t, r.run("skills", "review", "--file", file), 1, "", untracked)

	r.track("not a milestone")
	r.assertOutput(t, r.run("skills", "review", "--file", file), 1, "", untracked)

	r.track("colette/wish-reminders/3")
	missing := filepath.Join(t.TempDir(), "missing.json")
	if code := r.run("skills", "review", "--file", missing); code != 1 || !strings.HasPrefix(r.errb.String(), "cannot read "+missing) {
		t.Errorf("a missing file: code = %d, stderr %q", code, r.errb)
	}
	r.write(missing, "{")
	r.assertOutput(t, r.run("skills", "review", "--file", missing), 1, "", missing+" isn't a review: unexpected end of JSON input\n")

	mustGit(t, r.clone, "switch", "--detach")
	r.assertOutput(t, r.run("skills", "review", "--file", file), 1, "", untracked)

	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"skills", "review", "--file", file}, {"skills", "review", "wish-reminders/3", "--file", file}} {
		r.assertOutput(t, r.run(args...), 1, "", "This folder isn't a checkout with an origin. Run cadre skills review in one.\n")
	}
	if got := r.entries(); len(got) != 0 {
		t.Errorf("entries = %+v, want none", got)
	}
}

func TestSkillsReviewForgetsAfterNinetyDays(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	if err := outbox.Write(r.outbox(), outbox.Entry{Kind: outbox.Seen, At: time.Now().AddDate(0, 0, -91)}); err != nil {
		t.Fatal(err)
	}
	if code := r.run("skills", "review", "--file", r.reviewOf(followedSkill)); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, r.errb)
	}
	if got := r.entries(); len(got) != 1 || got[0].Kind != outbox.Reviewed {
		t.Errorf("entries = %+v, want the review alone", got)
	}
}

func TestSkillsReviewWhereItCannotWrite(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.write(r.outbox(), "a file where the folder goes")
	if code := r.run("skills", "review", "--file", r.reviewOf(followedSkill)); code != 1 || r.out.Len() != 0 || r.errb.Len() == 0 {
		t.Errorf("code = %d, stdout %q, stderr %q, want a refusal", code, r.out, r.errb)
	}

	file := r.reviewOf(followedSkill)
	r.deps.Getenv = func(string) string { return "" }
	if code := r.run("skills", "review", "--file", file); code != 1 || r.out.Len() != 0 || r.errb.Len() == 0 {
		t.Errorf("no home folder: code = %d, stdout %q, stderr %q, want a refusal", code, r.out, r.errb)
	}
}
