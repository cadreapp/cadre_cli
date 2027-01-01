package outbox_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/outbox"
)

var noon = time.Date(2026, 12, 29, 12, 0, 0, 123456789, time.UTC)

// seen is a load of a plugin's skill at the time at, with every field a load can have.
func seen(at time.Time) outbox.Entry {
	late := true
	return outbox.Entry{
		Kind: outbox.Seen, At: at,
		Organization: "colette", Project: "wish-reminders", Milestone: 3, Repo: "api", Branch: "wish-reminders-3", Agent: "claude",
		Skill: outbox.Skill{
			Name: "cadre:cadre", Marketplace: "cadre", Version: "0.53.2", Fingerprint: "f00d",
			Repository: "https://github.com/cadreapp/cadre_marketplace", Folder: "plugins/cadre/skills/cadre", Commit: "0e1044a",
		},
		Subagent: true, CodeBefore: &late, AfterReview: true, Conversation: "session-1", Call: "toolu_1",
	}
}

func reviewed(at time.Time) outbox.Entry {
	return outbox.Entry{
		Kind: outbox.Reviewed, At: at, Organization: "colette", Project: "wish-reminders", Milestone: 3,
		Skill: outbox.Skill{Name: "ash-framework"}, Verdict: outbox.Broken, Files: 6,
		Rules: []outbox.Rule{{Rule: "#21", About: "Return the result of a call that can fail"}},
	}
}

func mustWrite(t *testing.T, dir string, e outbox.Entry) {
	t.Helper()
	if err := outbox.Write(dir, e); err != nil {
		t.Fatalf("Write: %v", err)
	}
}

func mustRead(t *testing.T, dir string) ([]outbox.Entry, int) {
	t.Helper()
	entries, skipped, err := outbox.Read(context.Background(), dir)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return entries, skipped
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	return names
}

func TestDirIsBesideTheConfig(t *testing.T) {
	getenv := func(k string) string { return map[string]string{"CADRE_CONFIG_DIR": "/tmp/cadre-dev"}[k] }
	if dir, err := outbox.Dir(getenv); err != nil || dir != filepath.Join("/tmp/cadre-dev", "skills") {
		t.Errorf("Dir = %q, %v", dir, err)
	}
	if dir, err := outbox.Dir(func(string) string { return "" }); err == nil {
		t.Errorf("with no home: Dir = %q with no error", dir)
	}
}

func TestEntriesReadBackOldestFirst(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cadre", "skills")
	first, second := reviewed(noon), seen(noon.Add(time.Nanosecond))
	mustWrite(t, dir, second)
	mustWrite(t, dir, first)

	got, skipped := mustRead(t, dir)

	first.Format, second.Format = 1, 1
	if want := []outbox.Entry{first, second}; !reflect.DeepEqual(got, want) || skipped != 0 {
		t.Errorf("Read = %+v, %d skipped\nwant %+v", got, skipped, want)
	}
}

func TestOnlyThePersonCanReadTheFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills")
	mustWrite(t, dir, seen(noon))

	files := names(t, dir)
	if len(files) != 1 {
		t.Fatalf("files = %q, want one and no temporary file", files)
	}
	for path, want := range map[string]fs.FileMode{dir: 0o700, filepath.Join(dir, files[0]): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s is %o, want %o", path, got, want)
		}
	}
}

