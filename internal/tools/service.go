package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/config"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/hints"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/joplinapi"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/runtime"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/syncfolder"
)

// Service implements Joplin MCP tool behavior.
type Service struct {
	config *config.Manager
	index  *syncfolder.Index
}

// NewService creates a Service.
func NewService(manager *config.Manager) *Service {
	cfg := manager.Get()
	return &Service{
		config: manager,
		index:  syncfolder.NewIndex(cfg.JoplinSyncFolderPath),
	}
}

// ListNotebooksArgs contains list_notebooks parameters.
type ListNotebooksArgs struct {
	FolderSyncPath string
	MakeDefault    bool
}

// ReadArgs contains common read-tool source parameters.
type ReadArgs struct {
	JoplinAppPath      string
	MakeDefaultAppPath bool
	UseSyncFolder      bool
}

// SearchArgs contains search_notes parameters.
type SearchArgs struct {
	Query         string
	UseSyncFolder bool
}

// ListNotebooks lists notebooks from sync folder first, with API fallback.
func (s *Service) ListNotebooks(ctx context.Context, args ListNotebooksArgs) string {
	if strings.TrimSpace(args.FolderSyncPath) != "" {
		if args.MakeDefault {
			if err := s.config.Update(func(cfg *config.Config) {
				cfg.JoplinSyncFolderPath = args.FolderSyncPath
			}); err != nil {
				return hints.WrapRuntimeError("save sync folder path", err, s.config.Path())
			}
		}
		if text, ok := s.listNotebooksSync(ctx, args.FolderSyncPath); ok {
			return text
		}
	}
	cfg := s.config.Get()
	if strings.TrimSpace(cfg.JoplinSyncFolderPath) != "" {
		if text, ok := s.listNotebooksSync(ctx, cfg.JoplinSyncFolderPath); ok {
			return text
		}
	}
	return s.listNotebooksAPI(ctx)
}

// SearchNotes searches notes.
func (s *Service) SearchNotes(ctx context.Context, args SearchArgs) string {
	if strings.TrimSpace(args.Query) == "" {
		return "Please provide a search query."
	}
	if args.UseSyncFolder {
		if text, ok := s.searchNotesSync(ctx, args.Query); ok {
			return text
		}
		return hints.MissingPrerequisite("sync folder search requested but no readable sync folder is configured", s.config.Path())
	}
	if text, ok := s.searchNotesSync(ctx, args.Query); ok {
		return text
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("search notes", err, s.config.Path())
	}
	query := url.Values{}
	query.Set("query", args.Query)
	query.Set("fields", "id,title,body,parent_id,updated_time")
	var page joplinapi.Page
	if err := client.Get(ctx, "/search", query, &page); err != nil {
		return hints.WrapRuntimeError("search notes", err, s.config.Path())
	}
	folders, _ := client.GetAll(ctx, "/folders", url.Values{"fields": []string{"id,title"}})
	return formatSearchResults(args.Query, page.Items, folders)
}

// ReadNotebook reads a notebook by ID.
func (s *Service) ReadNotebook(ctx context.Context, notebookID string, args ReadArgs) string {
	if err := validateID(notebookID, "notebook ID"); err != nil {
		return err.Error()
	}
	if err := s.persistAppPath(args); err != nil {
		return hints.WrapRuntimeError("save Joplin app path", err, s.config.Path())
	}
	if args.UseSyncFolder {
		if text, ok := s.readNotebookSync(ctx, notebookID); ok {
			return text
		}
		return hints.MissingPrerequisite("sync folder read requested but notebook was not available from sync folder", s.config.Path())
	}
	if text, ok := s.readNotebookSync(ctx, notebookID); ok {
		return text
	}
	client, err := s.apiClient(ctx, args)
	if err != nil {
		return hints.WrapRuntimeError("read notebook", err, s.config.Path())
	}
	var folder joplinapi.Item
	if err := client.Get(ctx, "/folders/"+notebookID, url.Values{"fields": []string{"id,title,parent_id"}}, &folder); err != nil {
		return hints.WrapRuntimeError("read notebook", err, s.config.Path())
	}
	var page joplinapi.Page
	if err := client.Get(ctx, "/folders/"+notebookID+"/notes", url.Values{"fields": []string{"id,title,updated_time,is_todo,todo_completed"}}, &page); err != nil {
		return hints.WrapRuntimeError("read notebook", err, s.config.Path())
	}
	return formatNotebook(folder, page.Items)
}

