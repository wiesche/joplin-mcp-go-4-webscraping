package tools

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/joplinapi"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/syncfolder"
)

func formatNotebookTree(folders []syncfolder.Item) string {
	byParent := map[string][]syncfolder.Item{}
	for _, folder := range folders {
		byParent[folder.ParentID] = append(byParent[folder.ParentID], folder)
	}
	lines := []string{
		"Joplin Notebooks:\n",
		"NOTE: To read a notebook, use the notebook_id with the read_notebook command\n",
		"Example: read_notebook notebook_id=\"your-notebook-id\"\n\n",
	}
	lines = append(lines, notebookLines(byParent, "", 0)...)
	return strings.Join(lines, "")
}

func notebookLines(byParent map[string][]syncfolder.Item, parentID string, indent int) []string {
	folders := byParent[parentID]
	sort.Slice(folders, func(a int, b int) bool {
		return sortTitle(folders[a].Title) < sortTitle(folders[b].Title)
	})
	lines := []string{}
	prefix := strings.Repeat(" ", indent)
	for _, folder := range folders {
		lines = append(lines, fmt.Sprintf("%sNotebook: %q (notebook_id: %q)\n", prefix, folder.Title, folder.ID))
		lines = append(lines, notebookLines(byParent, folder.ID, indent+2)...)
	}
	return lines
}

func formatSearchSync(query string, notes []syncfolder.Item, folders []syncfolder.Item) string {
	apiNotes := make([]joplinapi.Item, 0, len(notes))
	for _, note := range notes {
		apiNotes = append(apiNotes, syncToAPI(note))
	}
	apiFolders := make([]joplinapi.Item, 0, len(folders))
	for _, folder := range folders {
		apiFolders = append(apiFolders, syncToAPI(folder))
	}
	return formatSearchResults(query, apiNotes, apiFolders)
}

func formatSearchResults(query string, notes []joplinapi.Item, folders []joplinapi.Item) string {
	if len(notes) == 0 {
		return fmt.Sprintf("No notes found matching query: %q", query)
	}
	folderMap := map[string]string{}
	for _, folder := range folders {
		folderMap[folder.ID] = folder.Title
	}
	lines := []string{fmt.Sprintf("Found %d notes matching query: %q\n", len(notes), query), "NOTE: To read a notebook, use the notebook ID (not the note title)\n"}
	if len(notes) > 1 {
		ids := []string{}
		for _, note := range notes {
			ids = append(ids, fmt.Sprintf("%q", note.ID))
		}
		lines = append(lines, fmt.Sprintf("TIP: To read all %d notes at once, use:\nread_multinote note_ids=[%s]\n", len(notes), strings.Join(ids, ",")))
	}
	for _, note := range notes {
		folderTitle := firstNonEmpty(folderMap[note.ParentID], "Unknown notebook")
		snippet := strings.ReplaceAll(note.Body, "\n", " ")
		if len(snippet) > 100 {
			snippet = snippet[:100] + "..."
		}
		lines = append(lines,
			fmt.Sprintf("- Note: %q (note_id: %q)", note.Title, note.ID),
			fmt.Sprintf("  Notebook: %q (notebook_id: %q)", folderTitle, note.ParentID),
			fmt.Sprintf("  Updated: %s", formatTime(note.UpdatedTime)),
		)
		if snippet != "" {
			lines = append(lines, "  Snippet: "+snippet)
		}
		lines = append(lines,
			fmt.Sprintf("  To read this note: read_note note_id=%q", note.ID),
			fmt.Sprintf("  To read this notebook: read_notebook notebook_id=%q", note.ParentID),
			"",
		)
	}
	return strings.Join(lines, "\n")
}

