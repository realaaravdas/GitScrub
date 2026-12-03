package diff

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// LineKind classifies a line inside a unified diff hunk.
type LineKind uint8

const (
	LineContext LineKind = iota
	LineAdd
	LineDelete
)

// DiffLine is a single line inside a unified diff hunk.
type DiffLine struct {
	Kind LineKind
	Text string
}

// Hunk represents a parsed @@ ... @@ section of a unified diff.
type Hunk struct {
	OldStart int
	OldCount int
	NewStart int
	NewCount int
	Header   string
	Lines    []DiffLine
}

// EditOpKind identifies a simulated real-time cursor edit action.
type EditOpKind uint8

const (
	OpSwitchFile EditOpKind = iota
	OpMoveCursor
	OpInsert
	OpDelete
)

// EditOp represents a single atomic step in the real-time replay timeline.
type EditOp struct {
	CommitIdx   int
	File        string
	Author      string
	Color       string
	Kind        EditOpKind
	Line        int    // 1-based line number in the buffer
	Col         int    // 0-based rune column on the line
	Text        string // inserted text for OpInsert, or deleted preview for OpDelete
	DeleteCount int    // number of lines or runes to delete
	IsNewLine   bool   // whether OpInsert inserts a brand new line at Line
}

// ParseUnifiedDiff parses a git unified diff patch into structured hunks.
func ParseUnifiedDiff(patch string) ([]Hunk, error) {
	if strings.TrimSpace(patch) == "" {
		return nil, nil
	}

	rawLines := strings.Split(strings.ReplaceAll(patch, "\r\n", "\n"), "\n")
	var hunks []Hunk
	var current *Hunk

	for _, raw := range rawLines {
		if strings.HasPrefix(raw, "@@") {
			h, err := parseHunkHeader(raw)
			if err != nil {
				return nil, err
			}
			hunks = append(hunks, h)
			current = &hunks[len(hunks)-1]
			continue
		}
		if current == nil {
			// Skip git metadata headers (diff --git, index, ---, +++) if present.
			continue
		}
		if raw == `\ No newline at end of file` {
			continue
		}
		if raw == "" {
			// Trailing empty string after final newline or blank context line without leading space.
			continue
		}

		prefix := raw[0]
		body := raw[1:]
		switch prefix {
		case ' ':
			current.Lines = append(current.Lines, DiffLine{Kind: LineContext, Text: body})
		case '+':
			current.Lines = append(current.Lines, DiffLine{Kind: LineAdd, Text: body})
		case '-':
			current.Lines = append(current.Lines, DiffLine{Kind: LineDelete, Text: body})
		}
	}

	return hunks, nil
}

func parseHunkHeader(line string) (Hunk, error) {
	// Format: @@ -oldStart[,oldCount] +newStart[,newCount] @@ optional context
	endMarker := strings.Index(line[2:], "@@")
	if endMarker < 0 {
		return Hunk{}, fmt.Errorf("invalid hunk header: %q", line)
	}
	rangeSpec := strings.TrimSpace(line[2 : 2+endMarker])
	fields := strings.Fields(rangeSpec)
	if len(fields) < 2 {
		return Hunk{}, fmt.Errorf("invalid hunk range: %q", line)
	}

	oldStart, oldCount, err := parseRange(strings.TrimPrefix(fields[0], "-"))
	if err != nil {
		return Hunk{}, fmt.Errorf("invalid old range in %q: %w", line, err)
	}
	newStart, newCount, err := parseRange(strings.TrimPrefix(fields[1], "+"))
	if err != nil {
		return Hunk{}, fmt.Errorf("invalid new range in %q: %w", line, err)
	}

	return Hunk{
		OldStart: oldStart,
		OldCount: oldCount,
		NewStart: newStart,
		NewCount: newCount,
		Header:   line,
	}, nil
}

func parseRange(s string) (int, int, error) {
	parts := strings.SplitN(s, ",", 2)
	start, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	count := 1
	if len(parts) == 2 {
		count, err = strconv.Atoi(parts[1])
		if err != nil {
			return 0, 0, err
		}
	}
	return start, count, nil
}