func TestLoadsInTheSameInstantAreAllKept(t *testing.T) {
	const loads = 50
	dir := filepath.Join(t.TempDir(), "skills")
	errs := make([]error, loads)
	var wg sync.WaitGroup
	for i := range loads {
		wg.Go(func() {
			e := seen(noon)
			e.Call = strconv.Itoa(i)
			errs[i] = outbox.Write(dir, e)
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}

	got, skipped := mustRead(t, dir)
	calls := map[string]bool{}
	for _, e := range got {
		calls[e.Call] = true
	}
	if len(got) != loads || len(calls) != loads || skipped != 0 {
		t.Errorf("%d entries of %d calls, %d skipped, want %d", len(got), len(calls), skipped, loads)
	}
}

func TestReadSkipsWhatItCannotRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills")
	mustWrite(t, dir, seen(noon))
	whole, err := os.ReadFile(filepath.Join(dir, names(t, dir)[0]))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"1798545600000000001-cut.json":   string(whole[:len(whole)/2]),
		"1798545600000000002-newer.json": `{"format":2,"kind":"seen"}`,
		"1798545600000000004-other.json": `{"format":1,"kind":5}`,
		"notes.txt":                      "not an entry",
		".skill-1.tmp":                   "half a write",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "1798545600000000003-folder.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	got, skipped := mustRead(t, dir)

	if len(got) != 1 || skipped != 4 {
		t.Errorf("%d entries, %d skipped, want 1 and 4: the cut-off file, the newer one, the one with a number as its kind and the folder", len(got), skipped)
	}
}

func TestReadConversation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills")
	first, other, second := seen(noon), seen(noon), seen(noon.Add(time.Second))
	other.Conversation, second.Milestone = "session-2", 4
	for _, e := range []outbox.Entry{second, other, first} {
		mustWrite(t, dir, e)
	}
	if err := os.WriteFile(filepath.Join(dir, "1-mine.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	got, skipped, err := outbox.ReadConversation(context.Background(), dir, "session-1")

	first.Format, second.Format = 1, 1
	if want := []outbox.Entry{first, second}; err != nil || skipped != 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("ReadConversation = %+v, %d skipped, %v\nwant %+v", got, skipped, err, want)
	}
}

func TestReadWithoutAFolder(t *testing.T) {
	if got, skipped := mustRead(t, filepath.Join(t.TempDir(), "skills")); len(got) != 0 || skipped != 0 {
		t.Errorf("Read = %v, %d skipped, want nothing", got, skipped)
	}
}

func TestWriteInAFolderThatTakesNoFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes everywhere")
	}
	dir := filepath.Join(t.TempDir(), "skills")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := outbox.Write(dir, seen(noon)); err == nil {
		t.Error("Write gave no error")
	}
}

func TestReadStopsWhenTimeIsUp(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills")
	mustWrite(t, dir, seen(noon))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, _, err := outbox.Read(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Errorf("Read = %v, %v, want the context's error", got, err)
	}
}

func TestAFolderThatIsAFileIsAnError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "skills")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := outbox.Write(file, seen(noon)); err == nil {
		t.Error("Write gave no error")
	}
	if _, _, err := outbox.Read(context.Background(), file); err == nil {
		t.Error("Read gave no error")
	}
	if err := outbox.Prune(file, noon); err == nil {
		t.Error("Prune gave no error")
	}
}

func TestPruneRemovesWhatAStoppedWriteLeft(t *testing.T) {
	dir := t.TempDir()
	for name, at := range map[string]time.Time{".skill-1.tmp": noon.Add(-time.Second), ".skill-2.tmp": noon.Add(time.Second), ".mine.tmp": noon.Add(-time.Hour)} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := outbox.Prune(dir, noon); err != nil {
		t.Fatal(err)
	}
	if got := names(t, dir); !reflect.DeepEqual(got, []string{".mine.tmp", ".skill-2.tmp"}) {
		t.Errorf("files = %q, want the old one gone", got)
	}
}

func TestPrune(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills")
	if err := outbox.Prune(dir, noon); err != nil {
		t.Errorf("without a folder: %v", err)
	}
	mustWrite(t, dir, seen(noon.Add(-time.Second)))
	mustWrite(t, dir, seen(noon))
	mustWrite(t, dir, seen(noon.Add(time.Second)))
	for _, name := range []string{"notes.txt", "1-mine.txt", "old-notes.json", "2026.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := outbox.Prune(dir, noon); err != nil {
		t.Fatal(err)
	}

	got, _ := mustRead(t, dir)
	if len(got) != 2 || !got[0].At.Equal(noon) {
		t.Errorf("kept %d entries, the first at %v, want the two from noon on", len(got), got)
	}
	if files := names(t, dir); len(files) != 6 {
		t.Errorf("files = %q, want the person's own four kept", files)
	}
}
