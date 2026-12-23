package view

import "testing"

func TestParseUnifiedDiffNewAndDeletedFiles(t *testing.T) {
	newFile := "--- /dev/null\n+++ b/new.go\n@@ -0,0 +1,2 @@\n+package main\n+func main() {}\n"
	lines := ParseUnifiedDiff(newFile)
	wantNew := []DiffLineKind{DiffHeader, DiffHeader, DiffHunk, DiffAdded, DiffAdded}
	if len(lines) != len(wantNew) {
		t.Fatalf("new file lines = %+v", lines)
	}
	for i, want := range wantNew {
		if lines[i].Kind != want {
			t.Fatalf("new file line %d = %+v, want kind %v", i, lines[i], want)
		}
	}
	if lines[3].NewLine != 1 || lines[4].NewLine != 2 {
		t.Fatalf("new file line numbers = %+v", lines[3:])
	}

	deletedFile := "--- a/old.go\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-package main\n-func main() {}\n"
	lines = ParseUnifiedDiff(deletedFile)
	wantDeleted := []DiffLineKind{DiffHeader, DiffHeader, DiffHunk, DiffRemoved, DiffRemoved}
	if len(lines) != len(wantDeleted) {
		t.Fatalf("deleted file lines = %+v", lines)
	}
	for i, want := range wantDeleted {
		if lines[i].Kind != want {
			t.Fatalf("deleted file line %d = %+v, want kind %v", i, lines[i], want)
		}
	}
	if lines[3].OldLine != 1 || lines[4].OldLine != 2 {
		t.Fatalf("deleted file line numbers = %+v", lines[3:])
	}
}
