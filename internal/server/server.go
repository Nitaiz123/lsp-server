// Package server implements the LSP server core.
//
// The server communicates over stdio using the LSP base protocol:
//   - Each message is prefixed with HTTP-style headers
//   - "Content-Length: N\r\n\r\n" followed by N bytes of JSON
//
// The server handles:
//   - initialize / initialized / shutdown / exit
//   - textDocument/didOpen, didChange, didClose (document sync)
//   - textDocument/completion
//   - textDocument/hover
//   - textDocument/definition
//   - textDocument/references
//   - textDocument/documentSymbol
//   - textDocument/formatting
//   - textDocument/rename
//   - textDocument/semanticTokens/full
package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strconv"
	"strings"
	"sync"

	"github.com/Nitaiz123/lsp-server/internal/analyzer"
	"github.com/Nitaiz123/lsp-server/internal/lexer"
	"github.com/Nitaiz123/lsp-server/internal/parser"
	"github.com/Nitaiz123/lsp-server/internal/protocol"
)

// Document holds the state of an open text document.
type Document struct {
	URI     string
	Version int
	Text    string
	Tokens  []lexer.Token
	AST     *parser.Program
	Diags   []protocol.Diagnostic
	Analyzer *analyzer.Analyzer
}

// Server is the LSP server.
type Server struct {
	mu        sync.RWMutex
	docs      map[string]*Document
	reader    *bufio.Reader
	writer    io.Writer
	log       *log.Logger
	shutdown  bool
}

// New creates a new LSP server.
func New(reader io.Reader, writer io.Writer, logger *log.Logger) *Server {
	return &Server{
		docs:   make(map[string]*Document),
		reader: bufio.NewReader(reader),
		writer: writer,
		log:    logger,
	}
}

// Run starts the server's main loop.
func (s *Server) Run() error {
	for {
		msg, err := s.readMessage()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("reading message: %w", err)
		}

		if err := s.handleMessage(msg); err != nil {
			s.log.Printf("error handling message: %v", err)
		}

		if s.shutdown {
			return nil
		}
	}
}

// readMessage reads one LSP message from the reader.
func (s *Server) readMessage() ([]byte, error) {
	var contentLength int
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(line, "Content-Length: ") {
			n, err := strconv.Atoi(strings.TrimPrefix(line, "Content-Length: "))
			if err != nil {
				return nil, fmt.Errorf("invalid Content-Length: %w", err)
			}
			contentLength = n
		}
	}
	if contentLength == 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}
	body := make([]byte, contentLength)
	if _, err := io.ReadFull(s.reader, body); err != nil {
		return nil, err
	}
	return body, nil
}

// sendMessage sends an LSP message.
func (s *Server) sendMessage(v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(data))
	_, err = fmt.Fprint(s.writer, header)
	if err != nil {
		return err
	}
	_, err = s.writer.Write(data)
	return err
}

// sendResponse sends a JSON-RPC response.
func (s *Server) sendResponse(id interface{}, result interface{}) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return s.sendMessage(protocol.ResponseMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		ID:      id,
		Result:  data,
	})
}

// sendError sends a JSON-RPC error response.
func (s *Server) sendError(id interface{}, code int, msg string) error {
	return s.sendMessage(protocol.ResponseMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		ID:      id,
		Error:   &protocol.ResponseError{Code: code, Message: msg},
	})
}

// sendNotification sends a JSON-RPC notification.
func (s *Server) sendNotification(method string, params interface{}) error {
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return s.sendMessage(protocol.NotificationMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		Method:  method,
		Params:  data,
	})
}

// handleMessage dispatches a JSON-RPC message to the appropriate handler.
func (s *Server) handleMessage(data []byte) error {
	var req protocol.RequestMessage
	if err := json.Unmarshal(data, &req); err != nil {
		return s.sendError(nil, protocol.ParseError, "invalid JSON")
	}

	s.log.Printf("→ %s", req.Method)

	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "initialized":
		return nil // no-op
	case "shutdown":
		s.shutdown = true
		return s.sendResponse(req.ID, nil)
	case "exit":
		s.shutdown = true
		return nil
	case "textDocument/didOpen":
		return s.handleDidOpen(req)
	case "textDocument/didChange":
		return s.handleDidChange(req)
	case "textDocument/didClose":
		return s.handleDidClose(req)
	case "textDocument/completion":
		return s.handleCompletion(req)
	case "textDocument/hover":
		return s.handleHover(req)
	case "textDocument/definition":
		return s.handleDefinition(req)
	case "textDocument/references":
		return s.handleReferences(req)
	case "textDocument/documentSymbol":
		return s.handleDocumentSymbol(req)
	case "textDocument/formatting":
		return s.handleFormatting(req)
	case "textDocument/rename":
		return s.handleRename(req)
	case "textDocument/semanticTokens/full":
		return s.handleSemanticTokens(req)
	default:
		return s.sendError(req.ID, protocol.MethodNotFound, fmt.Sprintf("method not found: %s", req.Method))
	}
}