// ReadNote reads one or more notes by ID. The noteID parameter accepts a
// single ID or comma-separated IDs (e.g. "id1,id2,id3").
func (s *Service) ReadNote(ctx context.Context, noteID string, args ReadArgs) string {
	if err := s.persistAppPath(args); err != nil {
		return hints.WrapRuntimeError("save Joplin app path", err, s.config.Path())
	}

	ids := splitIDs(noteID)
	if len(ids) == 0 {
		return "Error: note_id must not be empty"
	}
	if len(ids) == 1 {
		return s.readSingleNote(ctx, ids[0], args)
	}

	// Multi-note path.
	lines := []string{fmt.Sprintf("# Reading %d notes\n", len(ids))}
	success := 0
	for index, id := range ids {
		lines = append(lines, fmt.Sprintf("## Note %d of %d (ID: %s)\n", index+1, len(ids), id))
		text := s.readSingleNote(ctx, id, args)
		if strings.HasPrefix(text, "# Note:") {
			success++
		}
		lines = append(lines, text, "")
	}
	lines = append(lines, "# Summary", fmt.Sprintf("Total notes requested: %d", len(ids)), fmt.Sprintf("Successfully retrieved: %d", success))
	return strings.Join(lines, "\n")
}

// readSingleNote reads a single note by ID.
func (s *Service) readSingleNote(ctx context.Context, noteID string, args ReadArgs) string {
	if err := validateID(noteID, "note ID"); err != nil {
		return err.Error()
	}
	if args.UseSyncFolder {
		if text, ok := s.readNoteSync(ctx, noteID); ok {
			return text
		}
		return hints.MissingPrerequisite("sync folder read requested but note was not available from sync folder", s.config.Path())
	}
	if text, ok := s.readNoteSync(ctx, noteID); ok {
		return text
	}
	client, err := s.apiClient(ctx, args)
	if err != nil {
		return hints.WrapRuntimeError("read note", err, s.config.Path())
	}
	var note joplinapi.Item
	if err := client.Get(ctx, "/notes/"+noteID, url.Values{"fields": []string{"id,title,body,parent_id,created_time,updated_time,is_todo,todo_completed,todo_due"}}, &note); err != nil {
		return hints.WrapRuntimeError("read note", err, s.config.Path())
	}
	notebook := s.apiFolderTitle(ctx, client, note.ParentID)
	return formatNote(note, notebook)
}

// CreateNote creates a note through the API.
func (s *Service) CreateNote(ctx context.Context, title string, body string, parentID string, isTodo bool, hasIsTodo bool, todoDue int64) string {
	if err := validateTitle(title); err != nil {
		return "Error: " + err.Error()
	}
	request := map[string]interface{}{"title": strings.TrimSpace(title)}
	if body != "" {
		request["body"] = body
	}
	if parentID != "" {
		if err := validateID(parentID, "notebook ID"); err != nil {
			return "Error: " + err.Error()
		}
		request["parent_id"] = parentID
	}
	if hasIsTodo {
		if isTodo {
			request["is_todo"] = 1
		} else {
			request["is_todo"] = 0
		}
	}
	if todoDue > 0 {
		request["todo_due"] = todoDue
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("create note", err, s.config.Path())
	}
	var created joplinapi.Item
	if err := client.Post(ctx, "/notes", request, &created); err != nil {
		return hints.WrapRuntimeError("create note", err, s.config.Path())
	}
	return fmt.Sprintf("Successfully created note %q\nNote ID: %s\nNotebook ID: %s\nCreated: %s", created.Title, created.ID, created.ParentID, formatTime(created.CreatedTime))
}

