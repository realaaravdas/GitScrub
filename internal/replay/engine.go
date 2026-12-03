package replay

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/realaaravdas/GitScrub/internal/diff"
	"github.com/realaaravdas/GitScrub/internal/provider"
)

// Apple system accent palette for simulated author cursors.
var AuthorPalette = []string{
	"#007AFF", // System Blue
	"#AF52DE", // System Purple
	"#34C759", // System Green
	"#FF9500", // System Orange
	"#FF2D55", // System Pink
	"#30B0C7", // System Teal
}

// LineHighlightKind indicates whether a line was recently inserted or deleted.
type LineHighlightKind uint8

const (
	HighlightInsert LineHighlightKind = iota + 1
	HighlightDelete
)

// LineHighlight tracks a fading glow on an edited line.
type LineHighlight struct {
	Kind      LineHighlightKind
	Remaining float64 // seconds remaining (0..0.9)
}

// CursorState tracks a simulated live collaborator cursor with smooth spring-like visual coordinates.
type CursorState struct {
	Author     string
	Color      string
	File       string
	TargetLine int
	TargetCol  int
	VisualLine float64
	VisualCol  float64
	Action     string // "moving", "typing", "deleting", "opening"
	LastActive float64
}

// TimelineEntry represents one file edit bar in the DevTools-style waterfall and detail table.
type TimelineEntry struct {
	ID        int
	CommitIdx int
	ShortSHA  string
	Message   string
	Author    string
	Color     string
	Date      time.Time
	File      string
	Status    provider.FileStatus
	Category  provider.FileCategory
	Additions int
	Deletions int
	SizeBytes int
	StartFrac float64
	EndFrac   float64
	OpStart   int
	OpEnd     int
}

// TimedOp pairs an EditOp with its normalized timeline position.
type TimedOp struct {
	Op       diff.EditOp
	TimeFrac float64
}

// CommitRange bounds a commit inside the normalized timeline and op stream.
type CommitRange struct {
	CommitIdx int
	StartFrac float64
	EndFrac   float64
	OpStart   int
	OpEnd     int
}

// Engine drives real-time commit replay, virtual filesystem snapshots, and simulated cursors.
type Engine struct {
	Repo            *provider.Repository
	AuthorColors    map[string]string
	Entries         []TimelineEntry
	Ops             []TimedOp
	CommitRanges    []CommitRange
	CommitSnapshots []map[string]string // file -> content AFTER commit i

	// Live playback state
	Playing        bool
	Speed          float64
	FollowCursor   bool
	Progress       float64 // 0.0..1.0
	TotalDuration  float64 // base replay duration in seconds at 1x speed
	CurrentCommit  int
	SelectedEntry  int
	ActiveFile     string
	Files          map[string][]string // live line buffers during replay
	Cursors        map[string]*CursorState
	LineHighlights map[string]map[int]*LineHighlight // file -> 1-based line -> highlight
	appliedOpIdx   int
}

