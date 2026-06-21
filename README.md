# lsp-server — Nova Language Server

A **full Language Server Protocol (LSP 3.17) implementation** from scratch in Go for the Nova programming language. Implements the complete LSP lifecycle over stdio JSON-RPC 2.0, providing rich IDE features to any LSP-compatible editor (VS Code, Neovim, Emacs, Helix, etc.).

[![CI](https://github.com/Nitaiz123/lsp-server/actions/workflows/ci.yml/badge.svg)](https://github.com/Nitaiz123/lsp-server/actions)
[![Go](https://img.shields.io/badge/go-1.22+-00ADD8)](https://go.dev/)
[![LSP](https://img.shields.io/badge/LSP-3.17-blue)](https://microsoft.github.io/language-server-protocol/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

---

## Architecture

```
Editor (VS Code / Neovim / Helix)
        │
        │  stdio (Content-Length framed JSON-RPC 2.0)
        ▼
┌─────────────────────────────────────────────────────────┐
│                    LSP Server Core                       │
│                                                         │
│  readMessage() → handleMessage() → sendResponse()       │
│       │                │                                │
│  Content-Length    Method Router                        │
│  framing           ├── initialize                       │
│                    ├── textDocument/didOpen             │
│                    ├── textDocument/completion          │
│                    ├── textDocument/hover               │
│                    ├── textDocument/definition          │
│                    ├── textDocument/references          │
│                    ├── textDocument/documentSymbol      │
│                    ├── textDocument/formatting          │
│                    ├── textDocument/rename              │
│                    └── textDocument/semanticTokens/full │
└─────────────────────────────────────────────────────────┘
        │
        ▼
┌─────────────────────────────────────────────────────────┐
│                  Nova Language Pipeline                  │
│                                                         │
│  Source Text                                            │
│      │                                                  │
│      ▼                                                  │
│  Lexer (hand-written)                                   │
│  → Token stream with positions                          │
│      │                                                  │
│      ▼                                                  │
│  Parser (recursive-descent)                             │
│  → AST: Program, FuncDecl, StructDecl, Stmts, Exprs    │
│      │                                                  │
│      ▼                                                  │
│  Analyzer (semantic analysis)                           │
│  → Symbol table (scoped), type inference                │
│  → Diagnostics: undefined vars, unused vars, type errors│
└─────────────────────────────────────────────────────────┘
```

---

## LSP Features

| Feature | Method | Status |
|---------|--------|--------|
| **Diagnostics** | `textDocument/publishDiagnostics` | ✅ Push on every change |
| **Completions** | `textDocument/completion` | ✅ Symbols + keywords |
| **Hover** | `textDocument/hover` | ✅ Type signatures + docs |
| **Go to Definition** | `textDocument/definition` | ✅ Jump to declaration |
| **Find References** | `textDocument/references` | ✅ All usages in file |
| **Document Symbols** | `textDocument/documentSymbol` | ✅ Outline (functions, structs) |
| **Formatting** | `textDocument/formatting` | ✅ Indent-based formatter |
| **Rename** | `textDocument/rename` | ✅ Rename across file |
| **Semantic Tokens** | `textDocument/semanticTokens/full` | ✅ Syntax highlighting |

---

## The Nova Language

Nova is a statically-typed language designed to showcase LSP features:

```nova
import "math"

struct Point {
    x: float
    y: float
}

// Compute Euclidean distance between two points
fn distance(a: Point, b: Point) -> float {
    let dx = a.x - b.x
    let dy = a.y - b.y
    return math.sqrt(dx*dx + dy*dy)
}

fn main() -> void {
    let p1 = Point { x: 0.0, y: 0.0 }
    let p2 = Point { x: 3.0, y: 4.0 }
    let d = distance(p1, p2)
    println(str(d))  // prints: 5.0
}
```

**Language features:**
- Functions with typed parameters and return types
- Variables (`let`) and constants (`const`) with type inference
- Control flow: `if/else`, `while`, `for/in`
- Structs with fields
- Built-in functions: `print`, `println`, `len`, `str`, `int`, `float`
- Imports
- Line comments (`//`) and block comments (`/* */`)

---

## Getting Started

### Build

```bash
git clone https://github.com/Nitaiz123/lsp-server.git
cd lsp-server
go build -o nova-lsp ./cmd/lsp-server
```

### Run Tests

```bash
go test ./tests/... -v
```

### Configure in Neovim (with nvim-lspconfig)

```lua
local lspconfig = require('lspconfig')
local configs = require('lspconfig.configs')

if not configs.nova_lsp then
  configs.nova_lsp = {
    default_config = {
      cmd = { '/path/to/nova-lsp' },
      filetypes = { 'nova' },
      root_dir = lspconfig.util.root_pattern('.git'),
      settings = {},
    },
  }
end

lspconfig.nova_lsp.setup {}
```

### Configure in VS Code

Install the [Nova Language](https://marketplace.visualstudio.com/) extension or add to `settings.json`:

```json
{
    "nova.languageServer.path": "/path/to/nova-lsp",
    "nova.languageServer.enabled": true
}
```

---

## Project Structure

```
lsp-server/
├── cmd/lsp-server/
│   └── main.go              # Entry point (stdio server)
├── internal/
│   ├── protocol/
│   │   └── types.go         # LSP 3.17 + JSON-RPC 2.0 types
│   ├── lexer/
│   │   └── lexer.go         # Hand-written lexer for Nova
│   ├── parser/
│   │   └── parser.go        # Recursive-descent parser → AST
│   ├── analyzer/
│   │   └── analyzer.go      # Semantic analysis + symbol table
│   └── server/
│       └── server.go        # LSP server core + all handlers
└── tests/
    └── lsp_test.go          # 18 unit + integration tests
```

---

## How LSP Works

```
1. Editor starts the server process and connects via stdio
2. Editor sends initialize → server responds with capabilities
3. Editor sends textDocument/didOpen with file content
4. Server lexes + parses + analyzes → sends publishDiagnostics
5. User types → editor sends textDocument/didChange
6. Server re-analyzes → sends updated diagnostics
7. User hovers → editor sends textDocument/hover
8. Server finds token at position → looks up symbol table → returns hover
9. User requests completion → server returns symbols + keywords
10. User renames → server finds all occurrences → returns WorkspaceEdit
```

---

## References

- [LSP Specification 3.17](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/)
- [JSON-RPC 2.0 Specification](https://www.jsonrpc.org/specification)
- [Language Server Protocol Overview](https://code.visualstudio.com/api/language-extensions/language-server-extension-guide)
- [Tree-sitter (grammar-based parsing)](https://tree-sitter.github.io/tree-sitter/)

---

## License

MIT — see [LICENSE](LICENSE)