// EditNote performs a differential text replacement on an existing note.
// It reads the current body, matches old_string, replaces with new_string,
// and writes the modified body back via the API.
func (s *Service) EditNote(ctx context.Context, noteID string, oldString string, newString string, replaceAll bool) string {
	if err := validateID(noteID, "note ID"); err != nil {
		return "Error: " + err.Error()
	}
	if oldString == newString {
		return "Error: old_string and new_string are identical; no change needed."
	}

	// Read current note body.
	var body string
	if note, ok := s.readNoteBodySync(ctx, noteID); ok {
		body = note
	} else {
		client, err := s.apiClient(ctx, ReadArgs{})
		if err != nil {
			return hints.WrapRuntimeError("edit note (read)", err, s.config.Path())
		}
		var note joplinapi.Item
		if err := client.Get(ctx, "/notes/"+noteID, url.Values{"fields": []string{"id,body"}}, &note); err != nil {
			return hints.WrapRuntimeError("edit note (read)", err, s.config.Path())
		}
		body = note.Body
	}

	// Perform replacement.
	count := strings.Count(body, oldString)
	if count == 0 {
		return fmt.Sprintf("Error: old_string not found in note %s", noteID)
	}
	if !replaceAll && count > 1 {
		return fmt.Sprintf("Error: old_string found %d times in note %s. Set replace_all to true if you want to replace all occurrences, or provide a more specific old_string that matches uniquely.", count, noteID)
	}

	newBody := strings.Replace(body, oldString, newString, 1)
	if replaceAll {
		newBody = strings.ReplaceAll(body, oldString, newString)
	}

	// Write modified body back.
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("edit note (write)", err, s.config.Path())
	}
	var updated joplinapi.Item
	if err := client.Put(ctx, "/notes/"+noteID, map[string]interface{}{"body": newBody}, &updated); err != nil {
		return hints.WrapRuntimeError("edit note (write)", err, s.config.Path())
	}

	replaced := count
	if !replaceAll {
		replaced = 1
	}
	return fmt.Sprintf("Successfully edited note %q\nNote ID: %s\nReplaced %d occurrence(s)\nLast updated: %s", updated.Title, updated.ID, replaced, formatTime(updated.UpdatedTime))
}

// readNoteBodySync returns the note body from the sync folder fast-path.
func (s *Service) readNoteBodySync(ctx context.Context, noteID string) (string, bool) {
	_ = ctx
	if !s.prepareSyncRoot("") {
		return "", false
	}
	note, ok := s.index.NoteFromFile(noteID)
	if !ok {
		note, ok = s.index.Note(noteID)
	}
	if !ok {
		return "", false
	}
	return note.Body, true
}

// UpdateNote updates a note through the API.
func (s *Service) UpdateNote(ctx context.Context, noteID string, request map[string]interface{}) string {
	if err := validateID(noteID, "note ID"); err != nil {
		return "Error: " + err.Error()
	}
	if len(request) == 0 {
		return "Error: At least one property must be provided for update."
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("update note", err, s.config.Path())
	}
	var updated joplinapi.Item
	if err := client.Put(ctx, "/notes/"+noteID, request, &updated); err != nil {
		return hints.WrapRuntimeError("update note", err, s.config.Path())
	}
	return fmt.Sprintf("Successfully updated note %q\nNote ID: %s\nLast updated: %s", updated.Title, updated.ID, formatTime(updated.UpdatedTime))
}

// DeleteNote deletes a note through the API.
func (s *Service) DeleteNote(ctx context.Context, noteID string) string {
	if err := validateID(noteID, "note ID"); err != nil {
		return "Error: " + err.Error()
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("delete note", err, s.config.Path())
	}
	if err := client.Delete(ctx, "/notes/"+noteID); err != nil {
		return hints.WrapRuntimeError("delete note", err, s.config.Path())
	}
	return fmt.Sprintf("Successfully moved note %s to trash", noteID)
}

