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
	OpSelectRange
	OpDeleteBlock
	OpPasteBlock
)

// EditOp represents a single atomic step in the real-time replay timeline.
type EditOp struct {
	CommitIdx    int
	File         string
	Author       string
	Color        string
	Kind         EditOpKind
	Line         int      // 1-based line number (end line for OpSelectRange)
	Col          int      // 0-based rune column (end col for OpSelectRange)
	SelStartLine int      // 1-based selection anchor line for OpSelectRange
	SelStartCol  int      // 0-based selection anchor col for OpSelectRange
	Text         string   // inserted text for OpInsert, or deleted preview for OpDelete
	Lines        []string // multi-line block for OpPasteBlock
	DeleteCount  int      // number of lines to delete for OpDelete / OpDeleteBlock
	IsNewLine    bool     // whether OpInsert inserts a brand new line at Line
	ActionLabel  string   // human-friendly label for cursor badge (e.g. "⌘V paste")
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
	cursor := 0

	for _, h := range hunks {
		expectedIdx := h.OldStart - 1
		if h.OldStart == 0 {
			expectedIdx = 0
		}
		idx := locateHunk(buf, expectedIdx, cursor, h, false)
		if idx < cursor {
			idx = cursor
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

		deletedSet := make(map[string]bool)

		for li := 0; li < len(h.Lines); {
			dl := h.Lines[li]
			switch dl.Kind {
			case LineContext:
				if idx < len(buf) {
					idx++
				} else {
					buf = append(buf, dl.Text)
					ops = append(ops, EditOp{
						CommitIdx: commitIdx,
						File:      file,
						Author:    author,
						Color:     color,
						Kind:      OpInsert,
						Line:      idx + 1,
						Col:       0,
						Text:      dl.Text,
						IsNewLine: true,
					})
					idx++
				}
				li++

			case LineDelete:
				runEnd := li + 1
				for runEnd < len(h.Lines) && h.Lines[runEnd].Kind == LineDelete {
					runEnd++
				}
				if idx < 0 {
					idx = 0
				}
				if idx > len(buf) {
					idx = len(buf)
				}
				runCount := runEnd - li
				if idx+runCount > len(buf) {
					runCount = len(buf) - idx
				}
				if runCount <= 0 {
					li = runEnd
					continue
				}

				for k := 0; k < runCount; k++ {
					t := strings.TrimSpace(buf[idx+k])
					if t != "" {
						deletedSet[t] = true
					}
				}

				if runCount >= 3 || (len(ops) > 400 && runCount >= 1) {
					startLine := idx + 1
					endLine := idx + runCount
					ops = append(ops, EditOp{
						CommitIdx: commitIdx,
						File:      file,
						Author:    author,
						Color:     color,
						Kind:      OpMoveCursor,
						Line:      startLine,
						Col:       0,
					})
					// Animate dragging selection across the block in up to 5 progressive frames.
					steps := runCount
					if steps > 5 {
						steps = 5
					}
					for s := 1; s <= steps; s++ {
						curEnd := startLine + ((endLine - startLine) * s / steps)
						endCol := 0
						if curEnd-1 >= 0 && curEnd-1 < len(buf) {
							endCol = utf8.RuneCountInString(buf[curEnd-1])
						}
						ops = append(ops, EditOp{
							CommitIdx:    commitIdx,
							File:         file,
							Author:       author,
							Color:        color,
							Kind:         OpSelectRange,
							SelStartLine: startLine,
							SelStartCol:  0,
							Line:         curEnd,
							Col:          endCol,
							ActionLabel:  fmt.Sprintf("selecting %dL", curEnd-startLine+1),
						})
					}
					lastCol := 0
					if endLine-1 >= 0 && endLine-1 < len(buf) {
						lastCol = utf8.RuneCountInString(buf[endLine-1])
					}
					ops = append(ops,
						EditOp{
							CommitIdx:    commitIdx,
							File:         file,
							Author:       author,
							Color:        color,
							Kind:         OpSelectRange,
							SelStartLine: startLine,
							SelStartCol:  0,
							Line:         endLine,
							Col:          lastCol,
							ActionLabel:  fmt.Sprintf("deleting %dL", runCount),
						},
						EditOp{
							CommitIdx:   commitIdx,
							File:        file,
							Author:      author,
							Color:       color,
							Kind:        OpDeleteBlock,
							Line:        startLine,
							Col:         0,
							DeleteCount: runCount,
							ActionLabel: fmt.Sprintf("deleted %dL", runCount),
						},
					)
					buf = append(buf[:idx], buf[idx+runCount:]...)
				} else {
					for k := 0; k < runCount; k++ {
						lineNum := idx + 1
						delText := buf[idx]
						ops = append(ops,
							EditOp{
								CommitIdx: commitIdx,
								File:      file,
								Author:    author,
								Color:     color,
								Kind:      OpMoveCursor,
								Line:      lineNum,
								Col:       utf8.RuneCountInString(delText),
							},
							EditOp{
								CommitIdx:   commitIdx,
								File:        file,
								Author:      author,
								Color:       color,
								Kind:        OpDelete,
								Line:        lineNum,
								Col:         0,
								Text:        delText,
								DeleteCount: 1,
							},
						)
						buf = append(buf[:idx], buf[idx+1:]...)
					}
				}
				li = runEnd

			case LineAdd:
				runEnd := li + 1
				for runEnd < len(h.Lines) && h.Lines[runEnd].Kind == LineAdd {
					runEnd++
				}
				if idx < 0 {
					idx = 0
				}
				if idx > len(buf) {
					idx = len(buf)
				}
				runCount := runEnd - li
				if runCount >= 5 || len(ops) > 400 {
					blockLines := make([]string, runCount)
					similar := 0
					for k := 0; k < runCount; k++ {
						txt := h.Lines[li+k].Text
						blockLines[k] = txt
						if deletedSet[strings.TrimSpace(txt)] {
							similar++
						}
					}
					pasteLabel := "⌘V paste"
					if similar >= 2 {
						pasteLabel = "⌘V moved block"
					}
					startLine := idx + 1
					endLine := idx + runCount
					endCol := utf8.RuneCountInString(blockLines[runCount-1])

					ops = append(ops,
						EditOp{
							CommitIdx:   commitIdx,
							File:        file,
							Author:      author,
							Color:       color,
							Kind:        OpMoveCursor,
							Line:        startLine,
							Col:         0,
							ActionLabel: "pasting",
						},
						EditOp{
							CommitIdx:   commitIdx,
							File:        file,
							Author:      author,
							Color:       color,
							Kind:        OpPasteBlock,
							Line:        startLine,
							Col:         endCol,
							Lines:       blockLines,
							ActionLabel: pasteLabel,
						},
						EditOp{
							CommitIdx:    commitIdx,
							File:         file,
							Author:       author,
							Color:        color,
							Kind:         OpSelectRange,
							SelStartLine: startLine,
							SelStartCol:  0,
							Line:         endLine,
							Col:          endCol,
							ActionLabel:  pasteLabel,
						},
						EditOp{
							CommitIdx: commitIdx,
							File:      file,
							Author:    author,
							Color:     color,
							Kind:      OpMoveCursor,
							Line:      endLine,
							Col:       endCol,
						},
					)

					grown := make([]string, len(buf)+runCount)
					copy(grown, buf[:idx])
					copy(grown[idx:], blockLines)
					copy(grown[idx+runCount:], buf[idx:])
					buf = grown
					idx += runCount
				} else {
					for k := 0; k < runCount; k++ {
						txt := h.Lines[li+k].Text
						lineNum := idx + 1
						runes := []rune(txt)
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
						buf[idx] = txt
						idx++
					}
				}
				li = runEnd
			}
		}
		cursor = idx
	}

	return ops
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