// handleInitialize responds to the initialize request.
func (s *Server) handleInitialize(req protocol.RequestMessage) error {
	result := protocol.InitializeResult{
		Capabilities: protocol.ServerCapabilities{
			TextDocumentSync:           1, // Full sync
			HoverProvider:              true,
			DefinitionProvider:         true,
			ReferencesProvider:         true,
			DocumentSymbolProvider:     true,
			DocumentFormattingProvider: true,
			RenameProvider:             true,
			CompletionProvider: map[string]interface{}{
				"triggerCharacters": []string{".", " "},
			},
			SemanticTokensProvider: map[string]interface{}{
				"legend": protocol.SemanticTokensLegend{
					TokenTypes:     []string{"keyword", "function", "variable", "type", "string", "number", "comment", "operator"},
					TokenModifiers: []string{"declaration", "definition", "readonly"},
				},
				"full": true,
			},
		},
		ServerInfo: protocol.ServerInfo{
			Name:    "nova-lsp",
			Version: "1.0.0",
		},
	}
	return s.sendResponse(req.ID, result)
}

// handleDidOpen processes a newly opened document.
func (s *Server) handleDidOpen(req protocol.RequestMessage) error {
	var params protocol.DidOpenTextDocumentParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}
	doc := s.analyzeDocument(params.TextDocument.URI, params.TextDocument.Version, params.TextDocument.Text)
	s.mu.Lock()
	s.docs[params.TextDocument.URI] = doc
	s.mu.Unlock()
	return s.publishDiagnostics(doc)
}

// handleDidChange processes a document change.
func (s *Server) handleDidChange(req protocol.RequestMessage) error {
	var params protocol.DidChangeTextDocumentParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}
	if len(params.ContentChanges) == 0 {
		return nil
	}
	text := params.ContentChanges[len(params.ContentChanges)-1].Text
	doc := s.analyzeDocument(params.TextDocument.URI, params.TextDocument.Version, text)
	s.mu.Lock()
	s.docs[params.TextDocument.URI] = doc
	s.mu.Unlock()
	return s.publishDiagnostics(doc)
}

// handleDidClose removes a document from the cache.
func (s *Server) handleDidClose(req protocol.RequestMessage) error {
	var params protocol.DidCloseTextDocumentParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.docs, params.TextDocument.URI)
	s.mu.Unlock()
	// Clear diagnostics
	return s.sendNotification("textDocument/publishDiagnostics", protocol.PublishDiagnosticsParams{
		URI:         params.TextDocument.URI,
		Diagnostics: []protocol.Diagnostic{},
	})
}

// handleCompletion provides completion suggestions.
func (s *Server) handleCompletion(req protocol.RequestMessage) error {
	var params protocol.TextDocumentPositionParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, protocol.CompletionList{Items: []protocol.CompletionItem{}})
	}

	var items []protocol.CompletionItem

	// Add symbols from the analyzer
	if doc.Analyzer != nil {
		for _, sym := range doc.Analyzer.Symbols() {
			item := protocol.CompletionItem{Label: sym.Name}
			switch sym.Kind {
			case analyzer.SymbolFunc:
				item.Kind = protocol.CompletionFunction
				item.Detail = fmt.Sprintf("fn %s(...) -> %s", sym.Name, sym.ReturnType)
				item.Documentation = sym.DocStr
			case analyzer.SymbolVar:
				item.Kind = protocol.CompletionVariable
				item.Detail = sym.Type
			case analyzer.SymbolConst:
				item.Kind = protocol.CompletionConstant
				item.Detail = sym.Type
			case analyzer.SymbolStruct:
				item.Kind = protocol.CompletionStruct
				item.Detail = fmt.Sprintf("struct %s", sym.Name)
			case analyzer.SymbolParam:
				item.Kind = protocol.CompletionVariable
				item.Detail = sym.Type
			}
			items = append(items, item)
		}
	}

	// Add keywords
	keywords := []string{"fn", "let", "const", "return", "if", "else", "while", "for", "in",
		"struct", "import", "true", "false", "nil", "int", "float", "bool", "string", "void"}
	for _, kw := range keywords {
		items = append(items, protocol.CompletionItem{
			Label: kw,
			Kind:  protocol.CompletionKeyword,
		})
	}

	return s.sendResponse(req.ID, protocol.CompletionList{IsIncomplete: false, Items: items})
}

