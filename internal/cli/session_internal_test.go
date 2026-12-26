package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/api"
)

func TestPrintableDropsControlAndFormatCharactersButKeepsJoiners(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Colette", "Colette"},
		{"Café ✓", "Café ✓"},
		{"Co\x1b[31mlette", "Co[31mlette"},
		{"Co\x1b]0;title\alette", "Co]0;titlelette"},
		{"tab\tnew\nline\rdel\x7f", "tabnewlinedel"},
		{"‮evil", "evil"},
		{"zero​width", "zerowidth"},
		{"c1\u009bcontrol", "c1control"},
		{"\U0001F469\u200d\U0001F4BB", "\U0001F469\u200d\U0001F4BB"}, // one emoji of two
		{"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645"}, // a Persian word
	} {
		if got := printable(c.in); got != c.want {
			t.Errorf("printable(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFailAPIPrintsNoControlCharacters(t *testing.T) {
	var errb strings.Builder
	s := &session{env: Env{Stderr: &errb}, baseURL: "https://colette.usecadre.app"}

	if code := s.failAPI(errors.New("bad \x1b[2Janswer")); code != 1 {
		t.Errorf("code = %d", code)
	}
	if want := "Could not complete the request to https://colette.usecadre.app: bad [2Janswer\n"; errb.String() != want {
		t.Errorf("stderr = %q, want %q", errb.String(), want)
	}

	errb.Reset()
	invalid := &api.ValidationError{Errors: []api.FieldError{{Path: "na\x1b[2Jme", Message: "is \u202ewrong"}}}
	if code := s.failAPI(invalid); code != 1 {
		t.Errorf("validation: code = %d", code)
	}
	if want := "na[2Jme: is wrong\n"; errb.String() != want {
		t.Errorf("validation: stderr = %q, want %q", errb.String(), want)
	}
}

func TestStdoutIsATerminalOnlyWhenItIsACharacterDevice(t *testing.T) {
	device, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0) // a character device, as a terminal is
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	closed, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()

	for _, c := range []struct {
		name   string
		stdout io.Writer
		want   bool
	}{
		{"a character device", device, true},
		{"a file", file, false},
		{"a closed file", closed, false},
		{"not a file", &strings.Builder{}, false},
	} {
		if got := (Env{Stdout: c.stdout}).stdoutIsTerminal(); got != c.want {
			t.Errorf("%s: stdoutIsTerminal() = %v, want %v", c.name, got, c.want)
		}
	}
}

// An error can hold what a git host said, over several lines.
func TestFailPrintsNoControlCharactersButKeepsLines(t *testing.T) {
	var errb strings.Builder

	if code := fail(Env{Stderr: &errb}, errors.New("Could not fetch origin: no \x1b[2Jac\u202ecess\r\n\tfatal")); code != 1 {
		t.Errorf("code = %d", code)
	}
	if want := "Could not fetch origin: no [2Jaccess\n\tfatal\n"; errb.String() != want {
		t.Errorf("stderr = %q, want %q", errb.String(), want)
	}
}
