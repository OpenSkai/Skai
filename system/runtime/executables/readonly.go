package executables

import (
	"fmt"
	"golang.org/x/sys/unix"
	"net/http"
	"regexp"
	"strings"
)

// Text operations consume a bounded snapshot of the descriptor. Arguments
// are data, never shell flags or a second filename.
func project(op, data, pattern string) (string, error) {
	switch op {
	case "head", "tail":
		lines := strings.SplitAfter(data, "\n")
		if lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		if op == "head" {
			lines = lines[:min(10, len(lines))]
		} else {
			lines = lines[max(0, len(lines)-10):]
		}
		return strings.Join(lines, ""), nil
	case "grep":
		re, err := regexp.Compile(pattern)
		if err != nil {
			return "", err
		}
		var out strings.Builder
		for line := range strings.SplitAfterSeq(data, "\n") {
			if line != "" && re.MatchString(strings.TrimSuffix(line, "\n")) {
				out.WriteString(line)
			}
		}
		return out.String(), nil
	case "wc":
		return fmt.Sprintf("%d %d %d\n", strings.Count(data, "\n"), len(strings.Fields(data)), len(data)), nil
	case "file":
		return http.DetectContentType([]byte(data)), nil
	}
	return data, nil
}
func metadata(dir int, name, op string) (string, error) {
	f, err := open(dir, name, unix.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	if op == "du" {
		if !st.Mode().IsRegular() {
			return "", fmt.Errorf("du requires a regular file descriptor")
		}
		return fmt.Sprint(st.Size()), nil
	}
	return fmt.Sprintf("%s %d %s", st.Mode(), st.Size(), st.ModTime().UTC()), nil
}
