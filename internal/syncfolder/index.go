package syncfolder

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	typeNote   = "1"
	typeFolder = "2"
)

// Item is a parsed Joplin sync target item.
type Item struct {
	ID              string
	Title           string
	Body            string
	ParentID        string
	Type            string
	CreatedTime     int64
	UpdatedTime     int64
	UserCreatedTime int64
	UserUpdatedTime int64
	IsTodo          int
	TodoCompleted   int64
	TodoDue         int64
	Metadata        map[string]string
	ModTime         time.Time
}

// Index keeps an ephemeral in-memory cache keyed by item ID.
type Index struct {
	mu      sync.Mutex
	root    string
	items   map[string]Item
	mtimes  map[string]time.Time
	scanned bool
}

// NewIndex creates a sync folder index.
func NewIndex(root string) *Index {
	return &Index{
		root:   root,
		items:  map[string]Item{},
		mtimes: map[string]time.Time{},
	}
}

// SetRoot updates the sync folder root.
func (i *Index) SetRoot(root string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.root == root {
		return
	}
	i.root = root
	i.items = map[string]Item{}
	i.mtimes = map[string]time.Time{}
	i.scanned = false
}

// Refresh scans new and modified item files.
func (i *Index) Refresh(ctx context.Context) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if strings.TrimSpace(i.root) == "" {
		return errors.New("sync folder path is missing")
	}
	info, err := os.Stat(i.root)
	if err != nil {
		return fmt.Errorf("stat sync folder: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("sync folder path is not a directory: %s", i.root)
	}

	seen := map[string]bool{}
	err = filepath.WalkDir(i.root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if entry.IsDir() {
			if entry.Name() == ".resource" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(entry.Name()) != ".md" {
			return nil
		}
		seen[path] = true
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if previous, ok := i.mtimes[path]; ok && previous.Equal(info.ModTime()) {
			return nil
		}
		item, err := parseFile(path)
		if err != nil {
			return nil
		}
		item.ModTime = info.ModTime()
		i.items[item.ID] = item
		i.mtimes[path] = info.ModTime()
		return nil
	})
	if err != nil {
		return err
	}
	for path := range i.mtimes {
		if !seen[path] {
			delete(i.mtimes, path)
		}
	}
	validIDs := map[string]bool{}
	for path := range i.mtimes {
		id := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		validIDs[id] = true
	}
	for id := range i.items {
		if !validIDs[id] {
			delete(i.items, id)
		}
	}
	i.scanned = true
	return nil
}

// Folders returns all parsed folders.
func (i *Index) Folders() []Item {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.itemsByTypeLocked(typeFolder)
}

// Notes returns all parsed notes.
func (i *Index) Notes() []Item {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.itemsByTypeLocked(typeNote)
}

// Note returns one note by ID.
func (i *Index) Note(id string) (Item, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	item, ok := i.items[id]
	return item, ok && item.Type == typeNote
}

// Folder returns one folder by ID.
func (i *Index) Folder(id string) (Item, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	item, ok := i.items[id]
	return item, ok && item.Type == typeFolder
}

func (i *Index) itemsByTypeLocked(itemType string) []Item {
	items := []Item{}
	for _, item := range i.items {
		if item.Type == itemType {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(a int, b int) bool {
		return strings.ToLower(items[a].Title) < strings.ToLower(items[b].Title)
	})
	return items
}

func parseFile(path string) (Item, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Item{}, err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	metaStart := len(lines)
	metadata := map[string]string{}
	for index := len(lines) - 1; index >= 0; index-- {
		line := strings.TrimSpace(lines[index])
		if line == "" {
			if len(metadata) > 0 {
				metaStart = index
				break
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.Contains(strings.TrimSpace(key), " ") {
			if len(metadata) > 0 {
				metaStart = index + 1
			}
			break
		}
		metadata[strings.TrimSpace(key)] = strings.TrimSpace(value)
		metaStart = index
	}
	id := metadata["id"]
	if strings.TrimSpace(id) == "" {
		id = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	item := Item{
		ID:       id,
		Type:     metadata["type_"],
		ParentID: metadata["parent_id"],
		Metadata: metadata,
	}
	contentLines := lines[:metaStart]
	title, body := splitTitleBody(contentLines)
	item.Title = firstNonEmpty(metadata["title"], title)
	item.Body = body
	item.CreatedTime = parseJoplinTime(metadata["created_time"])
	item.UpdatedTime = parseJoplinTime(metadata["updated_time"])
	item.UserCreatedTime = parseJoplinTime(metadata["user_created_time"])
	item.UserUpdatedTime = parseJoplinTime(metadata["user_updated_time"])
	item.IsTodo = parseInt(metadata["is_todo"])
	item.TodoCompleted = parseJoplinTime(metadata["todo_completed"])
	item.TodoDue = parseJoplinTime(metadata["todo_due"])
	if item.Type == "" {
		return Item{}, errors.New("missing type_")
	}
	return item, nil
}

func splitTitleBody(lines []string) (string, string) {
	scanner := bufio.NewScanner(strings.NewReader(strings.Join(lines, "\n")))
	parts := []string{}
	for scanner.Scan() {
		parts = append(parts, scanner.Text())
	}
	for len(parts) > 0 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	if len(parts) == 0 {
		return "", ""
	}
	title := strings.TrimSpace(parts[0])
	bodyStart := 1
	if len(parts) > 1 && strings.TrimSpace(parts[1]) == "" {
		bodyStart = 2
	}
	if bodyStart >= len(parts) {
		return title, ""
	}
	return title, strings.Join(parts[bodyStart:], "\n")
}

func parseJoplinTime(value string) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
		return parsed
	}
	layouts := []string{time.RFC3339Nano, "2006-01-02T15:04:05.000Z", "2006-01-02T15:04:05Z", "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}

func parseInt(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return parsed
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
