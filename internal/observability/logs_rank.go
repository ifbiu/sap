package observability

import "strings"

func isErrorLikeLogLine(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "error") ||
		strings.Contains(lower, "failed") ||
		strings.Contains(lower, "panic") ||
		strings.Contains(lower, "fatal") ||
		strings.Contains(lower, "exception")
}

// EmphasizeFailureLogs reorders recent lines to surface error context first while
// preserving a chronological tail window for debugging.
func EmphasizeFailureLogs(lines []LogLine, tail int) []LogLine {
	if len(lines) == 0 {
		return lines
	}
	if tail <= 0 {
		tail = 100
	}
	window := lines
	maxWindow := tail * 3
	if len(window) > maxWindow {
		window = window[len(window)-maxWindow:]
	}

	errors := make([]LogLine, 0)
	seen := make(map[string]struct{})
	add := func(l LogLine) {
		key := l.Timestamp + "\x00" + l.Line
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		errors = append(errors, l)
	}
	for _, l := range window {
		if isErrorLikeLogLine(l.Line) {
			add(l)
		}
	}

	context := window
	if len(context) > tail {
		context = context[len(context)-tail:]
	}
	out := make([]LogLine, 0, len(errors)+len(context))
	for _, l := range errors {
		out = append(out, l)
	}
	for _, l := range context {
		key := l.Timestamp + "\x00" + l.Line
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, l)
	}
	return out
}