// NewEngine compiles a Repository's commits and diffs into a scrubbable, real-time replay Engine.
func NewEngine(repo *provider.Repository) *Engine {
	e := &Engine{
		Repo:           repo,
		AuthorColors:   make(map[string]string),
		Speed:          1.0,
		FollowCursor:   true,
		Files:          make(map[string][]string),
		Cursors:        make(map[string]*CursorState),
		LineHighlights: make(map[string]map[int]*LineHighlight),
		SelectedEntry:  -1,
		appliedOpIdx:   -1,
	}

	// Assign consistent Apple accent colors to authors.
	colorIdx := 0
	for _, c := range repo.Commits {
		name := strings.TrimSpace(c.Author)
		if name == "" {
			name = "Contributor"
		}
		if _, ok := e.AuthorColors[name]; !ok {
			e.AuthorColors[name] = AuthorPalette[colorIdx%len(AuthorPalette)]
			colorIdx++
		}
	}

	// Build commit snapshots and compile EditOps.
	working := make(map[string]string, len(repo.InitialFiles))
	for k, v := range repo.InitialFiles {
		working[k] = v
	}

	type rawEntry struct {
		entry  TimelineEntry
		ops    []diff.EditOp
		weight float64
	}
	var rawEntries []rawEntry
	totalWeight := 0.0

	e.CommitSnapshots = make([]map[string]string, len(repo.Commits))

	for cIdx, c := range repo.Commits {
		author := strings.TrimSpace(c.Author)
		if author == "" {
			author = "Contributor"
		}
		color := e.AuthorColors[author]

		for _, fc := range c.Files {
			before := working[fc.Path]
			var ops []diff.EditOp
			if fc.Patch != "" {
				ops = diff.BuildEditOps(cIdx, fc.Path, author, color, before, fc.Patch)
				if after, err := diff.ApplyPatch(before, fc.Patch); err == nil {
					if fc.Status == provider.StatusDeleted {
						delete(working, fc.Path)
					} else {
						working[fc.Path] = after
					}
				}
			} else {
				// Fallback op when a commit had no text patch (e.g. empty file or binary).
				ops = []diff.EditOp{{
					CommitIdx: cIdx,
					File:      fc.Path,
					Author:    author,
					Color:     color,
					Kind:      diff.OpSwitchFile,
					Line:      1,
					Col:       0,
				}}
			}

			weight := float64(len(ops))
			if weight < 3 {
				weight = 3
			}
			totalWeight += weight

			sizeBytes := len(working[fc.Path])
			if sizeBytes == 0 {
				sizeBytes = (fc.Additions + fc.Deletions) * 32
			}

			rawEntries = append(rawEntries, rawEntry{
				entry: TimelineEntry{
					ID:        len(rawEntries),
					CommitIdx: cIdx,
					ShortSHA:  c.ShortSHA,
					Message:   provider.FirstLine(c.Message),
					Author:    author,
					Color:     color,
					Date:      c.Date,
					File:      fc.Path,
					Status:    fc.Status,
					Category:  fc.Category,
					Additions: fc.Additions,
					Deletions: fc.Deletions,
					SizeBytes: sizeBytes,
				},
				ops:    ops,
				weight: weight,
			})
		}

		snap := make(map[string]string, len(working))
		for k, v := range working {
			snap[k] = v
		}
		e.CommitSnapshots[cIdx] = snap
	}

	if totalWeight == 0 {
		totalWeight = 1
	}

	// Assign normalized [0..1] timestamps to every entry and EditOp.
	cursorWeight := 0.0
	commitRangeMap := make(map[int]*CommitRange)

	for _, re := range rawEntries {
		startFrac := cursorWeight / totalWeight
		endFrac := (cursorWeight + re.weight) / totalWeight
		cursorWeight += re.weight

		opStart := len(e.Ops)
		nOps := len(re.ops)
		for i, op := range re.ops {
			frac := startFrac
			if nOps > 1 {
				frac = startFrac + (endFrac-startFrac)*(float64(i)/float64(nOps))
			}
			e.Ops = append(e.Ops, TimedOp{Op: op, TimeFrac: frac})
		}
		opEnd := len(e.Ops) - 1

		entry := re.entry
		entry.StartFrac = startFrac
		entry.EndFrac = endFrac
		entry.OpStart = opStart
		entry.OpEnd = opEnd
		e.Entries = append(e.Entries, entry)

		cr, ok := commitRangeMap[entry.CommitIdx]
		if !ok {
			cr = &CommitRange{
				CommitIdx: entry.CommitIdx,
				StartFrac: startFrac,
				EndFrac:   endFrac,
				OpStart:   opStart,
				OpEnd:     opEnd,
			}
			commitRangeMap[entry.CommitIdx] = cr
		} else {
			if endFrac > cr.EndFrac {
				cr.EndFrac = endFrac
			}
			if opEnd > cr.OpEnd {
				cr.OpEnd = opEnd
			}
		}
	}

	for cIdx := range repo.Commits {
		if cr, ok := commitRangeMap[cIdx]; ok {
			e.CommitRanges = append(e.CommitRanges, *cr)
		}
	}

	// Base duration scales naturally with op count (clamped between 14s and 90s at 1x).
	dur := float64(len(e.Ops)) * 0.085
	if dur < 14 {
		dur = 14
	}
	if dur > 90 {
		dur = 90
	}
	e.TotalDuration = dur

	// Position initial state at the start of the timeline (or first file).
	e.SeekToProgress(0)
	if e.ActiveFile == "" && len(repo.AllFiles) > 0 {
		e.ActiveFile = repo.AllFiles[0]
	}

	return e
}

// ResetToStart resets live buffers to InitialFiles before Commit 0.
func (e *Engine) resetBuffers() {
	e.Files = make(map[string][]string, len(e.Repo.InitialFiles))
	for p, content := range e.Repo.InitialFiles {
		e.Files[p] = diff.SplitLines(content)
	}
	e.Cursors = make(map[string]*CursorState)
	e.LineHighlights = make(map[string]map[int]*LineHighlight)
	e.appliedOpIdx = -1
}

