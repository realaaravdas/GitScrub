package provider

import "testing"

func TestParseGitLogPatch(t *testing.T) {
	sample := `commit 9f8e7d6c5b4a3210fedcba9876543210abcdef12 (HEAD -> main)
Merge: 1111111 2222222
Author: Elena Vance <elena@novakit.dev>
Date:   Thu Dec 3 01:20:00 2026 -0800

    Merge branch 'feat' into main

    Co-authored-by: Marcus Chen <marcus@novakit.dev>

diff --git a/main.go b/main.go
index 1234567..89abcde 100644
--- a/main.go
+++ b/main.go
@@ -1,4 +1,5 @@
 package main
 
 func main() {
-	println("v1")
+	println("v2")
+	println("merged")
 }

commit 1111111222222233333334444444555555566666
Author: Marcus Chen <marcus@novakit.dev>
Date:   Thu Dec 3 01:05:00 2026 -0800

    feat: add main.go

diff --git a/main.go b/main.go
new file mode 100644
index 0000000..1234567
--- /dev/null
+++ b/main.go
@@ -0,0 +1,4 @@
+package main
+
+func main() {
+	println("v1")
+}
`

	repo, err := ParseGitLogPatch("sample.patch", sample)
	if err != nil {
		t.Fatalf("ParseGitLogPatch failed: %v", err)
	}
	if repo.Name != "sample" {
		t.Fatalf("expected repo name 'sample', got %q", repo.Name)
	}
	if len(repo.Commits) != 2 {
		t.Fatalf("expected 2 commits, got %d", len(repo.Commits))
	}
	// Chronological order: Marcus's initial commit first, Elena's merge second.
	if repo.Commits[0].Author != "Marcus Chen" || repo.Commits[0].Files[0].Status != StatusAdded {
		t.Fatalf("unexpected first commit: %+v", repo.Commits[0])
	}
	if !repo.Commits[1].IsMerge || len(repo.Commits[1].CoAuthors) != 1 || repo.Commits[1].CoAuthors[0] != "Marcus Chen" {
		t.Fatalf("unexpected merge metadata on second commit: %+v", repo.Commits[1])
	}
	if got := repo.FinalFiles["main.go"]; got == "" || got == repo.InitialFiles["main.go"] {
		t.Fatalf("unexpected final main.go: %q", got)
	}
}
