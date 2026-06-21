// Command lsp-server is the Nova Language Server.
//
// Usage:
//
//	nova-lsp [--stdio] [--log <file>]
//
// The server communicates over stdio by default (required for most editors).
// Configure your editor to use this binary as the language server for .nova files.
//
// VS Code settings.json example:
//
//	{
//	    "nova.languageServer.path": "/path/to/nova-lsp"
//	}
package main

import (
	"flag"
	"log"
	"os"

	"github.com/Nitaiz123/lsp-server/internal/server"
)

func main() {
	logFile := flag.String("log", "", "log file path (default: stderr)")
	flag.Parse()

	var logger *log.Logger
	if *logFile != "" {
		f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			log.Fatalf("opening log file: %v", err)
		}
		defer f.Close()
		logger = log.New(f, "[nova-lsp] ", log.LstdFlags)
	} else {
		logger = log.New(os.Stderr, "[nova-lsp] ", log.LstdFlags)
	}

	logger.Println("Nova LSP server starting...")

	srv := server.New(os.Stdin, os.Stdout, logger)
	if err := srv.Run(); err != nil {
		logger.Fatalf("server error: %v", err)
	}

	logger.Println("Nova LSP server stopped.")
}