// handleHover provides hover information.
func (s *Server) handleHover(req protocol.RequestMessage) error {
	var params protocol.TextDocumentPositionParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, nil)
	}

	// Find token at position
	tok := s.tokenAt(doc, params.Position)
	if tok == nil || tok.Type != lexer.TokenIdent {
		return s.sendResponse(req.ID, nil)
	}

	if doc.Analyzer == nil {
		return s.sendResponse(req.ID, nil)
	}

	sym := doc.Analyzer.LookupAt(tok.Lexeme)
	if sym == nil {
		return s.sendResponse(req.ID, nil)
	}

	var content string
	switch sym.Kind {
	case analyzer.SymbolFunc:
		params_str := ""
		for i, p := range sym.Params {
			if i > 0 {
				params_str += ", "
			}
			params_str += fmt.Sprintf("%s: %s", p.Name, p.Type)
		}
		content = fmt.Sprintf("```nova\nfn %s(%s) -> %s\n```", sym.Name, params_str, sym.ReturnType)
		if sym.DocStr != "" {
			content += "\n\n" + sym.DocStr
		}
	case analyzer.SymbolVar, analyzer.SymbolParam:
		content = fmt.Sprintf("```nova\n%s: %s\n```", sym.Name, sym.Type)
	case analyzer.SymbolStruct:
		content = fmt.Sprintf("```nova\nstruct %s\n```", sym.Name)
	}

	hover := protocol.Hover{
		Contents: protocol.MarkupContent{Kind: "markdown", Value: content},
		Range: &protocol.Range{
			Start: protocol.Position{Line: tok.Line, Character: tok.Col},
			End:   protocol.Position{Line: tok.EndLine, Character: tok.EndCol},
		},
	}
	return s.sendResponse(req.ID, hover)
}

// handleDefinition provides go-to-definition.
func (s *Server) handleDefinition(req protocol.RequestMessage) error {
	var params protocol.TextDocumentPositionParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, nil)
	}

	tok := s.tokenAt(doc, params.Position)
	if tok == nil || tok.Type != lexer.TokenIdent {
		return s.sendResponse(req.ID, nil)
	}

	if doc.Analyzer == nil {
		return s.sendResponse(req.ID, nil)
	}

	sym := doc.Analyzer.LookupAt(tok.Lexeme)
	if sym == nil {
		return s.sendResponse(req.ID, nil)
	}

	loc := protocol.Location{
		URI: params.TextDocument.URI,
		Range: protocol.Range{
			Start: protocol.Position{Line: sym.Token.Line, Character: sym.Token.Col},
			End:   protocol.Position{Line: sym.Token.EndLine, Character: sym.Token.EndCol},
		},
	}
	return s.sendResponse(req.ID, loc)
}

// handleReferences provides find-all-references.
func (s *Server) handleReferences(req protocol.RequestMessage) error {
	var params protocol.ReferenceParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, []protocol.Location{})
	}

	tok := s.tokenAt(doc, params.Position)
	if tok == nil || tok.Type != lexer.TokenIdent {
		return s.sendResponse(req.ID, []protocol.Location{})
	}

	// Find all occurrences of this identifier in the token stream
	var locs []protocol.Location
	for _, t := range doc.Tokens {
		if t.Type == lexer.TokenIdent && t.Lexeme == tok.Lexeme {
			locs = append(locs, protocol.Location{
				URI: params.TextDocument.URI,
				Range: protocol.Range{
					Start: protocol.Position{Line: t.Line, Character: t.Col},
					End:   protocol.Position{Line: t.EndLine, Character: t.EndCol},
				},
			})
		}
	}
	return s.sendResponse(req.ID, locs)
}