// CreateFolder creates a folder through the API.
func (s *Service) CreateFolder(ctx context.Context, title string, parentID string) string {
	if err := validateTitle(title); err != nil {
		return "Error: " + err.Error()
	}
	request := map[string]interface{}{"title": strings.TrimSpace(title)}
	if parentID != "" {
		if err := validateID(parentID, "parent folder ID"); err != nil {
			return "Error: " + err.Error()
		}
		request["parent_id"] = parentID
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("create folder", err, s.config.Path())
	}
	var created joplinapi.Item
	if err := client.Post(ctx, "/folders", request, &created); err != nil {
		return hints.WrapRuntimeError("create folder", err, s.config.Path())
	}
	return fmt.Sprintf("Successfully created folder %q\nFolder ID: %s\nLocation: %s", created.Title, created.ID, firstNonEmpty(created.ParentID, "Root level"))
}

// UpdateFolder updates a folder through the API.
func (s *Service) UpdateFolder(ctx context.Context, folderID string, request map[string]interface{}) string {
	if err := validateID(folderID, "folder ID"); err != nil {
		return "Error: " + err.Error()
	}
	if len(request) == 0 {
		return "Error: At least one property must be provided for update."
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("update folder", err, s.config.Path())
	}
	var updated joplinapi.Item
	if err := client.Put(ctx, "/folders/"+folderID, request, &updated); err != nil {
		return hints.WrapRuntimeError("update folder", err, s.config.Path())
	}
	return fmt.Sprintf("Successfully updated folder %q\nFolder ID: %s\nLast updated: %s", updated.Title, updated.ID, formatTime(updated.UpdatedTime))
}

// DeleteFolder deletes a folder through the API.
func (s *Service) DeleteFolder(ctx context.Context, folderID string) string {
	if err := validateID(folderID, "folder ID"); err != nil {
		return "Error: " + err.Error()
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("delete folder", err, s.config.Path())
	}
	if err := client.Delete(ctx, "/folders/"+folderID); err != nil {
		return hints.WrapRuntimeError("delete folder", err, s.config.Path())
	}
	return fmt.Sprintf("Successfully moved folder %s to trash", folderID)
}

// GetFolder gets folder details from sync folder first, with API fallback.
func (s *Service) GetFolder(ctx context.Context, folderID string, useSyncFolder bool) string {
	if err := validateID(folderID, "folder ID"); err != nil {
		return "Error: " + err.Error()
	}
	if useSyncFolder {
		if text, ok := s.getFolderSync(ctx, folderID); ok {
			return text
		}
		return hints.MissingPrerequisite("sync folder folder lookup requested but unavailable", s.config.Path())
	}
	if text, ok := s.getFolderSync(ctx, folderID); ok {
		return text
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("get folder", err, s.config.Path())
	}
	var folder joplinapi.Item
	if err := client.Get(ctx, "/folders/"+folderID, url.Values{"fields": []string{"id,title,parent_id,created_time,updated_time"}}, &folder); err != nil {
		return hints.WrapRuntimeError("get folder", err, s.config.Path())
	}
	return fmt.Sprintf("Folder: %q\nID: %s\nParent: %s\nCreated: %s\nUpdated: %s", folder.Title, folder.ID, firstNonEmpty(folder.ParentID, "Root level"), formatTime(folder.CreatedTime), formatTime(folder.UpdatedTime))
}

// ClipFromURL clips a webpage into Joplin through the API.
func (s *Service) ClipFromURL(ctx context.Context, rawURL string, notebookID string, tags string, title string) string {
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "Error: url must be an absolute URL."
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "Error: " + err.Error()
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 JoplinMCPGo/1.0")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return hints.WrapRuntimeError("fetch URL", err, s.config.Path())
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("Error: URL returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return hints.WrapRuntimeError("read URL", err, s.config.Path())
	}
	html := string(data)
	noteTitle := strings.TrimSpace(title)
	if noteTitle == "" {
		noteTitle = extractTitle(html)
	}
	if noteTitle == "" {
		noteTitle = "Clipped Note"
	}
	request := map[string]interface{}{
		"title":      noteTitle,
		"body_html":  html,
		"source_url": rawURL,
		"convert_to": "markdown",
	}
	if notebookID != "" {
		request["parent_id"] = notebookID
	}
	if tags != "" {
		request["tags"] = tags
	}
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("clip URL", err, s.config.Path())
	}
	var created joplinapi.Item
	if err := client.Post(ctx, "/notes", request, &created); err != nil {
		return hints.WrapRuntimeError("clip URL", err, s.config.Path())
	}
	return fmt.Sprintf("Successfully clipped %q to Joplin!\nNote ID: %s\nView Note: joplin://x-callback-url/openNote?id=%s", noteTitle, created.ID, created.ID)
}

