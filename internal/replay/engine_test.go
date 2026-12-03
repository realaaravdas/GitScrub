package replay

import (
	"testing"

	"github.com/realaaravdas/GitScrub/internal/diff"
	"github.com/realaaravdas/GitScrub/internal/provider"
)

func TestReplayEngineDemoPlaybackAndScrub(t *testing.T) {
	for _, branch := range []string{"main", "feat/spring-v2", "fix/cursor-drag"} {
		repo, err := provider.LoadDemoBranch(branch)
		if err != nil {
			t.Fatalf("LoadDemoBranch(%q) failed: %v", branch, err)
		}
		if len(repo.Commits) < 5 {
			t.Fatalf("expected at least 5 demo commits on %q, got %d", branch, len(repo.Commits))
		}

		eng := NewEngine(repo)
		if len(eng.Entries) == 0 || len(eng.Ops) == 0 {
			t.Fatalf("expected timeline entries and edit ops on %q", branch)
		}

		// Verify concurrent entries were detected on main.
		if branch == "main" {
			concurrentCount := 0
			for _, ent := range eng.Entries {
				if ent.Concurrent {
					concurrentCount++
				}
			}
			if concurrentCount < 2 {
				t.Fatalf("expected >= 2 concurrent timeline entries on main, got %d", concurrentCount)
			}
		}

		// Scrub to 100% and verify every file matches FinalFiles.
		eng.SeekToProgress(1.0)
		for path, want := range repo.FinalFiles {
			lines, ok := eng.GetFileLines(path)
			if !ok {
				t.Fatalf("[%s] missing file %s at end of replay", branch, path)
			}
			got := diff.JoinLines(lines)
			if got != want {
				t.Fatalf("[%s] file %s at end of replay mismatch:\ngot:\n%s\nwant:\n%s", branch, path, got, want)
			}
		}

		// Scrub backwards to 0% and verify clean reset.
		eng.SeekToProgress(0.0)
		if eng.CurrentCommit != 0 {
			t.Fatalf("[%s] expected CurrentCommit 0 at start, got %d", branch, eng.CurrentCommit)
		}

		// Simulate playback ticks.
		eng.Playing = true
		eng.Speed = 4.0
		for i := 0; i < 60; i++ {
			eng.Tick(0.05)
		}
		if eng.Progress <= 0 {
			t.Fatalf("[%s] expected playback progress > 0 after ticking, got %f", branch, eng.Progress)
		}
		if len(eng.Cursors) == 0 {
			t.Fatalf("[%s] expected at least one active simulated cursor", branch)
		}
	}
}

func TestReplayAntiStrobeDwellAndSplitPane(t *testing.T) {
	repo, err := provider.LoadDemoBranch("main")
	if err != nil {
		t.Fatalf("LoadDemoBranch failed: %v", err)
	}
	eng := NewEngine(repo)
	eng.Playing = true
	eng.Speed = 4.0

	const dt = 0.05
	var lastSwitchTime float64 = -10.0
	prevPrimary := eng.ActiveFile
	sawSplitPane := false
	elapsed := 0.0

	for eng.Playing && elapsed < 30.0 {
		eng.Tick(dt)
		elapsed += dt
		if eng.SecondaryFile != "" && eng.SecondaryFile != eng.ActiveFile {
			sawSplitPane = true
		}
		if eng.ActiveFile != prevPrimary {
			if lastSwitchTime >= 0 && (elapsed-lastSwitchTime) < 1.75 {
				t.Fatalf("rapid file-switching strobe detected: switched %s -> %s after only %.2fs", prevPrimary, eng.ActiveFile, elapsed-lastSwitchTime)
			}
			lastSwitchTime = elapsed
			prevPrimary = eng.ActiveFile
		}
	}

	if !sawSplitPane {
		t.Fatal("expected SecondaryFile split pane to open automatically during concurrent multi-author playback")
	}
}
