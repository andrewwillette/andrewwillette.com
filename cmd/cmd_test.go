package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func notInteractive(t *testing.T) {
	old := interactive
	interactive = func() bool { return false }
	t.Cleanup(func() { interactive = old })
}

func TestResolveKeys(t *testing.T) {
	notInteractive(t)
	entries := []entry{{"a/1.json", "Same"}, {"a/2.json", "Same"}}
	got, err := resolveKeys([]string{"a/2.json\tSame"}, entries)
	if err != nil || len(got) != 1 || got[0].key != "a/2.json" {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, args := range [][]string{{"Same"}, {""}, {"a/1.json", "nope"}, nil} {
		if got, err := resolveKeys(args, entries); err == nil {
			t.Errorf("resolveKeys(%q) = %v, want error", args, got)
		}
	}
}

func TestConfirmWithoutTerminal(t *testing.T) {
	notInteractive(t)
	if err := confirm("Delete?", false); err == nil || errors.Is(err, errCancelled) {
		t.Errorf("want a refusal, got %v", err)
	}
	if err := confirm("Delete?", true); err != nil {
		t.Error(err)
	}
}

func TestCheckUploadInputs(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	wav, dup, txt := write("a.wav"), write("sub/a.wav"), write("a.txt")
	if err := checkUploadInputs([]string{wav}, dir); err != nil {
		t.Error(err)
	}
	bad := map[string]error{
		"missing file":       checkUploadInputs([]string{filepath.Join(dir, "no.wav")}, ""),
		"wrong type":         checkUploadInputs([]string{txt}, ""),
		"same key":           checkUploadInputs([]string{wav, dup}, ""),
		"missing result dir": checkUploadInputs([]string{wav}, filepath.Join(dir, "no")),
		"result dir is file": checkUploadInputs([]string{wav}, txt),
	}
	for name, err := range bad {
		if err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestLoadChordChartsReportsUnformatted(t *testing.T) {
	raw := "Title: T\nArtist: A\nKey: D\n---\n|1|4|\n"
	_, problems := loadChordCharts([]chordFile{{"t.chord", "t.chord", raw}})
	if len(problems) == 0 {
		t.Error("want a formatting problem")
	}
}
