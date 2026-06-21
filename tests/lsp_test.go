package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"testing"

	"github.com/Nitaiz123/lsp-server/internal/analyzer"
	"github.com/Nitaiz123/lsp-server/internal/lexer"
	"github.com/Nitaiz123/lsp-server/internal/parser"
	"github.com/Nitaiz123/lsp-server/internal/protocol"
	"github.com/Nitaiz123/lsp-server/internal/server"
)

// ---- Lexer Tests ----

func TestLexerBasic(t *testing.T) {
	src := `fn add(a: int, b: int) -> int { return a + b }`
	l := lexer.New(src)
	tokens, errs := l.Tokenize()
	if len(errs) > 0 {
		t.Fatalf("unexpected lex errors: %v", errs)
	}
	types := make([]lexer.TokenType, len(tokens))
	for i, tok := range tokens {
		types[i] = tok.Type
	}
	expected := []lexer.TokenType{
		lexer.TokenFn, lexer.TokenIdent, lexer.TokenLParen,
		lexer.TokenIdent, lexer.TokenColon, lexer.TokenTypeInt, lexer.TokenComma,
		lexer.TokenIdent, lexer.TokenColon, lexer.TokenTypeInt,
		lexer.TokenRParen, lexer.TokenArrow, lexer.TokenTypeInt,
		lexer.TokenLBrace, lexer.TokenReturn, lexer.TokenIdent,
		lexer.TokenPlus, lexer.TokenIdent, lexer.TokenRBrace, lexer.TokenEOF,
	}
	if len(types) != len(expected) {
		t.Fatalf("expected %d tokens, got %d\ntokens: %v", len(expected), len(types), tokens)
	}
	for i, tt := range expected {
		if types[i] != tt {
			t.Errorf("token[%d]: expected %s, got %s", i, tt, types[i])
		}
	}
}

func TestLexerKeywords(t *testing.T) {
	keywords := []string{"fn", "let", "const", "return", "if", "else", "while", "for",
		"in", "struct", "import", "true", "false", "nil", "int", "float", "bool", "string", "void"}
	for _, kw := range keywords {
		l := lexer.New(kw)
		tokens, _ := l.Tokenize()
		if tokens[0].Type == lexer.TokenIdent {
			t.Errorf("%q should be a keyword, got IDENT", kw)
		}
	}
}

func TestLexerStringLiteral(t *testing.T) {
	l := lexer.New(`"hello world"`)
	tokens, errs := l.Tokenize()
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if tokens[0].Type != lexer.TokenString {
		t.Errorf("expected STRING, got %s", tokens[0].Type)
	}
	if tokens[0].Lexeme != `"hello world"` {
		t.Errorf("expected %q, got %q", `"hello world"`, tokens[0].Lexeme)
	}
}

func TestLexerNumbers(t *testing.T) {
	cases := []struct {
		src      string
		expected lexer.TokenType
	}{
		{"42", lexer.TokenInt},
		{"3.14", lexer.TokenFloat},
		{"0", lexer.TokenInt},
		{"1.0", lexer.TokenFloat},
	}
	for _, c := range cases {
		l := lexer.New(c.src)
		tokens, _ := l.Tokenize()
		if tokens[0].Type != c.expected {
			t.Errorf("%q: expected %s, got %s", c.src, c.expected, tokens[0].Type)
		}
	}
}

func TestLexerOperators(t *testing.T) {
	src := "== != <= >= && || ->"
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	expected := []lexer.TokenType{
		lexer.TokenEq, lexer.TokenNeq, lexer.TokenLte, lexer.TokenGte,
		lexer.TokenAnd, lexer.TokenOr, lexer.TokenArrow, lexer.TokenEOF,
	}
	for i, tt := range expected {
		if tokens[i].Type != tt {
			t.Errorf("token[%d]: expected %s, got %s", i, tt, tokens[i].Type)
		}
	}
}

func TestLexerLineComment(t *testing.T) {
	src := "let x = 1 // this is a comment\nlet y = 2"
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	// Comments should be filtered out
	for _, tok := range tokens {
		if tok.Type == lexer.TokenComment {
			t.Error("comments should be filtered from token stream")
		}
	}
}

func TestLexerPosition(t *testing.T) {
	src := "fn\nadd"
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	if tokens[0].Line != 0 {
		t.Errorf("expected fn at line 0, got %d", tokens[0].Line)
	}
	if tokens[1].Line != 1 {
		t.Errorf("expected add at line 1, got %d", tokens[1].Line)
	}
}

// ---- Parser Tests ----

