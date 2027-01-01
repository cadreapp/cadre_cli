// Trial only: remove with increment 2.

package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cadreapp/cadre_cli/internal/hook"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// transcriptLoad is a skill that a Claude Code transcript says loaded.
type transcriptLoad struct {
	at           time.Time
	name         string
	conversation string
	call         string // empty when a person typed the skill's name
}

// missedLoads are the loads on the branch that Claude Code's transcripts hold and no entry does, the oldest first. A
// skill that isn't recorded on purpose, a personal or built-in one, isn't missed.
func missedLoads(ctx context.Context, finder hook.Finder, claudeDir, branch string, entries []outbox.Entry) ([]transcriptLoad, error) {
	main, err := finder.Checkout.Main(ctx)
	if err != nil {
		return nil, err
	}
	created, err := finder.Checkout.BranchCreated(ctx, branch)
	if err != nil {
		return nil, err
	}
	transcripts, err := transcriptsOf(claudeDir, []string{main, finder.Checkout.Dir}, created)
	if err != nil {
		return nil, err
	}
	reader := transcriptReader{branch: branch, folders: []string{main, finder.Checkout.Dir}, succeeded: map[string]bool{}}
	for _, transcript := range transcripts {
		if err := reader.read(transcript); err != nil {
			return nil, err
		}
	}

	shared := map[string]bool{}
	var missed []transcriptLoad
	for _, load := range reader.loads {
		if load.call != "" && !reader.succeeded[load.call] || slices.ContainsFunc(entries, load.isEntry) || slices.ContainsFunc(missed, load.isSame) {
			continue
		}
		if _, known := shared[load.name]; !known {
			_, shared[load.name] = finder.Find(ctx, load.name)
		}
		if shared[load.name] {
			missed = append(missed, load)
		}
	}
	slices.SortStableFunc(missed, func(a, b transcriptLoad) int { return a.at.Compare(b.at) })
	return missed, nil
}

// isEntry is whether e is the load. A typed skill has no id, so there the conversation and the name tell.
func (l transcriptLoad) isEntry(e outbox.Entry) bool {
	if l.call != "" {
		return e.Call == l.call
	}
	return e.Typed && e.Conversation == l.conversation && e.Skill.Name == l.name
}

// isSame is whether other is the same call: a session that is resumed or forked copies the calls before it.
func (l transcriptLoad) isSame(other transcriptLoad) bool {
	return l.call == other.call && l.name == other.name && (l.call != "" || l.conversation == other.conversation)
}

func missedText(missed []transcriptLoad) string {
	if len(missed) == 0 {
		return "The hooks missed nothing.\n"
	}
	var b strings.Builder
	b.WriteString("The hooks missed:\n")
	for _, load := range missed {
		fmt.Fprintf(&b, "  %s  %s\n", clock(load.at), printable(load.name))
	}
	return b.String()
}

// notInProjectName is every character that Claude Code turns to a dash in the name of a project's folder.
var notInProjectName = regexp.MustCompile(`[^a-zA-Z0-9]`)

// transcriptsOf are the transcripts of the sessions in folders, or in a folder under them, that changed since the time
// since. Claude Code keeps gigabytes of them, so the others aren't opened.
func transcriptsOf(claudeDir string, folders []string, since time.Time) ([]string, error) {
	projects := filepath.Join(claudeDir, "projects")
	entries, err := os.ReadDir(projects)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var transcripts []string
	for _, entry := range entries {
		if !slices.ContainsFunc(folders, func(folder string) bool {
			return strings.HasPrefix(entry.Name(), notInProjectName.ReplaceAllString(folder, "-"))
		}) {
			continue
		}
		err := filepath.WalkDir(filepath.Join(projects, entry.Name()), func(path string, file fs.DirEntry, err error) error {
			if err != nil || file.IsDir() || filepath.Ext(path) != ".jsonl" {
				return err
			}
			info, err := file.Info()
			if err == nil && !info.ModTime().Before(since) {
				transcripts = append(transcripts, path)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return transcripts, nil
}

// transcriptReader gathers the loads of the sessions on branch, in one of folders.
type transcriptReader struct {
	branch    string
	folders   []string
	loads     []transcriptLoad
	succeeded map[string]bool // the calls whose result is no error
}

// transcriptLine is one line of a transcript.
type transcriptLine struct {
	Conversation string    `json:"sessionId"`
	Dir          string    `json:"cwd"`
	Branch       string    `json:"gitBranch"`
	At           time.Time `json:"timestamp"`
	Message      struct {
		Content json.RawMessage `json:"content"` // a text, or a list of blocks
	} `json:"message"`
}

// typedCommand is how a transcript holds a command a person typed, a skill's name included.
var typedCommand = regexp.MustCompile(`<command-name>/?([^<]+)</command-name>`)

func (r *transcriptReader) read(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	lines := bufio.NewReaderSize(file, 1<<20)
	for {
		// A line can hold a whole file, so it has no limit.
		line, err := lines.ReadBytes('\n')
		if bytes.Contains(line, []byte(r.branch)) {
			r.take(line)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// take keeps what line says of a load. A line that can't be read, such as one still being written, says nothing.
func (r *transcriptReader) take(text []byte) {
	var line transcriptLine
	if json.Unmarshal(text, &line) != nil || line.Branch != r.branch || !slices.ContainsFunc(r.folders, func(folder string) bool {
		return line.Dir == folder || strings.HasPrefix(line.Dir, folder+string(filepath.Separator))
	}) {
		return
	}
	var typed string
	if json.Unmarshal(line.Message.Content, &typed) == nil {
		if command := typedCommand.FindStringSubmatch(typed); command != nil {
			r.loads = append(r.loads, transcriptLoad{at: line.At, name: command[1], conversation: line.Conversation})
		}
		return
	}
	var blocks []struct {
		Type  string `json:"type"`
		ID    string `json:"id"`
		Name  string `json:"name"`
		Input struct {
			Skill string `json:"skill"`
		} `json:"input"`
		ResultOf string `json:"tool_use_id"`
		IsError  bool   `json:"is_error"`
	}
	_ = json.Unmarshal(line.Message.Content, &blocks) // what isn't a list of blocks holds no call
	for _, block := range blocks {
		switch {
		case block.Type == "tool_use" && block.Name == "Skill":
			r.loads = append(r.loads, transcriptLoad{at: line.At, name: block.Input.Skill, conversation: line.Conversation, call: block.ID})
		case block.Type == "tool_result" && !block.IsError:
			r.succeeded[block.ResultOf] = true
		}
	}
}
