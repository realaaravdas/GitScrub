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
