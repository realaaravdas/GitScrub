package replay

import (
	"testing"

	"github.com/realaaravdas/GitScrub/internal/diff"
	"github.com/realaaravdas/GitScrub/internal/provider"
)

func TestReplayEngineDemoPlaybackAndScrub(t *testing.T) {
	repo, err := provider.LoadDemo()
	if err != nil {
		t.Fatalf("LoadDemo failed: %v", err)
	}
	if len(repo.Commits) < 5 {
		t.Fatalf("expected at least 5 demo commits, got %d", len(repo.Commits))
	}

	eng := NewEngine(repo)
	if len(eng.Entries) == 0 || len(eng.Ops) == 0 {
		t.Fatal("expected timeline entries and edit ops")
	}

	// Scrub to 100% and verify every file matches FinalFiles.
	eng.SeekToProgress(1.0)
	for path, want := range repo.FinalFiles {
		lines, ok := eng.GetFileLines(path)
		if !ok {
			t.Fatalf("missing file %s at end of replay", path)
		}
		got := diff.JoinLines(lines)
		if got != want {
			t.Fatalf("file %s at end of replay mismatch:\ngot:\n%s\nwant:\n%s", path, got, want)
		}
	}

	// Scrub backwards to 0% and verify clean reset.
	eng.SeekToProgress(0.0)
	if eng.CurrentCommit != 0 {
		t.Fatalf("expected CurrentCommit 0 at start, got %d", eng.CurrentCommit)
	}

	// Simulate playback ticks.
	eng.Playing = true
	eng.Speed = 4.0
	for i := 0; i < 60; i++ {
		eng.Tick(0.05)
	}
	if eng.Progress <= 0 {
		t.Fatalf("expected playback progress > 0 after ticking, got %f", eng.Progress)
	}
	if len(eng.Cursors) == 0 {
		t.Fatal("expected at least one active simulated cursor")
	}
}