func (s *Service) apiClient(ctx context.Context, args ReadArgs) (*joplinapi.Client, error) {
	cfg := s.config.Get()
	appPath := firstNonEmpty(args.JoplinAppPath, cfg.JoplinAppPath)
	if appPath != "" {
		launchCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_ = runtime.LaunchJoplin(launchCtx, appPath)
		cancel()
	}
	_, _ = runtime.FindJoplinPID(ctx)
	baseURL := joplinapi.DiscoverBaseURL(ctx, cfg.JoplinAPIBaseURL)
	client := joplinapi.New(baseURL, cfg.Token())
	if strings.TrimSpace(cfg.Token()) == "" {
		return client, errors.New("Joplin API token is missing")
	}
	return client, nil
}

func (s *Service) persistAppPath(args ReadArgs) error {
	if strings.TrimSpace(args.JoplinAppPath) == "" || !args.MakeDefaultAppPath {
		return nil
	}
	return s.config.Update(func(cfg *config.Config) {
		cfg.JoplinAppPath = args.JoplinAppPath
	})
}

func (s *Service) refreshSync(ctx context.Context, explicit string) bool {
	cfg := s.config.Get()
	root := firstNonEmpty(explicit, cfg.JoplinSyncFolderPath)
	if strings.TrimSpace(root) == "" {
		return false
	}
	s.index.SetRoot(root)
	return s.index.Refresh(ctx) == nil
}

func (s *Service) listNotebooksSync(ctx context.Context, path string) (string, bool) {
	if !s.refreshSync(ctx, path) {
		return "", false
	}
	return formatNotebookTree(s.index.Folders()), true
}

func (s *Service) listNotebooksAPI(ctx context.Context) string {
	client, err := s.apiClient(ctx, ReadArgs{})
	if err != nil {
		return hints.WrapRuntimeError("list notebooks", err, s.config.Path())
	}
	folders, err := client.GetAll(ctx, "/folders", url.Values{"fields": []string{"id,title,parent_id"}})
	if err != nil {
		return hints.WrapRuntimeError("list notebooks", err, s.config.Path())
	}
	syncFolders := make([]syncfolder.Item, 0, len(folders))
	for _, folder := range folders {
		syncFolders = append(syncFolders, syncfolder.Item{
			ID:       folder.ID,
			Title:    folder.Title,
			ParentID: folder.ParentID,
		})
	}
	return formatNotebookTree(syncFolders)
}

func (s *Service) searchNotesSync(ctx context.Context, query string) (string, bool) {
	if !s.refreshSync(ctx, "") {
		return "", false
	}
	lower := strings.ToLower(query)
	matches := []syncfolder.Item{}
	for _, note := range s.index.Notes() {
		if strings.Contains(strings.ToLower(note.Title), lower) || strings.Contains(strings.ToLower(note.Body), lower) {
			matches = append(matches, note)
		}
	}
	return formatSearchSync(query, matches, s.index.Folders()), true
}

func (s *Service) readNotebookSync(ctx context.Context, notebookID string) (string, bool) {
	if !s.refreshSync(ctx, "") {
		return "", false
	}
	folder, ok := s.index.Folder(notebookID)
	if !ok {
		return "", false
	}
	notes := []syncfolder.Item{}
	for _, note := range s.index.Notes() {
		if note.ParentID == notebookID {
			notes = append(notes, note)
		}
	}
	return formatNotebookSync(folder, notes), true
}