// SeekToProgress jumps immediately to a normalized timeline fraction [0.0..1.0].
func (e *Engine) SeekToProgress(progress float64) {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	e.Progress = progress

	// Find target op index.
	targetIdx := -1
	for i, top := range e.Ops {
		if top.TimeFrac <= progress {
			targetIdx = i
		} else {
			break
		}
	}

	// If seeking backwards, reset to the closest preceding commit snapshot for O(1) scrubbing!
	if targetIdx < e.appliedOpIdx {
		e.resetBuffers()
		// Find latest commit range whose EndFrac <= progress
		bestCommit := -1
		for _, cr := range e.CommitRanges {
			if cr.EndFrac <= progress && cr.OpEnd <= targetIdx {
				bestCommit = cr.CommitIdx
			}
		}
		if bestCommit >= 0 && bestCommit < len(e.CommitSnapshots) {
			snap := e.CommitSnapshots[bestCommit]
			e.Files = make(map[string][]string, len(snap))
			for p, content := range snap {
				e.Files[p] = diff.SplitLines(content)
			}
			for _, cr := range e.CommitRanges {
				if cr.CommitIdx == bestCommit {
					e.appliedOpIdx = cr.OpEnd
					e.CurrentCommit = bestCommit
					break
				}
			}
		}
	}

	// Apply ops forward up to targetIdx.
	snapOnSeek := (targetIdx - e.appliedOpIdx) > 12
	for i := e.appliedOpIdx + 1; i <= targetIdx; i++ {
		e.applyOp(e.Ops[i].Op, !snapOnSeek)
	}
	e.appliedOpIdx = targetIdx

	// Snap cursor visual coordinates cleanly on manual seek.
	if snapOnSeek {
		for _, cur := range e.Cursors {
			cur.VisualLine = float64(cur.TargetLine)
			cur.VisualCol = float64(cur.TargetCol)
		}
	}

	// Update CurrentCommit and SelectedEntry from progress.
	if len(e.Entries) > 0 {
		for _, ent := range e.Entries {
			if progress >= ent.StartFrac && progress <= ent.EndFrac {
				e.CurrentCommit = ent.CommitIdx
				e.SelectedEntry = ent.ID
				break
			}
		}
		if progress >= 1.0 {
			last := e.Entries[len(e.Entries)-1]
			e.CurrentCommit = last.CommitIdx
			e.SelectedEntry = last.ID
		}
	}
}

// SeekToCommit jumps directly to the start or completion of commit idx.
func (e *Engine) SeekToCommit(commitIdx int) {
	if commitIdx < 0 {
		commitIdx = 0
	}
	if commitIdx >= len(e.Repo.Commits) {
		commitIdx = len(e.Repo.Commits) - 1
	}
	for _, cr := range e.CommitRanges {
		if cr.CommitIdx == commitIdx {
			e.SeekToProgress(cr.EndFrac)
			return
		}
	}
	e.SeekToProgress(0)
}

// SeekToEntry jumps to a specific TimelineEntry (used when clicking a row in the DevTools waterfall).
func (e *Engine) SeekToEntry(entryID int) {
	if entryID < 0 || entryID >= len(e.Entries) {
		return
	}
	ent := e.Entries[entryID]
	// Jump slightly into the entry so the file is active and cursor is visible on the edit.
	target := ent.StartFrac + (ent.EndFrac-ent.StartFrac)*0.35
	if target > ent.EndFrac {
		target = ent.EndFrac
	}
	e.SeekToProgress(target)
	e.ActiveFile = ent.File
	e.SelectedEntry = entryID
}

// Tick advances playback by dt seconds and smoothly animates simulated cursors and highlights.
// Returns true if buffer contents or active file changed.
func (e *Engine) Tick(dt float64) bool {
	if dt <= 0 {
		return false
	}
	if dt > 0.1 {
		dt = 0.1
	}

	changed := false

	// Decay line highlights.
	for file, lines := range e.LineHighlights {
		for ln, hl := range lines {
			hl.Remaining -= dt
			if hl.Remaining <= 0 {
				delete(lines, ln)
				changed = true
			}
		}
		if len(lines) == 0 {
			delete(e.LineHighlights, file)
		}
	}

	// Smoothly fly cursors toward their target line/col (critically damped exponential blend).
	alpha := 1.0 - math.Exp(-18.0*dt)
	for _, cur := range e.Cursors {
		cur.VisualLine += (float64(cur.TargetLine) - cur.VisualLine) * alpha
		cur.VisualCol += (float64(cur.TargetCol) - cur.VisualCol) * alpha
		cur.LastActive += dt
	}

	if !e.Playing || e.TotalDuration <= 0 {
		return changed
	}

	prevOp := e.appliedOpIdx
	prevFile := e.ActiveFile

	deltaFrac := (dt * e.Speed) / e.TotalDuration
	nextProg := e.Progress + deltaFrac
	if nextProg >= 1.0 {
		nextProg = 1.0
		e.Playing = false
	}
	e.SeekToProgress(nextProg)

	if e.appliedOpIdx != prevOp || e.ActiveFile != prevFile {
		changed = true
	}
	return changed
}