func formatNotebook(folder joplinapi.Item, notes []joplinapi.Item) string {
	if len(notes) == 0 {
		return fmt.Sprintf("Notebook %q (notebook_id: %q) is empty.\n\nTry another notebook ID or use list_notebooks to see all available notebooks.", folder.Title, folder.ID)
	}
	sort.Slice(notes, func(a int, b int) bool {
		return notes[a].UpdatedTime > notes[b].UpdatedTime
	})
	lines := []string{
		fmt.Sprintf("# Notebook: %q (notebook_id: %q)", folder.Title, folder.ID),
		fmt.Sprintf("Contains %d notes:\n", len(notes)),
		fmt.Sprintf("NOTE: This is showing the contents of notebook %q, not a specific note.\n", folder.Title),
	}
	if len(notes) > 1 {
		ids := []string{}
		for _, note := range notes {
			ids = append(ids, fmt.Sprintf("%q", note.ID))
		}
		lines = append(lines, fmt.Sprintf("TIP: To read all %d notes at once, use:\nread_multinote note_ids=[%s]\n", len(notes), strings.Join(ids, ",")))
	}
	for _, note := range notes {
		prefix := "- Note:"
		if note.IsTodo != 0 {
			prefix = "- ☐ Note:"
			if note.TodoCompleted != 0 {
				prefix = "- Completed Note:"
			}
		}
		lines = append(lines,
			fmt.Sprintf("%s %q (note_id: %q)", prefix, note.Title, note.ID),
			fmt.Sprintf("  Updated: %s", formatTime(note.UpdatedTime)),
			fmt.Sprintf("  To read this note: read_note note_id=%q", note.ID),
			"",
		)
	}
	return strings.Join(lines, "\n")
}

func formatNotebookSync(folder syncfolder.Item, notes []syncfolder.Item) string {
	apiNotes := make([]joplinapi.Item, 0, len(notes))
	for _, note := range notes {
		apiNotes = append(apiNotes, syncToAPI(note))
	}
	return formatNotebook(syncToAPI(folder), apiNotes)
}

func formatNote(note joplinapi.Item, notebook string) string {
	lines := []string{
		fmt.Sprintf("# Note: %q", note.Title),
		"Note ID: " + note.ID,
		"Notebook: " + notebook,
	}
	if note.IsTodo != 0 {
		status := "Not completed"
		if note.TodoCompleted != 0 {
			status = "Completed"
		}
		lines = append(lines, "Status: "+status)
		if note.TodoDue != 0 {
			lines = append(lines, "Due: "+formatTime(note.TodoDue))
		}
	}
	lines = append(lines,
		"Created: "+formatTime(note.CreatedTime),
		"Updated: "+formatTime(note.UpdatedTime),
		"\n---\n",
		firstNonEmpty(note.Body, "(This note has no content)"),
		"\n---\n",
		"Related commands:",
		fmt.Sprintf("- To view the notebook containing this note: read_notebook notebook_id=%q", note.ParentID),
		"- To search for more notes: search_notes query=\"your search term\"",
	)
	return strings.Join(lines, "\n")
}

func formatNoteSync(note syncfolder.Item, notebook string) string {
	return formatNote(syncToAPI(note), notebook)
}

func formatAllNotes(notes []joplinapi.Item, hasMore bool, args GetAllNotesArgs) string {
	if len(notes) == 0 {
		if args.FolderID != "" {
			return fmt.Sprintf("No notes found in folder %s\n\nSuggestions:\n- Create a new note: create_note title=\"my note\"\n- Search for notes: search_notes query=\"search term\"\n- List all folders: list_notebooks", args.FolderID)
		}
		return "No notes found\n\nSuggestions:\n- Create a new note: create_note title=\"my note\"\n- Search for notes: search_notes query=\"search term\"\n- List all folders: list_notebooks"
	}
	lines := []string{}
	if args.FolderID != "" {
		lines = append(lines, fmt.Sprintf("Notes in folder %s (%d)", args.FolderID, len(notes)))
	} else {
		lines = append(lines, fmt.Sprintf("All Notes (%d)", len(notes)))
	}
	for index, note := range notes {
		entry := []string{
			fmt.Sprintf("%d. %q", index+1, note.Title),
			"   ID: " + note.ID,
		}
		if args.FolderID == "" && note.ParentID != "" {
			entry = append(entry, "   Folder: "+note.ParentID)
		}
		if note.IsTodo != 0 {
			status := "Not completed"
			if note.TodoCompleted != 0 {
				status = "Completed"
			}
			entry = append(entry, "   Todo: "+status)
		}
		entry = append(entry, "   Updated: "+formatTime(note.UpdatedTime))
		lines = append(lines, strings.Join(entry, "\n"))
	}
	if hasMore {
		lines = append(lines, "", "Pagination: More notes are available; increase page.")
	}
	return strings.Join(lines, "\n\n")
}

func formatTime(ms int64) string {
	if ms <= 0 {
		return "Unknown"
	}
	return time.UnixMilli(ms).Format(time.RFC3339)
}

func sortTitle(title string) string {
	return strings.ToLower(strings.ReplaceAll(title, "[", "@"))
}