// SplitLines splits file text into lines cleanly (preserving empty string as 0 lines).
func SplitLines(content string) []string {
	if content == "" {
		return nil
	}
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// JoinLines joins lines back into a normalized file string.
func JoinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// ApplyPatch applies a unified diff patch to base text and returns the resulting text.
func ApplyPatch(base string, patch string) (string, error) {
	hunks, err := ParseUnifiedDiff(patch)
	if err != nil {
		return "", err
	}
	if len(hunks) == 0 {
		return base, nil
	}

	lines := SplitLines(base)
	out := make([]string, 0, len(lines)+16)
	cursor := 0 // 0-based index in lines

	for _, h := range hunks {
		targetIdx := h.OldStart - 1
		if h.OldStart == 0 {
			targetIdx = 0
		}
		targetIdx = locateHunk(lines, targetIdx, cursor, h, false)
		if targetIdx < cursor {
			targetIdx = cursor
		}
		if targetIdx > len(lines) {
			targetIdx = len(lines)
		}

		out = append(out, lines[cursor:targetIdx]...)
		pos := targetIdx
		for _, dl := range h.Lines {
			switch dl.Kind {
			case LineContext:
				if pos < len(lines) {
					out = append(out, lines[pos])
					pos++
				} else {
					out = append(out, dl.Text)
				}
			case LineDelete:
				if pos < len(lines) {
					pos++
				}
			case LineAdd:
				out = append(out, dl.Text)
			}
		}
		cursor = pos
	}

	if cursor < len(lines) {
		out = append(out, lines[cursor:]...)
	}
	return JoinLines(out), nil
}

// ReversePatch reverses a unified diff patch from the "after" text to reconstruct the "before" text.
func ReversePatch(after string, patch string) (string, error) {
	hunks, err := ParseUnifiedDiff(patch)
	if err != nil {
		return "", err
	}
	if len(hunks) == 0 {
		return after, nil
	}

	lines := SplitLines(after)
	out := make([]string, 0, len(lines)+16)
	cursor := 0

	for _, h := range hunks {
		targetIdx := h.NewStart - 1
		if h.NewStart == 0 {
			targetIdx = 0
		}
		targetIdx = locateHunk(lines, targetIdx, cursor, h, true)
		if targetIdx < cursor {
			targetIdx = cursor
		}
		if targetIdx > len(lines) {
			targetIdx = len(lines)
		}

		out = append(out, lines[cursor:targetIdx]...)
		pos := targetIdx
		for _, dl := range h.Lines {
			switch dl.Kind {
			case LineContext:
				if pos < len(lines) {
					out = append(out, lines[pos])
					pos++
				} else {
					out = append(out, dl.Text)
				}
			case LineAdd:
				if pos < len(lines) {
					pos++
				}
			case LineDelete:
				out = append(out, dl.Text)
			}
		}
		cursor = pos
	}

	if cursor < len(lines) {
		out = append(out, lines[cursor:]...)
	}
	return JoinLines(out), nil
}

func locateHunk(lines []string, expectedIdx, minIdx int, h Hunk, reverse bool) int {
	if len(lines) == 0 {
		return 0
	}
	// Gather expected anchor lines from the current buffer side of the hunk.
	var anchors []string
	for _, dl := range h.Lines {
		if dl.Kind == LineContext || (!reverse && dl.Kind == LineDelete) || (reverse && dl.Kind == LineAdd) {
			anchors = append(anchors, dl.Text)
			if len(anchors) >= 3 {
				break
			}
		}
	}
	if len(anchors) == 0 {
		return expectedIdx
	}

	matchesAt := func(idx int) bool {
		if idx < minIdx || idx+len(anchors) > len(lines) {
			return false
		}
		for i, a := range anchors {
			if lines[idx+i] != a {
				return false
			}
		}
		return true
	}

	if matchesAt(expectedIdx) {
		return expectedIdx
	}
	for offset := 1; offset <= 25; offset++ {
		if matchesAt(expectedIdx + offset) {
			return expectedIdx + offset
		}
		if matchesAt(expectedIdx - offset) {
			return expectedIdx - offset
		}
	}
	return expectedIdx
}

// BuildEditOps compiles a unified diff on "before" into granular simulated-cursor EditOps.
func BuildEditOps(commitIdx int, file, author, color, before, patch string) []EditOp {
	hunks, err := ParseUnifiedDiff(patch)
	if err != nil || len(hunks) == 0 {
		return nil
	}

	ops := []EditOp{
		{
			CommitIdx: commitIdx,
			File:      file,
			Author:    author,
			Color:     color,
			Kind:      OpSwitchFile,
			Line:      1,
			Col:       0,
		},
	}

	buf := SplitLines(before)
	lineShift := 0 // cumulative shift from earlier hunks in the same patch

	for _, h := range hunks {
		startLine := h.OldStart
		if startLine == 0 {
			startLine = 1
		}
		// 0-based index in the live mutable buffer
		idx := (startLine - 1) + lineShift
		if h.OldStart == 0 {
			idx = 0
		}
		if idx < 0 {
			idx = 0
		}
		if idx > len(buf) {
			idx = len(buf)
		}

		// Move cursor to the start of the hunk
		ops = append(ops, EditOp{
			CommitIdx: commitIdx,
			File:      file,
			Author:    author,
			Color:     color,
			Kind:      OpMoveCursor,
			Line:      max(1, idx+1),
			Col:       0,
		})

		for _, dl := range h.Lines {
			switch dl.Kind {
			case LineContext:
				idx++
			case LineDelete:
				if idx < len(buf) {
					lineNum := idx + 1
					ops = append(ops,
						EditOp{
							CommitIdx: commitIdx,
							File:      file,
							Author:    author,
							Color:     color,
							Kind:      OpMoveCursor,
							Line:      lineNum,
							Col:       utf8.RuneCountInString(dl.Text),
						},
						EditOp{
							CommitIdx:   commitIdx,
							File:        file,
							Author:      author,
							Color:       color,
							Kind:        OpDelete,
							Line:        lineNum,
							Col:         0,
							Text:        dl.Text,
							DeleteCount: 1,
						},
					)
					buf = append(buf[:idx], buf[idx+1:]...)
					lineShift--
				}
			case LineAdd:
				lineNum := idx + 1
				// Insert empty line first, then type text in smooth bursts
				runes := []rune(dl.Text)
				if len(runes) == 0 {
					ops = append(ops, EditOp{
						CommitIdx: commitIdx,
						File:      file,
						Author:    author,
						Color:     color,
						Kind:      OpInsert,
						Line:      lineNum,
						Col:       0,
						Text:      "",
						IsNewLine: true,
					})
				} else {
					const chunkSize = 12
					for c := 0; c < len(runes); c += chunkSize {
						end := c + chunkSize
						if end > len(runes) {
							end = len(runes)
						}
						ops = append(ops, EditOp{
							CommitIdx: commitIdx,
							File:      file,
							Author:    author,
							Color:     color,
							Kind:      OpInsert,
							Line:      lineNum,
							Col:       c,
							Text:      string(runes[c:end]),
							IsNewLine: c == 0,
						})
					}
				}
				buf = append(buf, "")
				copy(buf[idx+1:], buf[idx:])
				buf[idx] = dl.Text
				idx++
				lineShift++
			}
		}
	}

	return ops
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
