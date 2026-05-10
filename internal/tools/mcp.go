package tools

import (
	"context"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Register adds all Joplin tools to an MCP server.
func Register(s *server.MCPServer, service *Service) {
	readOptions := []mcp.ToolOption{
		mcp.WithString("joplin_app_path", mcp.Description("Optional Joplin executable path to launch if API access is required")),
		mcp.WithBoolean("make_default_app_path", mcp.Description("Persist joplin_app_path to the config file")),
		mcp.WithBoolean("use_sync_folder", mcp.Description("Require sync-folder reads and do not fall back to the API")),
	}

	s.AddTool(mcp.NewTool("list_notebooks",
		mcp.WithDescription("Retrieve the complete notebook hierarchy from Joplin sync folder or API"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithString("folder_sync_path", mcp.Description("Optional explicit Joplin sync folder path")),
		mcp.WithBoolean("make_default_path", mcp.Description("Persist folder_sync_path to the config file")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return text(service.ListNotebooks(ctx, ListNotebooksArgs{
			FolderSyncPath: request.GetString("folder_sync_path", ""),
			MakeDefault:    request.GetBool("make_default_path", false),
		})), nil
	})

	s.AddTool(mcp.NewTool("search_notes",
		mcp.WithDescription("Search for notes in Joplin and return matching notebooks"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query")),
		mcp.WithBoolean("use_sync_folder", mcp.Description("Require sync-folder search and do not fall back to the API")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		query, err := request.RequireString("query")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.SearchNotes(ctx, SearchArgs{
			Query:         query,
			UseSyncFolder: request.GetBool("use_sync_folder", false),
		})), nil
	})

	s.AddTool(mcp.NewTool("read_notebook",
		append([]mcp.ToolOption{
			mcp.WithDescription("Read the contents of a specific notebook"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithString("notebook_id", mcp.Required(), mcp.Description("Notebook ID")),
		}, readOptions...)...,
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("notebook_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.ReadNotebook(ctx, id, readArgs(request))), nil
	})

	s.AddTool(mcp.NewTool("read_note",
		append([]mcp.ToolOption{
			mcp.WithDescription("Read the full content of a specific note"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithString("note_id", mcp.Required(), mcp.Description("Note ID")),
		}, readOptions...)...,
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("note_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.ReadNote(ctx, id, readArgs(request))), nil
	})

	s.AddTool(mcp.NewTool("read_multinote",
		append([]mcp.ToolOption{
			mcp.WithDescription("Read the full content of multiple notes at once"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithArray("note_ids", mcp.Required(), mcp.Description("Note IDs"), mcp.WithStringItems()),
		}, readOptions...)...,
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		ids, err := request.RequireStringSlice("note_ids")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.ReadMultiNote(ctx, ids, readArgs(request))), nil
	})

	s.AddTool(mcp.NewTool("create_note",
		mcp.WithDescription("Create a new note with optional Markdown content, notebook assignment, and todo properties"),
		mcp.WithString("title", mcp.Required(), mcp.Description("Note title")),
		mcp.WithString("body", mcp.Description("Markdown body")),
		mcp.WithString("parent_id", mcp.Description("Notebook ID")),
		mcp.WithBoolean("is_todo", mcp.Description("Create as todo")),
		mcp.WithNumber("todo_due", mcp.Description("Todo due timestamp in Unix milliseconds")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		title, err := request.RequireString("title")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		_, hasIsTodo := request.GetArguments()["is_todo"]
		return text(service.CreateNote(ctx, title, request.GetString("body", ""), request.GetString("parent_id", ""), request.GetBool("is_todo", false), hasIsTodo, int64(request.GetFloat("todo_due", 0)))), nil
	})

	s.AddTool(mcp.NewTool("update_note",
		mcp.WithDescription("Update an existing note's title, content, notebook, or todo properties"),
		mcp.WithString("note_id", mcp.Required(), mcp.Description("Note ID")),
		mcp.WithString("title", mcp.Description("New title")),
		mcp.WithString("body", mcp.Description("New body")),
		mcp.WithString("parent_id", mcp.Description("New notebook ID")),
		mcp.WithBoolean("is_todo", mcp.Description("Todo flag")),
		mcp.WithBoolean("todo_completed", mcp.Description("Completion flag")),
		mcp.WithNumber("todo_due", mcp.Description("Due timestamp in Unix milliseconds")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("note_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.UpdateNote(ctx, id, updateNoteBody(request))), nil
	})

	s.AddTool(mcp.NewTool("delete_note",
		mcp.WithDescription("Move a note to trash"),
		mcp.WithString("note_id", mcp.Required(), mcp.Description("Note ID")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("note_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.DeleteNote(ctx, id)), nil
	})

	s.AddTool(mcp.NewTool("create_folder",
		mcp.WithDescription("Create a new folder with optional parent folder assignment"),
		mcp.WithString("title", mcp.Required(), mcp.Description("Folder title")),
		mcp.WithString("parent_id", mcp.Description("Parent folder ID")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		title, err := request.RequireString("title")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.CreateFolder(ctx, title, request.GetString("parent_id", ""))), nil
	})

	s.AddTool(mcp.NewTool("update_folder",
		mcp.WithDescription("Update a folder's title or parent folder"),
		mcp.WithString("folder_id", mcp.Required(), mcp.Description("Folder ID")),
		mcp.WithString("title", mcp.Description("New title")),
		mcp.WithString("parent_id", mcp.Description("New parent folder ID")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("folder_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.UpdateFolder(ctx, id, updateFolderBody(request))), nil
	})

	s.AddTool(mcp.NewTool("delete_folder",
		mcp.WithDescription("Move a folder and all contents to trash"),
		mcp.WithString("folder_id", mcp.Required(), mcp.Description("Folder ID")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("folder_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.DeleteFolder(ctx, id)), nil
	})

	s.AddTool(mcp.NewTool("get_all_notes",
		mcp.WithDescription("Get all notes with optional folder filtering, pagination, and sorting"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithString("folder_id", mcp.Description("Optional folder ID")),
		mcp.WithNumber("page", mcp.Description("Page number")),
		mcp.WithNumber("limit", mcp.Description("Page size")),
		mcp.WithString("order_by", mcp.Description("Sort field")),
		mcp.WithString("order_dir", mcp.Description("ASC or DESC")),
		mcp.WithBoolean("use_sync_folder", mcp.Description("Require sync-folder listing")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return text(service.GetAllNotes(ctx, GetAllNotesArgs{
			FolderID:      request.GetString("folder_id", ""),
			Page:          int(request.GetFloat("page", 0)),
			Limit:         int(request.GetFloat("limit", 0)),
			OrderBy:       request.GetString("order_by", ""),
			OrderDir:      request.GetString("order_dir", ""),
			UseSyncFolder: request.GetBool("use_sync_folder", false),
		})), nil
	})

	s.AddTool(mcp.NewTool("get_folder",
		mcp.WithDescription("Get detailed information about a specific folder"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithString("folder_id", mcp.Required(), mcp.Description("Folder ID")),
		mcp.WithBoolean("use_sync_folder", mcp.Description("Require sync-folder lookup")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("folder_id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.GetFolder(ctx, id, request.GetBool("use_sync_folder", false))), nil
	})

	s.AddTool(mcp.NewTool("clip_from_url",
		mcp.WithDescription("Fetch a URL, convert its HTML through Joplin, and save it as a note"),
		mcp.WithString("url", mcp.Required(), mcp.Description("URL to clip")),
		mcp.WithString("notebook_id", mcp.Description("Target notebook ID")),
		mcp.WithString("tags", mcp.Description("Comma-separated tags")),
		mcp.WithString("title", mcp.Description("Override note title")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rawURL, err := request.RequireString("url")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return text(service.ClipFromURL(ctx, rawURL, request.GetString("notebook_id", ""), request.GetString("tags", ""), request.GetString("title", ""))), nil
	})
}

func text(value string) *mcp.CallToolResult {
	return mcp.NewToolResultText(value)
}

func readArgs(request mcp.CallToolRequest) ReadArgs {
	return ReadArgs{
		JoplinAppPath:      request.GetString("joplin_app_path", ""),
		MakeDefaultAppPath: request.GetBool("make_default_app_path", false),
		UseSyncFolder:      request.GetBool("use_sync_folder", false),
	}
}

func updateNoteBody(request mcp.CallToolRequest) map[string]interface{} {
	body := map[string]interface{}{}
	args := request.GetArguments()
	if value := request.GetString("title", ""); value != "" {
		body["title"] = value
	}
	if _, ok := args["body"]; ok {
		body["body"] = request.GetString("body", "")
	}
	if value := request.GetString("parent_id", ""); value != "" {
		body["parent_id"] = value
	}
	if _, ok := args["is_todo"]; ok {
		if request.GetBool("is_todo", false) {
			body["is_todo"] = 1
		} else {
			body["is_todo"] = 0
		}
	}
	if _, ok := args["todo_completed"]; ok {
		if request.GetBool("todo_completed", false) {
			body["todo_completed"] = mcpNow()
		} else {
			body["todo_completed"] = 0
		}
	}
	if value := request.GetFloat("todo_due", 0); value > 0 {
		body["todo_due"] = int64(value)
	}
	return body
}

func updateFolderBody(request mcp.CallToolRequest) map[string]interface{} {
	body := map[string]interface{}{}
	if value := request.GetString("title", ""); value != "" {
		body["title"] = value
	}
	if value := request.GetString("parent_id", ""); value != "" {
		body["parent_id"] = value
	}
	return body
}

func mcpNow() int64 {
	return time.Now().UnixMilli()
}
