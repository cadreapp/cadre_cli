// Package outbox keeps what an agent's skills did on a milestone as files on this computer, one per load or verdict.
// Nothing here is sent.
package outbox

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cadreapp/cadre_cli/internal/config"
)

// format is the shape of the files this cadre writes, and the only one it reads.
const format = 1

// What an entry's Kind can be.
const (
	Seen     = "seen"     // the agent's tool said it loaded the skill
	Reviewed = "reviewed" // a review compared the code with the skill's rules
)

// What a review's Verdict can be.
const (
	Followed = "followed"
	Broken   = "broken"
	Nothing  = "nothing" // the change has nothing the skill covers
)

// Entry is one load of a skill, or one verdict on it.
type Entry struct {
	Format        int       `json:"format"` // set by Write
	Kind          string    `json:"kind"`
	At            time.Time `json:"at"`
	Organization  string    `json:"organization"`
	Project       string    `json:"project"`
	Milestone     int       `json:"milestone"`
	Repo          string    `json:"repo"`
	Branch        string    `json:"branch"`
	Agent         string    `json:"agent"`
	Skill         Skill     `json:"skill"`
	Subagent      bool      `json:"subagent"`
	Typed         bool      `json:"typed"`          // a person typed the skill's name
	CodeBefore    *bool     `json:"code_before"`    // whether the branch already had code changes; nil when git couldn't tell
	CodeCommitted bool      `json:"code_committed"` // some of that code was committed, so it stays the branch's whatever git shows later
	AfterReview   bool      `json:"after_review"`   // a review had started in the conversation
	Conversation  string    `json:"conversation"`
	Call          string    `json:"call"` // the tool call's id, empty when typed
	Verdict       string    `json:"verdict,omitempty"`
	Files         int       `json:"files,omitempty"` // how many files the skill was checked against
	Rules         []Rule    `json:"rules,omitempty"` // the rules broken
}

// Skill is a skill in one version. Every field but Name is empty when cadre couldn't be sure of it.
type Skill struct {
	Name        string `json:"name"`        // as the agent names it: plugin:skill, or skill for a committed one
	Marketplace string `json:"marketplace"` // empty for a committed skill
	Version     string `json:"version"`     // the plugin's; empty for a committed skill
	Fingerprint string `json:"fingerprint"` // a hash of the skill's files
	Repository  string `json:"repository"`  // the address of the git repository it came from
	Folder      string `json:"folder"`      // the skill's folder there
	Commit      string `json:"commit"`
}

// Rule is a rule of a skill that a review found broken.
type Rule struct {
	Rule  string `json:"rule"`  // its number, such as #21, or its heading
	About string `json:"about"` // the rule in a few words
}

// Dir is the folder of the entries: skills, beside cadre's config file.
func Dir(getenv func(string) string) (string, error) {
	configFile, err := config.Path(getenv)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(configFile), "skills"), nil
}

// What the name of a file being written starts and ends with.
const tmpPrefix, tmpSuffix = ".skill-", ".tmp"

// Write adds e to dir, whole or not at all, in a file only the person can read. Writes at the same time each get a
// file of their own.
func Write(dir string, e Entry) error {
	e.Format = format
	e.At = e.At.UTC()
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// os.CreateTemp makes the file 0600.
	tmp, err := os.CreateTemp(dir, tmpPrefix+"*"+tmpSuffix)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, fmt.Sprintf("%d-%s-%s-%s.json", e.At.UnixNano(), e.conversationKey(), e.branchKey(), rand.Text())))
}

// conversationKey and branchKey stand for the entry's conversation and for its branch, on its milestone and in its
// repo, in its file's name, so that Related opens no other file.
func (e Entry) conversationKey() string { return key(e.Conversation) }

func (e Entry) branchKey() string {
	return key(e.Organization, e.Project, strconv.Itoa(e.Milestone), e.Repo, e.Branch)
}

func key(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// Read is every entry in dir, the oldest first, and how many files it skipped because they are damaged or in a format
// this cadre doesn't know. A missing dir has none. When ctx ends first, the error is the context's.
func Read(ctx context.Context, dir string) (entries []Entry, skipped int, err error) {
	return readNamed(ctx, dir, func(string) bool { return true })
}

// Related is Read for the entries of e's conversation, and for those of its branch, on its milestone and in its repo.
// How many others dir holds hardly slows it.
func Related(ctx context.Context, dir string, e Entry) (entries []Entry, skipped int, err error) {
	conversation, branch := e.conversationKey(), e.branchKey()
	return readNamed(ctx, dir, func(name string) bool {
		parts := strings.Split(name, "-")
		return len(parts) == 4 && (parts[1] == conversation || parts[2] == branch)
	})
}

// readNamed is Read for the files whose name is wanted.
func readNamed(ctx context.Context, dir string, wanted func(name string) bool) (entries []Entry, skipped int, err error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if filepath.Ext(file.Name()) != ".json" || !wanted(file.Name()) {
			continue
		}
		e, err := read(filepath.Join(dir, file.Name()))
		if err != nil {
			skipped++
			continue
		}
		entries = append(entries, e)
	}
	slices.SortStableFunc(entries, func(a, b Entry) int { return a.At.Compare(b.At) })
	return entries, skipped, nil
}

// errFormat means a file is in a format this cadre doesn't know.
var errFormat = errors.New("unknown format")

func read(path string) (Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Entry{}, err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return Entry{}, err
	}
	if e.Format != format {
		return Entry{}, errFormat
	}
	return e, nil
}

// Prune deletes the entries of dir written before the time before, and what a Write stopped halfway left then. Any other
// file stays.
func Prune(dir string, before time.Time) error {
	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, file := range files {
		if at, ok := writtenAt(file); ok && at.Before(before) {
			errs = append(errs, os.Remove(filepath.Join(dir, file.Name())))
		}
	}
	return errors.Join(errs...)
}

// writtenAt is when file was written: for an entry, the time in its name. It is false for a file that Write doesn't make.
func writtenAt(file fs.DirEntry) (time.Time, bool) {
	if strings.HasPrefix(file.Name(), tmpPrefix) && strings.HasSuffix(file.Name(), tmpSuffix) {
		info, err := file.Info()
		if err != nil {
			return time.Time{}, false // the Write that made it has ended
		}
		return info.ModTime(), true
	}
	name, isJSON := strings.CutSuffix(file.Name(), ".json")
	digits, _, hasDash := strings.Cut(name, "-")
	nanoseconds, err := strconv.ParseInt(digits, 10, 64)
	return time.Unix(0, nanoseconds), isJSON && hasDash && err == nil
}
