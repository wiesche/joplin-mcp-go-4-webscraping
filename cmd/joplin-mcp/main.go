package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/server"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/config"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/tools"
)

func main() {
	var (
		configPath  string
		showHelp    bool
		setToken    string
		setSyncPath string
		setAPIURL   string
		setAPIPort  int
	)

	fs := flag.NewFlagSet("joplin-mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stdout)
	fs.StringVar(&configPath, "config", "", "Path to config file")
	fs.BoolVar(&showHelp, "help", false, "Show help")
	fs.BoolVar(&showHelp, "h", false, "Show help")
	fs.StringVar(&setToken, "set-token", "", "Set Joplin API token and exit")
	fs.StringVar(&setSyncPath, "set-sync-folder", "", "Set default Joplin sync folder path and exit")
	fs.StringVar(&setAPIURL, "set-api-url", "", "Set Joplin Web Clipper API base URL or host and exit")
	fs.IntVar(&setAPIPort, "set-api-port", 0, "Set Joplin Web Clipper API port (used with --set-api-url or existing config URL) and exit")
	fs.Usage = func() {
		fmt.Fprintf(os.Stdout, "Usage:\n")
		fmt.Fprintf(os.Stdout, "  joplin-mcp [flags] [server]\n")
		fmt.Fprintf(os.Stdout, "  joplin-mcp set-token <token>\n\n")
		fmt.Fprintf(os.Stdout, "Flags:\n")
		fs.PrintDefaults()
		fmt.Fprintf(os.Stdout, "\nExamples:\n")
		fmt.Fprintf(os.Stdout, "  joplin-mcp --set-sync-folder \"C:/JoplinSync\"\n")
		fmt.Fprintf(os.Stdout, "  joplin-mcp --set-api-url http://127.0.0.1 --set-api-port 41184\n")
		fmt.Fprintf(os.Stdout, "  joplin-mcp --set-token <token>\n")
	}

	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}

	args := fs.Args()
	if showHelp {
		fs.Usage()
		return
	}

	if len(args) > 0 {
		switch args[0] {
		case "set-token":
			if strings.TrimSpace(setToken) != "" {
				log.Fatal("token provided both as --set-token flag and positional set-token command")
			}
			if len(args) < 2 {
				log.Fatal("usage: joplin-mcp set-token <token>")
			}
			setToken = args[1]
			args = args[2:]
		case "server":
			args = args[1:]
		}
	}

	if len(args) > 0 {
		log.Fatalf("unknown argument %q", args[0])
	}

	manager, err := config.NewManager(configPath)
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	if strings.TrimSpace(setToken) != "" {
		if err := manager.SetToken(setToken); err != nil {
			log.Fatalf("set token: %v", err)
		}
		fmt.Printf("Saved Joplin API token to %s\n", manager.Path())
		return
	}

	if strings.TrimSpace(setSyncPath) != "" {
		if err := manager.Update(func(cfg *config.Config) {
			cfg.JoplinSyncFolderPath = strings.TrimSpace(setSyncPath)
		}); err != nil {
			log.Fatalf("set sync folder path: %v", err)
		}
		fmt.Printf("Saved sync folder path to %s\n", manager.Path())
		return
	}

	if strings.TrimSpace(setAPIURL) != "" || setAPIPort > 0 {
		current := manager.Get().JoplinAPIBaseURL
		baseURL, err := normalizeAPIBaseURL(current, setAPIURL, setAPIPort)
		if err != nil {
			log.Fatalf("set api url/port: %v", err)
		}
		if err := manager.Update(func(cfg *config.Config) {
			cfg.JoplinAPIBaseURL = baseURL
		}); err != nil {
			log.Fatalf("save api url/port: %v", err)
		}
		fmt.Printf("Saved Joplin API base URL %q to %s\n", baseURL, manager.Path())
		return
	}

	mcpServer := server.NewMCPServer(
		"joplin-mcp-go-4-webscraping",
		"0.1.0",
		server.WithToolCapabilities(false),
		server.WithRecovery(),
	)
	tools.Register(mcpServer, tools.NewService(manager))
	if err := server.ServeStdio(mcpServer); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func normalizeAPIBaseURL(current string, input string, port int) (string, error) {
	if port < 0 || port > 65535 {
		return "", fmt.Errorf("invalid port %d", port)
	}

	base := strings.TrimSpace(input)
	if base == "" {
		base = strings.TrimSpace(current)
	}
	if base == "" {
		base = "http://127.0.0.1:41184"
	}

	if !strings.Contains(base, "://") {
		base = "http://" + base
	}

	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("invalid API URL %q: %w", base, err)
	}
	if strings.TrimSpace(u.Host) == "" {
		if strings.TrimSpace(u.Path) != "" {
			u.Host = u.Path
			u.Path = ""
		}
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("invalid API URL %q: missing host", base)
	}

	if port > 0 {
		hostname := u.Hostname()
		if hostname == "" {
			return "", fmt.Errorf("invalid API URL %q: missing host", base)
		}
		u.Host = net.JoinHostPort(hostname, strconv.Itoa(port))
	}

	u.Path = ""
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""

	return u.String(), nil
}
