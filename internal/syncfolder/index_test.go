package syncfolder

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIndexParsesNotesAndFolders(t *testing.T) {
	dir := t.TempDir()
	folderID := "11111111111111111111111111111111"
	noteID := "22222222222222222222222222222222"
	writeFile(t, filepath.Join(dir, folderID+".md"), "Projects\n\nid: "+folderID+"\nparent_id: \ntype_: 2\ncreated_time: 2024-01-01T00:00:00Z\nupdated_time: 2024-01-02T00:00:00Z\n")
	writeFile(t, filepath.Join(dir, noteID+".md"), "Note title\n\nNote body\n\nid: "+noteID+"\nparent_id: "+folderID+"\ntype_: 1\ncreated_time: 2024-01-03T00:00:00Z\nupdated_time: 2024-01-04T00:00:00Z\nis_todo: 1\n")

	index := NewIndex(dir)
	if err := index.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	folders := index.Folders()
	if len(folders) != 1 || folders[0].Title != "Projects" {
		t.Fatalf("folders = %#v", folders)
	}
	note, ok := index.Note(noteID)
	if !ok {
		t.Fatalf("note not found")
	}
	if note.Title != "Note title" || note.Body != "Note body" || note.ParentID != folderID || note.IsTodo != 1 {
		t.Fatalf("note = %#v", note)
	}
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