func (s *Service) readNoteSync(ctx context.Context, noteID string) (string, bool) {
	_ = ctx
	if !s.prepareSyncRoot("") {
		return "", false
	}

	// Fast path: try direct file read first (no walk, no lock held).
	note, ok := s.index.NoteFromFile(noteID)
	if !ok {
		// Fall back to in-memory map.
		note, ok = s.index.Note(noteID)
	}
	if !ok {
		return "", false
	}

	// Kick async refresh in the background to keep the map warm.
	s.index.RefreshAsync()

	notebook := "Unknown notebook"
	if note.ParentID != "" {
		if folder, ok := s.index.Folder(note.ParentID); ok {
			notebook = fmt.Sprintf("%q (notebook_id: %q)", folder.Title, folder.ID)
		} else if folder, ok := s.index.FolderFromFile(note.ParentID); ok {
			notebook = fmt.Sprintf("%q (notebook_id: %q)", folder.Title, folder.ID)
		}
	}
	return formatNoteSync(note, notebook), true
}

func (s *Service) prepareSyncRoot(explicit string) bool {
	cfg := s.config.Get()
	root := firstNonEmpty(explicit, cfg.JoplinSyncFolderPath)
	if strings.TrimSpace(root) == "" {
		return false
	}
	s.index.SetRoot(root)
	return true
}

func (s *Service) getFolderSync(ctx context.Context, folderID string) (string, bool) {
	if !s.refreshSync(ctx, "") {
		return "", false
	}
	folder, ok := s.index.Folder(folderID)
	if !ok {
		return "", false
	}
	notes := 0
	subfolders := 0
	for _, note := range s.index.Notes() {
		if note.ParentID == folderID {
			notes++
		}
	}
	for _, candidate := range s.index.Folders() {
		if candidate.ParentID == folderID {
			subfolders++
		}
	}
	return fmt.Sprintf("Folder: %q\nID: %s\nParent: %s\nCreated: %s\nUpdated: %s\nNotes: %d\nSub-folders: %d", folder.Title, folder.ID, firstNonEmpty(folder.ParentID, "Root level"), formatTime(folder.CreatedTime), formatTime(folder.UpdatedTime), notes, subfolders), true
}

func (s *Service) apiFolderTitle(ctx context.Context, client *joplinapi.Client, folderID string) string {
	if folderID == "" {
		return "Unknown notebook"
	}
	var folder joplinapi.Item
	err := client.Get(ctx, "/folders/"+folderID, url.Values{"fields": []string{"id,title"}}, &folder)
	if err != nil || folder.Title == "" {
		return "Unknown notebook"
	}
	return fmt.Sprintf("%q (notebook_id: %q)", folder.Title, folderID)
}

func syncToAPI(item syncfolder.Item) joplinapi.Item {
	return joplinapi.Item{
		ID:            item.ID,
		Title:         item.Title,
		Body:          item.Body,
		ParentID:      item.ParentID,
		CreatedTime:   item.CreatedTime,
		UpdatedTime:   item.UpdatedTime,
		IsTodo:        item.IsTodo,
		TodoCompleted: item.TodoCompleted,
		TodoDue:       item.TodoDue,
	}
}

func validateID(id string, name string) error {
	matched, _ := regexp.MatchString(`^[a-fA-F0-9]{32}$`, id)
	if !matched {
		return fmt.Errorf(`%s must be a 32-character hexadecimal string. Use search_notes or list_notebooks to find IDs`, name)
	}
	return nil
}

// splitIDs splits a comma-separated ID string into trimmed individual IDs.
func splitIDs(raw string) []string {
	parts := strings.Split(raw, ",")
	ids := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			ids = append(ids, p)
		}
	}
	return ids
}

func validateTitle(title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return errors.New("title is required and cannot be empty")
	}
	if len(title) > 255 {
		return errors.New("title cannot exceed 255 characters")
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func extractTitle(html string) string {
	match := regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`).FindStringSubmatch(html)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(match[1], "\n", " "))
}
