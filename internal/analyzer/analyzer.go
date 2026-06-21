// Package analyzer implements semantic analysis for the Nova language.
//
// The analyzer performs:
//  1. Symbol table construction (scoped symbol resolution)
//  2. Type checking (type inference + type compatibility)
//  3. Undefined variable detection
//  4. Unused variable warnings
//  5. Return type checking
//
// The symbol table is a stack of scopes. Each scope maps names to symbols.
// The analyzer walks the AST and populates the symbol table, emitting
// diagnostics for any errors found.
package analyzer

import (
	"fmt"

	"github.com/Nitaiz123/lsp-server/internal/lexer"
	"github.com/Nitaiz123/lsp-server/internal/parser"
	"github.com/Nitaiz123/lsp-server/internal/protocol"
)

// SymbolKind is the kind of a symbol.
type SymbolKind int

const (
	SymbolVar SymbolKind = iota
	SymbolConst
	SymbolFunc
	SymbolParam
	SymbolStruct
	SymbolField
)

// Symbol is an entry in the symbol table.
type Symbol struct {
	Name     string
	Kind     SymbolKind
	Type     string
	Token    lexer.Token
	Used     bool
	DocStr   string
	// For functions
	Params     []ParamInfo
	ReturnType string
	// For structs
	Fields []FieldInfo
}

// ParamInfo holds parameter information.
type ParamInfo struct {
	Name string
	Type string
}

// FieldInfo holds struct field information.
type FieldInfo struct {
	Name string
	Type string
}

// Scope is a single lexical scope in the symbol table.
type Scope struct {
	parent  *Scope
	symbols map[string]*Symbol
}

func newScope(parent *Scope) *Scope {
	return &Scope{parent: parent, symbols: make(map[string]*Symbol)}
}

func (s *Scope) define(sym *Symbol) {
	s.symbols[sym.Name] = sym
}

func (s *Scope) lookup(name string) (*Symbol, bool) {
	if sym, ok := s.symbols[name]; ok {
		return sym, true
	}
	if s.parent != nil {
		return s.parent.lookup(name)
	}
	return nil, false
}

func (s *Scope) lookupLocal(name string) (*Symbol, bool) {
	sym, ok := s.symbols[name]
	return sym, ok
}

// Analyzer performs semantic analysis on a Nova AST.
type Analyzer struct {
	scope       *Scope
	diagnostics []protocol.Diagnostic
	currentFunc *Symbol // for return type checking
	uri         string
}

// New creates a new analyzer.
func New(uri string) *Analyzer {
	a := &Analyzer{uri: uri}
	a.scope = newScope(nil)
	// Pre-define built-in functions
	builtins := []Symbol{
		{Name: "print", Kind: SymbolFunc, Type: "void", ReturnType: "void",
			Params: []ParamInfo{{Name: "value", Type: "any"}},
			DocStr: "Print a value to stdout."},
		{Name: "println", Kind: SymbolFunc, Type: "void", ReturnType: "void",
			Params: []ParamInfo{{Name: "value", Type: "any"}},
			DocStr: "Print a value followed by a newline."},
		{Name: "len", Kind: SymbolFunc, Type: "int", ReturnType: "int",
			Params: []ParamInfo{{Name: "s", Type: "string"}},
			DocStr: "Return the length of a string or array."},
		{Name: "str", Kind: SymbolFunc, Type: "string", ReturnType: "string",
			Params: []ParamInfo{{Name: "value", Type: "any"}},
			DocStr: "Convert a value to string."},
		{Name: "int", Kind: SymbolFunc, Type: "int", ReturnType: "int",
			Params: []ParamInfo{{Name: "value", Type: "any"}},
			DocStr: "Convert a value to int."},
		{Name: "float", Kind: SymbolFunc, Type: "float", ReturnType: "float",
			Params: []ParamInfo{{Name: "value", Type: "any"}},
			DocStr: "Convert a value to float."},
	}
	for i := range builtins {
		b := builtins[i]
		a.scope.define(&b)
	}
	return a
}