func TestParserFuncDecl(t *testing.T) {
	src := `fn greet(name: string) -> void { let x = 1 }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, errs := p.Parse()
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	if len(prog.Functions) != 1 {
		t.Fatalf("expected 1 function, got %d", len(prog.Functions))
	}
	fn := prog.Functions[0]
	if fn.Name != "greet" {
		t.Errorf("expected function name 'greet', got %q", fn.Name)
	}
	if len(fn.Params) != 1 {
		t.Fatalf("expected 1 param, got %d", len(fn.Params))
	}
	if fn.Params[0].Name != "name" || fn.Params[0].Type.Name != "string" {
		t.Errorf("wrong param: %+v", fn.Params[0])
	}
}

func TestParserStructDecl(t *testing.T) {
	src := `struct Point { x: int y: int }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, errs := p.Parse()
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	if len(prog.Structs) != 1 {
		t.Fatalf("expected 1 struct, got %d", len(prog.Structs))
	}
	s := prog.Structs[0]
	if s.Name != "Point" {
		t.Errorf("expected struct name 'Point', got %q", s.Name)
	}
	if len(s.Fields) != 2 {
		t.Errorf("expected 2 fields, got %d", len(s.Fields))
	}
}

func TestParserIfElse(t *testing.T) {
	src := `fn check(x: int) -> bool { if x > 0 { return true } else { return false } }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, errs := p.Parse()
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	fn := prog.Functions[0]
	if len(fn.Body.Stmts) != 1 {
		t.Fatalf("expected 1 stmt, got %d", len(fn.Body.Stmts))
	}
	ifStmt, ok := fn.Body.Stmts[0].(*parser.IfStmt)
	if !ok {
		t.Fatal("expected IfStmt")
	}
	if ifStmt.Else == nil {
		t.Error("expected else branch")
	}
}

func TestParserBinaryExpr(t *testing.T) {
	src := `fn calc() -> int { return 1 + 2 * 3 }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, errs := p.Parse()
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	fn := prog.Functions[0]
	ret := fn.Body.Stmts[0].(*parser.ReturnStmt)
	// Should be 1 + (2 * 3) due to precedence
	add, ok := ret.Value.(*parser.BinaryExpr)
	if !ok || add.Op != "+" {
		t.Fatal("expected + at root of expression")
	}
	_, ok = add.Right.(*parser.BinaryExpr)
	if !ok {
		t.Error("expected * as right operand of +")
	}
}

// ---- Analyzer Tests ----

func TestAnalyzerUndefinedVar(t *testing.T) {
	src := `fn test() -> void { let x = undefined_var }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, _ := p.Parse()
	a := analyzer.New("file:///test.nova")
	diags := a.Analyze(prog)
	if len(diags) == 0 {
		t.Error("expected diagnostic for undefined variable")
	}
	found := false
	for _, d := range diags {
		if strings.Contains(d.Message, "undefined") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 'undefined' diagnostic, got: %v", diags)
	}
}

func TestAnalyzerUnusedVar(t *testing.T) {
	src := `fn test() -> void { let unused = 42 }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, _ := p.Parse()
	a := analyzer.New("file:///test.nova")
	diags := a.Analyze(prog)
	found := false
	for _, d := range diags {
		if strings.Contains(d.Message, "not used") && d.Severity == protocol.SeverityWarning {
			found = true
		}
	}
	if !found {
		t.Errorf("expected unused variable warning, got: %v", diags)
	}
}

