package replay

import (
	"fmt"
	"math"
	"sort"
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

// SelectionRange represents an active drag-selection or pasted block highlight for a cursor.
type SelectionRange struct {
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	Mode      string // "select", "delete", "paste"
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
	Action     string // "moving", "typing", "deleting", "opening", "selecting 4L", "⌘V paste", etc.
	Selection  *SelectionRange
	LastActive float64
}

// TimelineEntry represents one file edit bar in the DevTools-style waterfall and detail table.
type TimelineEntry struct {
	ID         int
	CommitIdx  int
	ShortSHA   string
	Message    string
	Author     string
	Color      string
	Date       time.Time
	File       string
	Status     provider.FileStatus
	Category   provider.FileCategory
	Additions  int
	Deletions  int
	SizeBytes  int
	IsMerge    bool
	IsRebase   bool
	Concurrent bool
	StartFrac  float64
	EndFrac    float64
	OpStart    int
	OpEnd      int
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
	SecondaryFile  string
	Files          map[string][]string // live line buffers during replay
	Cursors        map[string]*CursorState
	LineHighlights map[string]map[int]*LineHighlight // file -> 1-based line -> highlight
	appliedOpIdx   int

	// Anti-strobe dwell & idle timers (wall-clock seconds)
	primaryDwell   float64
	primaryIdle    float64
	secondaryDwell float64
	secondaryIdle  float64
}

const (
	minFileDwell          = 1.8
	idleSwitchThreshold   = 0.55
	secondaryCollapseIdle = 2.6
)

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

	// Assign consistent Apple accent colors to authors and co-authors.
	colorIdx := 0
	assignColor := func(raw string) string {
		name := strings.TrimSpace(raw)
		if name == "" {
			name = "Contributor"
		}
		if col, ok := e.AuthorColors[name]; ok {
			return col
		}
		col := AuthorPalette[colorIdx%len(AuthorPalette)]
		e.AuthorColors[name] = col
		colorIdx++
		return col
	}
	for _, c := range repo.Commits {
		assignColor(c.Author)
		for _, ca := range c.CoAuthors {
			assignColor(ca)
		}
	}

	// Build commit snapshots and compile EditOps.
	working := make(map[string]string, len(repo.InitialFiles))
	for k, v := range repo.InitialFiles {
		working[k] = v
	}

	type rawEntry struct {
		entry    TimelineEntry
		ops      []diff.EditOp
		weight   float64
		startW   float64
		endW     float64
		commitDt time.Time
	}
	var rawEntries []rawEntry

	e.CommitSnapshots = make([]map[string]string, len(repo.Commits))

	for cIdx, c := range repo.Commits {
		primaryAuthor := strings.TrimSpace(c.Author)
		if primaryAuthor == "" {
			primaryAuthor = "Contributor"
		}

		for fIdx, fc := range c.Files {
			entryAuthor := primaryAuthor
			if (c.IsMerge || c.IsRebase) && len(c.CoAuthors) > 0 && fIdx > 0 {
				entryAuthor = strings.TrimSpace(c.CoAuthors[(fIdx-1)%len(c.CoAuthors)])
				if entryAuthor == "" {
					entryAuthor = primaryAuthor
				}
			}
			color := assignColor(entryAuthor)

			before := working[fc.Path]
			var ops []diff.EditOp
			if fc.Patch != "" {
				ops = diff.BuildEditOps(cIdx, fc.Path, entryAuthor, color, before, fc.Patch)
				if after, err := diff.ApplyPatch(before, fc.Patch); err == nil {
					if fc.Status == provider.StatusDeleted {
						delete(working, fc.Path)
					} else {
						working[fc.Path] = after
					}
				}
			} else {
				ops = []diff.EditOp{{
					CommitIdx: cIdx,
					File:      fc.Path,
					Author:    entryAuthor,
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
					Author:    entryAuthor,
					Color:     color,
					Date:      c.Date,
					File:      fc.Path,
					Status:    fc.Status,
					Category:  fc.Category,
					Additions: fc.Additions,
					Deletions: fc.Deletions,
					SizeBytes: sizeBytes,
					IsMerge:   c.IsMerge,
					IsRebase:  c.IsRebase,
				},
				ops:      ops,
				weight:   weight,
				commitDt: c.Date,
			})
		}

		snap := make(map[string]string, len(working))
		for k, v := range working {
			snap[k] = v
		}
		e.CommitSnapshots[cIdx] = snap
	}

	// Schedule entries on weighted timeline, overlapping concurrent multi-author edits on distinct files.
	cursorWeight := 0.0
	maxEndW := 0.0
	for i := range rawEntries {
		re := &rawEntries[i]
		startW := cursorWeight
		if i > 0 {
			prev := &rawEntries[i-1]
			diffAuthor := re.entry.Author != prev.entry.Author
			diffFile := re.entry.File != prev.entry.File
			closeInTime := !re.commitDt.IsZero() && !prev.commitDt.IsZero() && math.Abs(re.commitDt.Sub(prev.commitDt).Hours()) <= 6.0
			sameMergeOrRebase := re.entry.CommitIdx == prev.entry.CommitIdx && (re.entry.IsMerge || re.entry.IsRebase)

			if diffAuthor && diffFile && (closeInTime || sameMergeOrRebase) {
				// Ensure no currently overlapping entry touches the same file.
				overlapStart := prev.startW + (prev.endW-prev.startW)*0.42
				safe := true
				for j := i - 1; j >= 0; j-- {
					if rawEntries[j].endW <= overlapStart {
						break
					}
					if rawEntries[j].entry.File == re.entry.File {
						safe = false
						break
					}
				}
				if safe {
					startW = overlapStart
					prev.entry.Concurrent = true
					re.entry.Concurrent = true
				}
			}
		}
		re.startW = startW
		re.endW = startW + re.weight
		if re.endW > maxEndW {
			maxEndW = re.endW
		}
		cursorWeight = maxEndW
	}

	if maxEndW == 0 {
		maxEndW = 1
	}

	// Populate normalized [0..1] timestamps on entries and build interleaved TimedOps.
	for _, re := range rawEntries {
		startFrac := re.startW / maxEndW
		endFrac := re.endW / maxEndW
		nOps := len(re.ops)
		for i, op := range re.ops {
			frac := startFrac
			if nOps > 1 {
				frac = startFrac + (endFrac-startFrac)*(float64(i)/float64(nOps))
			}
			e.Ops = append(e.Ops, TimedOp{Op: op, TimeFrac: frac})
		}

		entry := re.entry
		entry.StartFrac = startFrac
		entry.EndFrac = endFrac
		e.Entries = append(e.Entries, entry)
	}

	// Stably sort Ops chronologically by TimeFrac (preserving exact per-file order).
	sort.SliceStable(e.Ops, func(i, j int) bool {
		return e.Ops[i].TimeFrac < e.Ops[j].TimeFrac
	})

	// Compute OpStart/OpEnd bounds for entries and commits after sorting.
	commitRangeMap := make(map[int]*CommitRange)
	for opIdx, top := range e.Ops {
		cIdx := top.Op.CommitIdx
		cr, ok := commitRangeMap[cIdx]
		if !ok {
			cr = &CommitRange{
				CommitIdx: cIdx,
				StartFrac: top.TimeFrac,
				EndFrac:   top.TimeFrac,
				OpStart:   opIdx,
				OpEnd:     opIdx,
			}
			commitRangeMap[cIdx] = cr
		} else {
			if top.TimeFrac < cr.StartFrac {
				cr.StartFrac = top.TimeFrac
			}
			if top.TimeFrac > cr.EndFrac {
				cr.EndFrac = top.TimeFrac
			}
			if opIdx < cr.OpStart {
				cr.OpStart = opIdx
			}
			if opIdx > cr.OpEnd {
				cr.OpEnd = opIdx
			}
		}
	}
	for i := range e.Entries {
		ent := &e.Entries[i]
		if cr, ok := commitRangeMap[ent.CommitIdx]; ok {
			ent.OpStart = cr.OpStart
			ent.OpEnd = cr.OpEnd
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
	e.SecondaryFile = ""
	e.primaryDwell = 0
	e.primaryIdle = 0
	e.secondaryDwell = 0
	e.secondaryIdle = 0
	e.appliedOpIdx = -1
}

// SetActiveFile switches the primary pane manually and resets dwell timers.
func (e *Engine) SetActiveFile(file string) {
	e.ActiveFile = file
	if e.SecondaryFile == file {
		e.SecondaryFile = ""
	}
	e.primaryDwell = 0
	e.primaryIdle = 0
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

	// If seeking backwards, reset to the closest preceding commit snapshot where all earlier commits have finished.
	if targetIdx < e.appliedOpIdx {
		e.resetBuffers()
		bestCommit := -1
		prefixMaxOpEnd := -1
		for _, cr := range e.CommitRanges {
			if cr.OpEnd > prefixMaxOpEnd {
				prefixMaxOpEnd = cr.OpEnd
			}
			if cr.EndFrac <= progress && prefixMaxOpEnd <= targetIdx {
				bestCommit = cr.CommitIdx
			} else {
				break
			}
		}
		if bestCommit >= 0 && bestCommit < len(e.CommitSnapshots) {
			snap := e.CommitSnapshots[bestCommit]
			e.Files = make(map[string][]string, len(snap))
			for p, content := range snap {
				e.Files[p] = diff.SplitLines(content)
			}
			e.appliedOpIdx = prefixMaxOpEnd
			// Find exact opEnd for bestCommit
			for _, cr := range e.CommitRanges {
				if cr.CommitIdx == bestCommit {
					e.CurrentCommit = bestCommit
					break
				}
			}
			// Recompute exact prefixMaxOpEnd up to bestCommit
			exactOp := -1
			for _, cr := range e.CommitRanges {
				if cr.CommitIdx > bestCommit {
					break
				}
				if cr.OpEnd > exactOp {
					exactOp = cr.OpEnd
				}
			}
			e.appliedOpIdx = exactOp
		}
	}

	// Apply ops forward up to targetIdx.
	snapOnSeek := (targetIdx - e.appliedOpIdx) > 12
	for i := e.appliedOpIdx + 1; i <= targetIdx; i++ {
		e.applyOp(e.Ops[i].Op, !snapOnSeek, snapOnSeek)
	}
	e.appliedOpIdx = targetIdx

	// Snap cursor visual coordinates and split-pane state cleanly on manual seek.
	if snapOnSeek {
		for _, cur := range e.Cursors {
			cur.VisualLine = float64(cur.TargetLine)
			cur.VisualCol = float64(cur.TargetCol)
		}
		e.primaryDwell = 0
		e.primaryIdle = 0
		e.syncConcurrentSecondaryOnSeek(progress)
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
	e.SetActiveFile(ent.File)
	e.SelectedEntry = entryID
	e.syncConcurrentSecondaryOnSeek(target)
}

func (e *Engine) syncConcurrentSecondaryOnSeek(progress float64) {
	e.SecondaryFile = ""
	for _, ent := range e.Entries {
		if progress >= ent.StartFrac && progress <= ent.EndFrac && ent.File != e.ActiveFile {
			e.SecondaryFile = ent.File
			e.secondaryDwell = 0
			e.secondaryIdle = 0
			return
		}
	}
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

	// Advance dwell & idle timers for anti-strobe hysteresis.
	e.primaryDwell += dt
	e.primaryIdle += dt
	if e.SecondaryFile != "" {
		e.secondaryDwell += dt
		e.secondaryIdle += dt
		if e.secondaryIdle >= secondaryCollapseIdle && e.secondaryDwell >= 2.0 {
			e.SecondaryFile = ""
			e.secondaryDwell = 0
			e.secondaryIdle = 0
			changed = true
		}
	}

	if !e.Playing || e.TotalDuration <= 0 {
		return changed
	}

	prevOp := e.appliedOpIdx
	prevFile := e.ActiveFile
	prevSecondary := e.SecondaryFile

	deltaFrac := (dt * e.Speed) / e.TotalDuration
	nextProg := e.Progress + deltaFrac
	if nextProg >= 1.0 {
		nextProg = 1.0
		e.Playing = false
	}
	e.SeekToProgress(nextProg)

	if e.appliedOpIdx != prevOp || e.ActiveFile != prevFile || e.SecondaryFile != prevSecondary {
		changed = true
	}
	return changed
}

func (e *Engine) applyOp(op diff.EditOp, highlight bool, allowInstantSwitch bool) {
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

	if op.File == e.ActiveFile {
		e.primaryIdle = 0
	} else if op.File == e.SecondaryFile {
		e.secondaryIdle = 0
	}

	if e.FollowCursor || e.ActiveFile == "" {
		if e.ActiveFile == "" {
			e.ActiveFile = op.File
			e.primaryDwell = 0
			e.primaryIdle = 0
		} else if allowInstantSwitch {
			e.ActiveFile = op.File
			if e.SecondaryFile == op.File {
				e.SecondaryFile = ""
			}
			e.primaryDwell = 0
			e.primaryIdle = 0
		} else if op.File != e.ActiveFile && op.File != e.SecondaryFile {
			if e.primaryIdle < idleSwitchThreshold {
				// Primary file is actively receiving edits -> open concurrent file in split pane!
				if e.SecondaryFile == "" || (e.secondaryDwell >= minFileDwell && e.secondaryIdle >= idleSwitchThreshold) {
					e.SecondaryFile = op.File
					e.secondaryDwell = 0
					e.secondaryIdle = 0
				}
			} else if e.primaryDwell >= minFileDwell {
				// Primary file has rested long enough -> calm transition.
				e.ActiveFile = op.File
				if e.SecondaryFile == op.File {
					e.SecondaryFile = ""
				}
				e.primaryDwell = 0
				e.primaryIdle = 0
			}
		}
	}

	lines := e.Files[op.File]

	switch op.Kind {
	case diff.OpSwitchFile:
		cur.Action = "opening"
		cur.Selection = nil
		cur.TargetLine = op.Line
		cur.TargetCol = op.Col

	case diff.OpMoveCursor:
		if op.ActionLabel != "" {
			cur.Action = op.ActionLabel
		} else {
			cur.Action = "moving"
		}
		cur.Selection = nil
		cur.TargetLine = op.Line
		cur.TargetCol = op.Col

	case diff.OpSelectRange:
		cur.Action = op.ActionLabel
		if cur.Action == "" {
			cur.Action = "selecting"
		}
		mode := "select"
		if strings.Contains(cur.Action, "delet") || strings.Contains(cur.Action, "cut") {
			mode = "delete"
		} else if strings.Contains(cur.Action, "paste") || strings.Contains(cur.Action, "moved") {
			mode = "paste"
		}
		cur.Selection = &SelectionRange{
			StartLine: op.SelStartLine,
			StartCol:  op.SelStartCol,
			EndLine:   op.Line,
			EndCol:    op.Col,
			Mode:      mode,
		}
		cur.TargetLine = op.Line
		cur.TargetCol = op.Col

	case diff.OpDelete:
		cur.Action = "deleting"
		cur.Selection = nil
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

	case diff.OpDeleteBlock:
		cur.Action = op.ActionLabel
		if cur.Action == "" {
			cur.Action = "deleting block"
		}
		cur.Selection = nil
		idx := op.Line - 1
		if idx >= 0 && idx < len(lines) && op.DeleteCount > 0 {
			end := idx + op.DeleteCount
			if end > len(lines) {
				end = len(lines)
			}
			lines = append(lines[:idx], lines[end:]...)
			e.Files[op.File] = lines
			if highlight {
				e.setLineHighlight(op.File, op.Line, HighlightDelete)
			}
		}
		cur.TargetLine = maxInt(1, op.Line)
		cur.TargetCol = 0

	case diff.OpPasteBlock:
		cur.Action = op.ActionLabel
		if cur.Action == "" {
			cur.Action = "⌘V paste"
		}
		cur.Selection = nil
		idx := op.Line - 1
		if idx < 0 {
			idx = 0
		}
		if idx > len(lines) {
			idx = len(lines)
		}
		if len(op.Lines) > 0 {
			grown := make([]string, len(lines)+len(op.Lines))
			copy(grown, lines[:idx])
			copy(grown[idx:], op.Lines)
			copy(grown[idx+len(op.Lines):], lines[idx:])
			lines = grown
			e.Files[op.File] = lines
			if highlight {
				for k := 0; k < len(op.Lines); k++ {
					e.setLineHighlight(op.File, idx+1+k, HighlightInsert)
				}
			}
		}
		cur.TargetLine = idx + len(op.Lines)
		cur.TargetCol = op.Col

	case diff.OpInsert:
		cur.Action = "typing"
		cur.Selection = nil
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
				idx = len(lines)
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
		if idx >= 0 && idx < len(lines) {
			cur.TargetCol = utf8.RuneCountInString(lines[idx])
		}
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
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastActive < out[j].LastActive
	})
	return out
}

// AllActiveCursors returns all recently active cursors across all files, ordered by most recent.
func (e *Engine) AllActiveCursors() []*CursorState {
	var out []*CursorState
	for _, c := range e.Cursors {
		if c.LastActive < 5.0 {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastActive < out[j].LastActive
	})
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