// Analyze runs semantic analysis on the program and returns diagnostics.
func (a *Analyzer) Analyze(prog *parser.Program) []protocol.Diagnostic {
	// First pass: register all top-level declarations
	for _, s := range prog.Structs {
		fields := make([]FieldInfo, len(s.Fields))
		for i, f := range s.Fields {
			fields[i] = FieldInfo{Name: f.Name, Type: f.Type.Name}
		}
		a.scope.define(&Symbol{
			Name:   s.Name,
			Kind:   SymbolStruct,
			Type:   s.Name,
			Token:  s.Token,
			Fields: fields,
		})
	}
	for _, f := range prog.Functions {
		params := make([]ParamInfo, len(f.Params))
		for i, p := range f.Params {
			params[i] = ParamInfo{Name: p.Name, Type: p.Type.Name}
		}
		retType := f.ReturnType.Name
		if retType == "" {
			retType = "void"
		}
		a.scope.define(&Symbol{
			Name:       f.Name,
			Kind:       SymbolFunc,
			Type:       retType,
			Token:      f.Token,
			Params:     params,
			ReturnType: retType,
		})
	}

	// Second pass: analyze function bodies
	for _, f := range prog.Functions {
		a.analyzeFunc(f)
	}

	// Analyze top-level statements
	for _, stmt := range prog.Stmts {
		a.analyzeStmt(stmt)
	}

	return a.diagnostics
}

// Symbols returns all symbols in the current scope (for completions).
func (a *Analyzer) Symbols() []*Symbol {
	var syms []*Symbol
	scope := a.scope
	for scope != nil {
		for _, sym := range scope.symbols {
			syms = append(syms, sym)
		}
		scope = scope.parent
	}
	return syms
}

// LookupAt finds the symbol at a given position in the source.
func (a *Analyzer) LookupAt(name string) *Symbol {
	sym, _ := a.scope.lookup(name)
	return sym
}

func (a *Analyzer) analyzeFunc(f *parser.FuncDecl) {
	sym, _ := a.scope.lookup(f.Name)
	prev := a.currentFunc
	a.currentFunc = sym

	a.pushScope()
	for _, p := range f.Params {
		a.scope.define(&Symbol{
			Name:  p.Name,
			Kind:  SymbolParam,
			Type:  p.Type.Name,
			Token: p.Token,
			Used:  true, // params don't warn as unused
		})
	}
	a.analyzeBlock(f.Body)
	a.checkUnused()
	a.popScope()

	a.currentFunc = prev
}

func (a *Analyzer) analyzeBlock(block *parser.BlockStmt) {
	if block == nil {
		return
	}
	for _, stmt := range block.Stmts {
		a.analyzeStmt(stmt)
	}
}

func (a *Analyzer) analyzeStmt(stmt parser.Stmt) {
	switch s := stmt.(type) {
	case *parser.LetStmt:
		typ := a.inferExpr(s.Value)
		if s.Type != nil && s.Type.Name != "" && typ != "unknown" && typ != s.Type.Name {
			// Type mismatch
			a.addDiagnostic(s.Token, protocol.SeverityError,
				fmt.Sprintf("type mismatch: declared %s but got %s", s.Type.Name, typ))
		}
		if s.Type != nil && s.Type.Name != "" {
			typ = s.Type.Name
		}
		if _, exists := a.scope.lookupLocal(s.Name); exists {
			a.addDiagnostic(s.Token, protocol.SeverityError,
				fmt.Sprintf("variable %q already declared in this scope", s.Name))
		}
		a.scope.define(&Symbol{
			Name:  s.Name,
			Kind:  SymbolVar,
			Type:  typ,
			Token: s.Token,
		})

	case *parser.AssignStmt:
		a.inferExpr(s.Target)
		a.inferExpr(s.Value)

	case *parser.ReturnStmt:
		retType := "void"
		if s.Value != nil {
			retType = a.inferExpr(s.Value)
		}
		if a.currentFunc != nil && a.currentFunc.ReturnType != "" &&
			a.currentFunc.ReturnType != "void" && retType == "void" {
			a.addDiagnostic(s.Token, protocol.SeverityError,
				fmt.Sprintf("function %q must return %s", a.currentFunc.Name, a.currentFunc.ReturnType))
		}

	case *parser.IfStmt:
		a.inferExpr(s.Condition)
		a.pushScope()
		a.analyzeBlock(s.Then)
		a.checkUnused()
		a.popScope()
		if s.Else != nil {
			a.pushScope()
			a.analyzeStmt(s.Else)
			a.checkUnused()
			a.popScope()
		}

	case *parser.WhileStmt:
		a.inferExpr(s.Condition)
		a.pushScope()
		a.analyzeBlock(s.Body)
		a.checkUnused()
		a.popScope()

	case *parser.ForStmt:
		a.inferExpr(s.Iterable)
		a.pushScope()
		a.scope.define(&Symbol{Name: s.Variable, Kind: SymbolVar, Type: "any", Token: s.Token, Used: true})
		a.analyzeBlock(s.Body)
		a.checkUnused()
		a.popScope()

	case *parser.BlockStmt:
		a.pushScope()
		a.analyzeBlock(s)
		a.checkUnused()
		a.popScope()

	case *parser.ExprStmt:
		a.inferExpr(s.Expr)
	}
}