// handleDocumentSymbol provides the document outline.
func (s *Server) handleDocumentSymbol(req protocol.RequestMessage) error {
	var params struct {
		TextDocument protocol.TextDocumentIdentifier `json:"textDocument"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, []protocol.DocumentSymbol{})
	}

	var symbols []protocol.DocumentSymbol
	if doc.AST != nil {
		for _, f := range doc.AST.Functions {
			sym := protocol.DocumentSymbol{
				Name: f.Name,
				Kind: protocol.SymbolFunction,
				Range: protocol.Range{
					Start: protocol.Position{Line: f.Token.Line, Character: f.Token.Col},
					End:   protocol.Position{Line: f.Token.Line + 10, Character: 0},
				},
				SelectionRange: protocol.Range{
					Start: protocol.Position{Line: f.Token.Line, Character: f.Token.Col},
					End:   protocol.Position{Line: f.Token.EndLine, Character: f.Token.EndCol},
				},
			}
			// Add parameters as children
			for _, p := range f.Params {
				sym.Children = append(sym.Children, protocol.DocumentSymbol{
					Name:   p.Name,
					Detail: p.Type.Name,
					Kind:   protocol.SymbolVariable,
					Range: protocol.Range{
						Start: protocol.Position{Line: p.Token.Line, Character: p.Token.Col},
						End:   protocol.Position{Line: p.Token.EndLine, Character: p.Token.EndCol},
					},
					SelectionRange: protocol.Range{
						Start: protocol.Position{Line: p.Token.Line, Character: p.Token.Col},
						End:   protocol.Position{Line: p.Token.EndLine, Character: p.Token.EndCol},
					},
				})
			}
			symbols = append(symbols, sym)
		}
		for _, st := range doc.AST.Structs {
			sym := protocol.DocumentSymbol{
				Name: st.Name,
				Kind: protocol.SymbolStruct,
				Range: protocol.Range{
					Start: protocol.Position{Line: st.Token.Line, Character: st.Token.Col},
					End:   protocol.Position{Line: st.Token.Line + 5, Character: 0},
				},
				SelectionRange: protocol.Range{
					Start: protocol.Position{Line: st.Token.Line, Character: st.Token.Col},
					End:   protocol.Position{Line: st.Token.EndLine, Character: st.Token.EndCol},
				},
			}
			for _, f := range st.Fields {
				sym.Children = append(sym.Children, protocol.DocumentSymbol{
					Name:   f.Name,
					Detail: f.Type.Name,
					Kind:   protocol.SymbolField,
					Range: protocol.Range{
						Start: protocol.Position{Line: f.Token.Line, Character: f.Token.Col},
						End:   protocol.Position{Line: f.Token.EndLine, Character: f.Token.EndCol},
					},
					SelectionRange: protocol.Range{
						Start: protocol.Position{Line: f.Token.Line, Character: f.Token.Col},
						End:   protocol.Position{Line: f.Token.EndLine, Character: f.Token.EndCol},
					},
				})
			}
			symbols = append(symbols, sym)
		}
	}
	return s.sendResponse(req.ID, symbols)
}

// handleFormatting formats the document.
func (s *Server) handleFormatting(req protocol.RequestMessage) error {
	var params protocol.DocumentFormattingParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, []protocol.TextEdit{})
	}

	formatted := formatNova(doc.Text, params.Options)
	if formatted == doc.Text {
		return s.sendResponse(req.ID, []protocol.TextEdit{})
	}

	lines := strings.Split(doc.Text, "\n")
	edits := []protocol.TextEdit{{
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: len(lines), Character: 0},
		},
		NewText: formatted,
	}}
	return s.sendResponse(req.ID, edits)
}

// handleRename renames a symbol across the document.
func (s *Server) handleRename(req protocol.RequestMessage) error {
	var params protocol.RenameParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, nil)
	}

	tok := s.tokenAt(doc, params.Position)
	if tok == nil || tok.Type != lexer.TokenIdent {
		return s.sendError(req.ID, protocol.InvalidParams, "no identifier at position")
	}

	var edits []protocol.TextEdit
	for _, t := range doc.Tokens {
		if t.Type == lexer.TokenIdent && t.Lexeme == tok.Lexeme {
			edits = append(edits, protocol.TextEdit{
				Range: protocol.Range{
					Start: protocol.Position{Line: t.Line, Character: t.Col},
					End:   protocol.Position{Line: t.EndLine, Character: t.EndCol},
				},
				NewText: params.NewName,
			})
		}
	}

	result := protocol.WorkspaceEdit{
		Changes: map[string][]protocol.TextEdit{
			params.TextDocument.URI: edits,
		},
	}
	return s.sendResponse(req.ID, result)
}

// handleSemanticTokens provides semantic token highlighting.
func (s *Server) handleSemanticTokens(req protocol.RequestMessage) error {
	var params struct {
		TextDocument protocol.TextDocumentIdentifier `json:"textDocument"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return err
	}

	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()

	if !ok {
		return s.sendResponse(req.ID, protocol.SemanticTokens{Data: []uint32{}})
	}

	// Encode tokens as LSP semantic tokens (delta-encoded)
	// Format: [deltaLine, deltaStartChar, length, tokenType, tokenModifiers]
	tokenTypeMap := map[lexer.TokenType]uint32{
		lexer.TokenFn: 0, lexer.TokenLet: 0, lexer.TokenConst: 0,
		lexer.TokenReturn: 0, lexer.TokenIf: 0, lexer.TokenElse: 0,
		lexer.TokenWhile: 0, lexer.TokenFor: 0, lexer.TokenIn: 0,
		lexer.TokenStruct: 0, lexer.TokenImport: 0,
		lexer.TokenTrue: 0, lexer.TokenFalse: 0, lexer.TokenNil: 0,
		lexer.TokenTypeInt: 3, lexer.TokenTypeFloat: 3, lexer.TokenTypeBool: 3,
		lexer.TokenTypeString: 3, lexer.TokenTypeVoid: 3,
		lexer.TokenIdent:   1, // function/variable (simplified)
		lexer.TokenString:  4,
		lexer.TokenInt:     5,
		lexer.TokenFloat:   5,
		lexer.TokenComment: 6,
	}

	var data []uint32
	prevLine, prevChar := 0, 0

	for _, tok := range doc.Tokens {
		tt, ok := tokenTypeMap[tok.Type]
		if !ok {
			continue
		}
		deltaLine := tok.Line - prevLine
		deltaChar := tok.Col
		if deltaLine == 0 {
			deltaChar = tok.Col - prevChar
		}
		length := len([]rune(tok.Lexeme))
		data = append(data, uint32(deltaLine), uint32(deltaChar), uint32(length), tt, 0)
		prevLine = tok.Line
		prevChar = tok.Col
	}

	return s.sendResponse(req.ID, protocol.SemanticTokens{Data: data})
}