func TestAnalyzerBuiltinFunctions(t *testing.T) {
	src := `fn test() -> void { println("hello") }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, _ := p.Parse()
	a := analyzer.New("file:///test.nova")
	diags := a.Analyze(prog)
	for _, d := range diags {
		if d.Severity == protocol.SeverityError {
			t.Errorf("unexpected error: %s", d.Message)
		}
	}
}

func TestAnalyzerSymbolTable(t *testing.T) {
	src := `fn add(a: int, b: int) -> int { return a + b }`
	l := lexer.New(src)
	tokens, _ := l.Tokenize()
	p := parser.New(tokens)
	prog, _ := p.Parse()
	a := analyzer.New("file:///test.nova")
	a.Analyze(prog)
	sym := a.LookupAt("add")
	if sym == nil {
		t.Fatal("expected 'add' in symbol table")
	}
	if sym.Kind != analyzer.SymbolFunc {
		t.Errorf("expected SymbolFunc, got %v", sym.Kind)
	}
	if sym.ReturnType != "int" {
		t.Errorf("expected return type 'int', got %q", sym.ReturnType)
	}
}

// ---- LSP Server Integration Tests ----

// lspClient is a test helper that sends LSP messages and reads responses.
type lspClient struct {
	in  *bytes.Buffer
	out *bytes.Buffer
	srv *server.Server
}

func newLSPClient() *lspClient {
	in := &bytes.Buffer{}
	out := &bytes.Buffer{}
	logger := log.New(io.Discard, "", 0)
	srv := server.New(in, out, logger)
	return &lspClient{in: in, out: out, srv: srv}
}

func (c *lspClient) send(method string, id interface{}, params interface{}) {
	data, _ := json.Marshal(params)
	req := protocol.RequestMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		ID:      id,
		Method:  method,
		Params:  data,
	}
	body, _ := json.Marshal(req)
	fmt.Fprintf(c.in, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

func TestLSPInitialize(t *testing.T) {
	in := &bytes.Buffer{}
	out := &bytes.Buffer{}
	logger := log.New(io.Discard, "", 0)
	srv := server.New(in, out, logger)

	// Send initialize
	params := protocol.InitializeParams{RootURI: "file:///workspace"}
	data, _ := json.Marshal(params)
	req := protocol.RequestMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		ID:      1,
		Method:  "initialize",
		Params:  data,
	}
	body, _ := json.Marshal(req)
	fmt.Fprintf(in, "Content-Length: %d\r\n\r\n%s", len(body), body)

	// Send shutdown to stop the server
	shutdownReq := protocol.RequestMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		ID:      2,
		Method:  "shutdown",
	}
	shutdownBody, _ := json.Marshal(shutdownReq)
	fmt.Fprintf(in, "Content-Length: %d\r\n\r\n%s", len(shutdownBody), shutdownBody)

	srv.Run()

	// Parse responses
	responses := parseResponses(out.String())
	if len(responses) < 1 {
		t.Fatalf("expected at least 1 response, got %d", len(responses))
	}

	var result protocol.InitializeResult
	if err := json.Unmarshal(responses[0].Result, &result); err != nil {
		t.Fatalf("parsing initialize result: %v", err)
	}
	if result.ServerInfo.Name != "nova-lsp" {
		t.Errorf("expected server name 'nova-lsp', got %q", result.ServerInfo.Name)
	}
	if !result.Capabilities.HoverProvider {
		t.Error("expected hover provider to be enabled")
	}
	if !result.Capabilities.DefinitionProvider {
		t.Error("expected definition provider to be enabled")
	}
}

func TestLSPDocumentSync(t *testing.T) {
	in := &bytes.Buffer{}
	out := &bytes.Buffer{}
	logger := log.New(io.Discard, "", 0)
	srv := server.New(in, out, logger)

	novaSource := `fn hello(name: string) -> void {
    let msg = "Hello"
    println(msg)
}`

	// Initialize
	initParams := protocol.InitializeParams{RootURI: "file:///workspace"}
	sendMsg(in, "initialize", 1, initParams)

	// Open document
	openParams := protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        "file:///test.nova",
			LanguageID: "nova",
			Version:    1,
			Text:       novaSource,
		},
	}
	sendNotif(in, "textDocument/didOpen", openParams)

	// Shutdown
	sendMsg(in, "shutdown", 2, nil)

	srv.Run()

	output := out.String()
	// Should have publishDiagnostics notification
	if !strings.Contains(output, "publishDiagnostics") {
		t.Error("expected publishDiagnostics notification")
	}
}

func TestLSPDiagnosticsOnUndefined(t *testing.T) {
	in := &bytes.Buffer{}
	out := &bytes.Buffer{}
	logger := log.New(io.Discard, "", 0)
	srv := server.New(in, out, logger)

	novaSource := `fn test() -> void { let x = undefined_variable }`

	sendMsg(in, "initialize", 1, protocol.InitializeParams{RootURI: "file:///workspace"})
	sendNotif(in, "textDocument/didOpen", protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI: "file:///test.nova", LanguageID: "nova", Version: 1, Text: novaSource,
		},
	})
	sendMsg(in, "shutdown", 2, nil)
	srv.Run()

	output := out.String()
	if !strings.Contains(output, "undefined") {
		t.Error("expected 'undefined' in diagnostics output")
	}
}

// ---- Helpers ----

func sendMsg(buf *bytes.Buffer, method string, id int, params interface{}) {
	data, _ := json.Marshal(params)
	req := protocol.RequestMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		ID:      id,
		Method:  method,
		Params:  data,
	}
	body, _ := json.Marshal(req)
	fmt.Fprintf(buf, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

func sendNotif(buf *bytes.Buffer, method string, params interface{}) {
	data, _ := json.Marshal(params)
	notif := protocol.NotificationMessage{
		Message: protocol.Message{JSONRPC: "2.0"},
		Method:  method,
		Params:  data,
	}
	body, _ := json.Marshal(notif)
	fmt.Fprintf(buf, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

func parseResponses(output string) []protocol.ResponseMessage {
	var responses []protocol.ResponseMessage
	for len(output) > 0 {
		idx := strings.Index(output, "\r\n\r\n")
		if idx < 0 {
			break
		}
		header := output[:idx]
		output = output[idx+4:]
		var contentLength int
		fmt.Sscanf(header, "Content-Length: %d", &contentLength)
		if contentLength <= 0 || contentLength > len(output) {
			break
		}
		body := output[:contentLength]
		output = output[contentLength:]
		var resp protocol.ResponseMessage
		if err := json.Unmarshal([]byte(body), &resp); err == nil && resp.Result != nil {
			responses = append(responses, resp)
		}
	}
	return responses
}
