// Package tutorial reads a guide as the steps a reader takes, so that a test
// can take them too.
package tutorial

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// Step is a command to run, or a file to write.
type Step struct {
	// Line is where the step is in the guide.
	Line    int
	Command string
	// File is below the application's root, and may hold a *.
	File    string
	Content string
}

var (
	command = regexp.MustCompile(`^(laravel|go|cd) [^;&|<>$` + "`" + `]*$`)
	named   = regexp.MustCompile(`^// (\S+\.go)$`)
)

// Read takes the steps of a guide: each line of an sh block, and each go block
// that starts with a comment naming its file. Other blocks are only shown.
func Read(markdown string) ([]Step, error) {
	var (
		steps []Step
		kind  string
		block []string
		start int
		open  bool
	)
	for i, line := range strings.Split(markdown, "\n") {
		fence, fenced := strings.CutPrefix(line, "```")
		switch {
		case !open && fenced:
			open, kind, block, start = true, fence, nil, i+1
		case open && line == "```":
			open = false
			taken, err := take(kind, block, start)
			if err != nil {
				return nil, err
			}
			steps = append(steps, taken...)
		case open:
			block = append(block, line)
		}
	}
	if open {
		return nil, fmt.Errorf("line %d: the block is never closed", start)
	}

	return steps, nil
}

// take reads a block that starts on the given line.
func take(kind string, block []string, start int) ([]Step, error) {
	var steps []Step
	switch kind {
	case "sh":
		for i, line := range block {
			switch {
			case line == "" || strings.HasPrefix(line, "#"):
			case command.MatchString(line):
				steps = append(steps, Step{Line: start + i + 1, Command: line})
			default:
				return nil, fmt.Errorf("line %d: only one laravel, go or cd command to a line: %s", start+i+1, line)
			}
		}
	case "go":
		if len(block) == 0 {
			break
		}
		if name := named.FindStringSubmatch(block[0]); name != nil {
			if !filepath.IsLocal(name[1]) {
				return nil, fmt.Errorf("line %d: %s leaves the application", start+1, name[1])
			}
			steps = append(steps, Step{Line: start + 1, File: name[1], Content: strings.Join(block, "\n") + "\n"})
		}
	}

	return steps, nil
}

// Resolve is where a step's file goes below dir. A * stands for the one file
// that is already there.
func Resolve(dir, file string) (string, error) {
	path := filepath.Join(dir, file)
	if !strings.Contains(file, "*") {
		return path, nil
	}
	matches, err := filepath.Glob(path)
	if err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("%s matches %d files, not one", file, len(matches))
	}

	return matches[0], nil
}