func (e *Engine) applyOp(op diff.EditOp, highlight bool) {
	e.CurrentCommit = op.CommitIdx

	cur, ok := e.Cursors[op.Author]
	if !ok {
		cur = &CursorState{
			Author:     op.Author,
			Color:      op.Color,
			File:       op.File,
			TargetLine: op.Line,
			TargetCol:  op.Col,
			VisualLine: float64(op.Line),
			VisualCol:  float64(op.Col),
		}
		e.Cursors[op.Author] = cur
	}
	cur.File = op.File
	cur.LastActive = 0

	// Always follow the actively editing file if FollowCursor is enabled, or if no file is open yet.
	if e.FollowCursor || e.ActiveFile == "" {
		e.ActiveFile = op.File
	}

	lines := e.Files[op.File]

	switch op.Kind {
	case diff.OpSwitchFile:
		cur.Action = "opening"
		cur.TargetLine = op.Line
		cur.TargetCol = op.Col

	case diff.OpMoveCursor:
		cur.Action = "moving"
		cur.TargetLine = op.Line
		cur.TargetCol = op.Col

	case diff.OpDelete:
		cur.Action = "deleting"
		idx := op.Line - 1
		if idx >= 0 && idx < len(lines) {
			lines = append(lines[:idx], lines[idx+1:]...)
			e.Files[op.File] = lines
			if highlight {
				e.setLineHighlight(op.File, op.Line, HighlightDelete)
			}
		}
		cur.TargetLine = maxInt(1, op.Line)
		cur.TargetCol = 0

	case diff.OpInsert:
		cur.Action = "typing"
		idx := op.Line - 1
		if idx < 0 {
			idx = 0
		}
		if op.IsNewLine {
			if idx > len(lines) {
				idx = len(lines)
			}
			lines = append(lines, "")
			copy(lines[idx+1:], lines[idx:])
			lines[idx] = op.Text
		} else {
			if idx >= len(lines) {
				lines = append(lines, op.Text)
			} else {
				lines[idx] += op.Text
			}
		}
		e.Files[op.File] = lines
		if highlight {
			e.setLineHighlight(op.File, idx+1, HighlightInsert)
		}
		cur.TargetLine = idx + 1
		cur.TargetCol = utf8.RuneCountInString(lines[idx])
	}
}

func (e *Engine) setLineHighlight(file string, line int, kind LineHighlightKind) {
	m, ok := e.LineHighlights[file]
	if !ok {
		m = make(map[int]*LineHighlight)
		e.LineHighlights[file] = m
	}
	m[line] = &LineHighlight{Kind: kind, Remaining: 0.85}
}

// GetFileLines returns the live lines for a file, falling back to Repo.FinalFiles if the file
// wasn't touched in the commit window.
func (e *Engine) GetFileLines(file string) ([]string, bool) {
	if lines, ok := e.Files[file]; ok {
		return lines, true
	}
	if content, ok := e.Repo.FinalFiles[file]; ok {
		return diff.SplitLines(content), true
	}
	return nil, false
}

// ActiveCursorsForFile returns cursors currently active in the given file (or recently active).
func (e *Engine) ActiveCursorsForFile(file string) []*CursorState {
	var out []*CursorState
	for _, c := range e.Cursors {
		if c.File == file && c.LastActive < 6.0 {
			out = append(out, c)
		}
	}
	return out
}

// FormatSummary returns a short human-readable status like "Commit 4/9 · core/timeline.go".
func (e *Engine) FormatSummary() string {
	total := len(e.Repo.Commits)
	if total == 0 {
		return "No commits"
	}
	cur := e.CurrentCommit + 1
	if cur > total {
		cur = total
	}
	if e.ActiveFile != "" {
		return fmt.Sprintf("Commit %d/%d · %s", cur, total, e.ActiveFile)
	}
	return fmt.Sprintf("Commit %d/%d", cur, total)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
