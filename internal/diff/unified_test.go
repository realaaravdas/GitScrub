package diff

import (
	"strings"
	"testing"
)

func TestApplyAndReversePatch(t *testing.T) {
	before := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n"
	patch := `@@ -3,5 +3,6 @@
 import "fmt"
 
 func main() {
-	fmt.Println("hello")
+	name := "world"
+	fmt.Println("hello", name)
 }
`
	after, err := ApplyPatch(before, patch)
	if err != nil {
		t.Fatalf("ApplyPatch failed: %v", err)
	}

	wantAfter := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tname := \"world\"\n\tfmt.Println(\"hello\", name)\n}\n"
	if after != wantAfter {
		t.Fatalf("ApplyPatch mismatch:\ngot:\n%s\nwant:\n%s", after, wantAfter)
	}

	reconstructedBefore, err := ReversePatch(after, patch)
	if err != nil {
		t.Fatalf("ReversePatch failed: %v", err)
	}
	if reconstructedBefore != before {
		t.Fatalf("ReversePatch mismatch:\ngot:\n%s\nwant:\n%s", reconstructedBefore, before)
	}
}

func TestApplyNewFileAndDeleteFile(t *testing.T) {
	addPatch := `@@ -0,0 +1,3 @@
+line one
+line two
+line three
`
	created, err := ApplyPatch("", addPatch)
	if err != nil {
		t.Fatalf("ApplyPatch new file failed: %v", err)
	}
	if created != "line one\nline two\nline three\n" {
		t.Fatalf("unexpected created content: %q", created)
	}

	rev, err := ReversePatch(created, addPatch)
	if err != nil {
		t.Fatalf("ReversePatch new file failed: %v", err)
	}
	if rev != "" {
		t.Fatalf("expected empty reversed new file, got %q", rev)
	}
}

func TestBuildEditOpsSimulatesBuffer(t *testing.T) {
	before := "a\nb\nc\n"
	patch := `@@ -1,3 +1,4 @@
 a
-b
+beta
+gamma
 c
`
	ops := BuildEditOps(0, "test.txt", "Elena", "#007AFF", before, patch)
	if len(ops) == 0 {
		t.Fatal("expected edit ops")
	}

	// Execute ops on a virtual buffer to verify final result matches ApplyPatch.
	buf := SplitLines(before)
	for _, op := range ops {
		switch op.Kind {
		case OpDelete:
			idx := op.Line - 1
			buf = append(buf[:idx], buf[idx+1:]...)
		case OpInsert:
			idx := op.Line - 1
			if op.IsNewLine {
				buf = append(buf, "")
				copy(buf[idx+1:], buf[idx:])
				buf[idx] = op.Text
			} else {
				buf[idx] += op.Text
			}
		}
	}

	got := JoinLines(buf)
	want := "a\nbeta\ngamma\nc\n"
	if got != want {
		t.Fatalf("simulated ops buffer mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(ops[0].Author, "Elena") {
		t.Fatalf("expected author Elena, got %q", ops[0].Author)
	}
}

func TestBuildEditOpsBlockSelectDeleteAndPaste(t *testing.T) {
	before := "header\nold1\nold2\nold3\nold4\nfooter\n"
	patch := `@@ -1,6 +1,8 @@
 header
-old1
-old2
-old3
-old4
+new1
+new2
+new3
+new4
+new5
+new6
 footer
`
	ops := BuildEditOps(1, "block.go", "Marcus", "#AF52DE", before, patch)
	var sawSelect, sawDelBlock, sawPaste bool

	buf := SplitLines(before)
	for _, op := range ops {
		switch op.Kind {
		case OpSelectRange:
			sawSelect = true
		case OpDeleteBlock:
			sawDelBlock = true
			idx := op.Line - 1
			buf = append(buf[:idx], buf[idx+op.DeleteCount:]...)
		case OpPasteBlock:
			sawPaste = true
			idx := op.Line - 1
			grown := make([]string, len(buf)+len(op.Lines))
			copy(grown, buf[:idx])
			copy(grown[idx:], op.Lines)
			copy(grown[idx+len(op.Lines):], buf[idx:])
			buf = grown
		}
	}

	if !sawSelect || !sawDelBlock || !sawPaste {
		t.Fatalf("expected select=%v delBlock=%v paste=%v to all be true", sawSelect, sawDelBlock, sawPaste)
	}
	want, err := ApplyPatch(before, patch)
	if err != nil {
		t.Fatalf("ApplyPatch failed: %v", err)
	}
	if JoinLines(buf) != want {
		t.Fatalf("block ops buffer mismatch:\ngot:\n%s\nwant:\n%s", JoinLines(buf), want)
	}
}

func TestBuildEditOpsEmptyOrShortBaseDoesNotPanic(t *testing.T) {
	// Reproduces missing-snapshot / deleted-file case where before is empty or shorter than patch context.
	patch := `@@ -42,6 +42,10 @@
 context line 1
 context line 2
-removed line
+added line 1
+added line 2
+added line 3
+added line 4
+added line 5
 context line 3
`
	ops := BuildEditOps(0, "deleted.java", "Robot", "#007AFF", "", patch)
	if len(ops) == 0 {
		t.Fatal("expected edit ops even with empty base")
	}
	ops2 := BuildEditOps(1, "short.java", "Robot", "#007AFF", "only one line\n", patch)
	if len(ops2) == 0 {
		t.Fatal("expected edit ops even with short base")
	}
}
