package main

import (
	"fmt"
	"log"
	"os"

	"github.com/mark3labs/mcp-go/server"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/config"
	"github.com/wiesche/joplin-mcp-go-4-webscraping/internal/tools"
)

func main() {
	configPath := ""
	args := os.Args[1:]
	for len(args) > 0 {
		if args[0] == "--config" && len(args) > 1 {
			configPath = args[1]
			args = args[2:]
			continue
		}
		break
	}

	manager, err := config.NewManager(configPath)
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	if len(args) > 0 {
		switch args[0] {
		case "set-token":
			if len(args) < 2 {
				log.Fatal("usage: joplin-mcp set-token <token>")
			}
			if err := manager.SetToken(args[1]); err != nil {
				log.Fatalf("set token: %v", err)
			}
			fmt.Printf("Saved Joplin API token to %s\n", manager.Path())
			return
		case "server":
			args = args[1:]
		default:
			log.Fatalf("unknown command %q", args[0])
		}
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
