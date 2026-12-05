package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/andrewwillette/gofzf"
	"github.com/mattn/go-isatty"
)

var errCancelled = errors.New("cancelled")

// stdin is shared so that consecutive prompts don't lose buffered input.
var stdin = bufio.NewReader(os.Stdin)

// interactive reports whether there is a person to ask. Tests replace it.
var interactive = func() bool { return isatty.IsTerminal(os.Stdin.Fd()) }

// entry is one listable thing: a unique key plus a name for people.
type entry struct{ key, name string }

// line renders the entry the way list commands print it.
func (e entry) line() string { return e.key + "\t" + e.name }

// keyOf extracts the key from a line printed by a list command. A bare key is
// returned as is.
func keyOf(line string) string {
	key, _, _ := strings.Cut(line, "\t")
	return strings.TrimSpace(key)
}

func printEntries(w io.Writer, entries []entry) error {
	for _, e := range entries {
		if _, err := fmt.Fprintln(w, e.line()); err != nil {
			return err
		}
	}
	return nil
}

// pickLine lets the user choose one of lines with fzf.
func pickLine(lines []string) (string, error) {
	if !interactive() {
		return "", errors.New("nothing to act on: pass it as an argument (stdin is not a terminal)")
	}
	selected, err := gofzf.Select(lines)
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == 1 || exit.ExitCode() == 130) {
		return "", errCancelled
	}
	if err != nil {
		return "", fmt.Errorf("fzf: %w", err)
	}
	if selected == "" {
		return "", errCancelled
	}
	return selected, nil
}

// resolveKeys checks that every argument names an existing entry, or picks one
// with fzf when there are no arguments. Nothing is acted on unless all match.
func resolveKeys(args []string, entries []entry) ([]entry, error) {
	byKey := make(map[string]entry, len(entries))
	lines := make([]string, len(entries))
	for i, e := range entries {
		byKey[e.key] = e
		lines[i] = e.line()
	}
	if len(args) == 0 {
		picked, err := pickLine(lines)
		if err != nil {
			return nil, err
		}
		args = []string{picked}
	}
	var out []entry
	for _, a := range args {
		e, ok := byKey[keyOf(a)]
		if !ok {
			return nil, fmt.Errorf("no such key: %q", keyOf(a))
		}
		out = append(out, e)
	}
	return out, nil
}

// confirm asks a yes/no question. With yes it doesn't ask; without a terminal
// it refuses rather than guessing.
func confirm(question string, yes bool) error {
	if yes {
		return nil
	}
	if !interactive() {
		return fmt.Errorf("%s: refusing without --yes (stdin is not a terminal)", question)
	}
	answer, err := prompt(question + " [y/N] ")
	if err != nil {
		return err
	}
	if strings.ToLower(strings.TrimSpace(answer)) != "y" {
		return errCancelled
	}
	return nil
}

// prompt asks on stderr, keeping stdout for data.
func prompt(label string) (string, error) {
	fmt.Fprint(os.Stderr, label)
	s, err := stdin.ReadString('\n')
	return strings.TrimSpace(s), err
}

// promptMissing returns value, or asks for it when the flag wasn't given and
// someone is there to answer. Otherwise it returns value as is.
func promptMissing(value string, given bool, label string) (string, error) {
	if given || !interactive() {
		return strings.TrimSpace(value), nil
	}
	return prompt(label)
}
