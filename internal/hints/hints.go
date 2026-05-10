package hints

import (
	"fmt"
	"strings"
)

// MissingPrerequisite formats actionable setup guidance for tool errors.
func MissingPrerequisite(reason string, configPath string) string {
	lines := []string{
		"Error: " + strings.TrimSpace(reason),
		"",
		"Can be any of the following:",
		"- Missing sync folder path: pass folder_sync_path to list_notebooks, set make_default_path=true, or set joplin_sync_folder_path in " + configPath + ".",
		"- Missing Joplin app path: pass joplin_app_path to read tools, set make_default_app_path=true, or set joplin_app_path in " + configPath + ".",
		"- Missing API token: set joplin_api_token in " + configPath + " or run `joplin-mcp set-token <token>`.",
		"- Missing or stopped Web Clipper service: enable Tools > Options > Web Clipper in Joplin Desktop.",
		"- Generate a Web Clipper token in Joplin Desktop under Tools > Options > Web Clipper > Authorization token.",
		"- Set up a sync folder in Joplin Desktop via Synchronisation target = File system, then copy the filesystem path into this server config.",
	}
	return strings.Join(lines, "\n")
}

// WrapRuntimeError adds setup guidance to an unexpected runtime failure.
func WrapRuntimeError(action string, err error, configPath string) string {
	if err == nil {
		return MissingPrerequisite(action+" failed", configPath)
	}
	return MissingPrerequisite(fmt.Sprintf("%s failed: %v", action, err), configPath)
}