func (a *Analyzer) inferExpr(expr parser.Expr) string {
	if expr == nil {
		return "void"
	}
	switch e := expr.(type) {
	case *parser.IntLit:
		return "int"
	case *parser.FloatLit:
		return "float"
	case *parser.StringLit:
		return "string"
	case *parser.BoolLit:
		return "bool"
	case *parser.NilLit:
		return "nil"
	case *parser.Identifier:
		sym, ok := a.scope.lookup(e.Name)
		if !ok {
			a.addDiagnostic(e.Token, protocol.SeverityError,
				fmt.Sprintf("undefined variable %q", e.Name))
			return "unknown"
		}
		sym.Used = true
		return sym.Type
	case *parser.BinaryExpr:
		left := a.inferExpr(e.Left)
		right := a.inferExpr(e.Right)
		switch e.Op {
		case "==", "!=", "<", "<=", ">", ">=", "&&", "||":
			return "bool"
		case "+":
			if left == "string" || right == "string" {
				return "string"
			}
			if left == "float" || right == "float" {
				return "float"
			}
			return "int"
		case "-", "*", "/", "%":
			if left == "float" || right == "float" {
				return "float"
			}
			return "int"
		}
		return left
	case *parser.UnaryExpr:
		t := a.inferExpr(e.Expr)
		if e.Op == "!" {
			return "bool"
		}
		return t
	case *parser.CallExpr:
		callee := a.inferExpr(e.Callee)
		for _, arg := range e.Args {
			a.inferExpr(arg)
		}
		// Look up function return type
		if ident, ok := e.Callee.(*parser.Identifier); ok {
			if sym, ok := a.scope.lookup(ident.Name); ok {
				return sym.ReturnType
			}
		}
		return callee
	case *parser.FieldAccess:
		objType := a.inferExpr(e.Object)
		// Look up struct field type
		if sym, ok := a.scope.lookup(objType); ok && sym.Kind == SymbolStruct {
			for _, f := range sym.Fields {
				if f.Name == e.Field {
					return f.Type
				}
			}
		}
		return "unknown"
	case *parser.IndexExpr:
		a.inferExpr(e.Object)
		a.inferExpr(e.Index)
		return "unknown"
	}
	return "unknown"
}

func (a *Analyzer) checkUnused() {
	for _, sym := range a.scope.symbols {
		if sym.Kind == SymbolVar && !sym.Used {
			a.addDiagnostic(sym.Token, protocol.SeverityWarning,
				fmt.Sprintf("variable %q declared but not used", sym.Name))
		}
	}
}

func (a *Analyzer) pushScope() {
	a.scope = newScope(a.scope)
}

func (a *Analyzer) popScope() {
	if a.scope.parent != nil {
		a.scope = a.scope.parent
	}
}

func (a *Analyzer) addDiagnostic(tok lexer.Token, severity protocol.DiagnosticSeverity, msg string) {
	a.diagnostics = append(a.diagnostics, protocol.Diagnostic{
		Range: protocol.Range{
			Start: protocol.Position{Line: tok.Line, Character: tok.Col},
			End:   protocol.Position{Line: tok.EndLine, Character: tok.EndCol},
		},
		Severity: severity,
		Source:   "nova-lsp",
		Message:  msg,
	})
}