// ---- Helpers ----

// analyzeDocument lexes, parses, and analyzes a document.
func (s *Server) analyzeDocument(uri string, version int, text string) *Document {
	doc := &Document{URI: uri, Version: version, Text: text}

	// Lex
	l := lexer.New(text)
	tokens, lexErrors := l.Tokenize()
	doc.Tokens = tokens

	// Convert lex errors to diagnostics
	for _, e := range lexErrors {
		doc.Diags = append(doc.Diags, protocol.Diagnostic{
			Range: protocol.Range{
				Start: protocol.Position{Line: e.Line, Character: e.Col},
				End:   protocol.Position{Line: e.Line, Character: e.Col + 1},
			},
			Severity: protocol.SeverityError,
			Source:   "nova-lsp",
			Message:  e.Message,
		})
	}

	// Parse
	p := parser.New(tokens)
	ast, parseErrors := p.Parse()
	doc.AST = ast

	for _, e := range parseErrors {
		doc.Diags = append(doc.Diags, protocol.Diagnostic{
			Range: protocol.Range{
				Start: protocol.Position{Line: e.Token.Line, Character: e.Token.Col},
				End:   protocol.Position{Line: e.Token.EndLine, Character: e.Token.EndCol},
			},
			Severity: protocol.SeverityError,
			Source:   "nova-lsp",
			Message:  e.Message,
		})
	}

	// Analyze
	a := analyzer.New(uri)
	doc.Analyzer = a
	analyzerDiags := a.Analyze(ast)
	doc.Diags = append(doc.Diags, analyzerDiags...)

	return doc
}

// tokenAt finds the token at a given LSP position.
func (s *Server) tokenAt(doc *Document, pos protocol.Position) *lexer.Token {
	for i := range doc.Tokens {
		tok := &doc.Tokens[i]
		if tok.Line == pos.Line && tok.Col <= pos.Character && pos.Character <= tok.EndCol {
			return tok
		}
	}
	return nil
}

// publishDiagnostics sends diagnostics to the client.
func (s *Server) publishDiagnostics(doc *Document) error {
	return s.sendNotification("textDocument/publishDiagnostics", protocol.PublishDiagnosticsParams{
		URI:         doc.URI,
		Version:     doc.Version,
		Diagnostics: doc.Diags,
	})
}

// formatNova applies basic formatting to Nova source code.
func formatNova(source string, opts protocol.FormattingOptions) string {
	indent := "    "
	if !opts.InsertSpaces {
		indent = "\t"
	}

	var result strings.Builder
	lines := strings.Split(source, "\n")
	level := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			result.WriteRune('\n')
			continue
		}
		if strings.HasPrefix(trimmed, "}") {
			level--
			if level < 0 {
				level = 0
			}
		}
		result.WriteString(strings.Repeat(indent, level))
		result.WriteString(trimmed)
		result.WriteRune('\n')
		if strings.HasSuffix(trimmed, "{") {
			level++
		}
	}
	return result.String()
}
