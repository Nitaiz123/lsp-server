// Package parser implements a recursive-descent parser for the Nova language.
// It produces an AST that the analyzer uses for type checking, symbol resolution,
// and LSP feature generation.
package parser

import (
	"fmt"

	"github.com/Nitaiz123/lsp-server/internal/lexer"
)

// ---- AST Node Types ----

// Node is the base interface for all AST nodes.
type Node interface {
	nodePos() lexer.Token // returns the token that starts this node
}

// Program is the root of the AST.
type Program struct {
	Imports   []*ImportDecl
	Structs   []*StructDecl
	Functions []*FuncDecl
	Stmts     []Stmt
}

// ImportDecl is an import statement.
type ImportDecl struct {
	Token lexer.Token
	Path  string
}

func (n *ImportDecl) nodePos() lexer.Token { return n.Token }

// StructDecl is a struct declaration.
type StructDecl struct {
	Token  lexer.Token
	Name   string
	Fields []*FieldDecl
}

func (n *StructDecl) nodePos() lexer.Token { return n.Token }

// FieldDecl is a struct field.
type FieldDecl struct {
	Token lexer.Token
	Name  string
	Type  TypeExpr
}

// FuncDecl is a function declaration.
type FuncDecl struct {
	Token      lexer.Token
	Name       string
	Params     []*ParamDecl
	ReturnType TypeExpr
	Body       *BlockStmt
}

func (n *FuncDecl) nodePos() lexer.Token { return n.Token }

// ParamDecl is a function parameter.
type ParamDecl struct {
	Token lexer.Token
	Name  string
	Type  TypeExpr
}

// TypeExpr represents a type annotation.
type TypeExpr struct {
	Token lexer.Token
	Name  string
}

// ---- Statements ----

// Stmt is the base interface for statements.
type Stmt interface {
	Node
	stmtNode()
}

// BlockStmt is a block of statements.
type BlockStmt struct {
	Token lexer.Token
	Stmts []Stmt
}

func (n *BlockStmt) nodePos() lexer.Token { return n.Token }
func (n *BlockStmt) stmtNode()            {}

// LetStmt is a variable declaration.
type LetStmt struct {
	Token   lexer.Token
	Name    string
	Type    *TypeExpr // optional
	IsConst bool
	Value   Expr
}

func (n *LetStmt) nodePos() lexer.Token { return n.Token }
func (n *LetStmt) stmtNode()            {}

// AssignStmt is an assignment.
type AssignStmt struct {
	Token  lexer.Token
	Target Expr
	Value  Expr
}

func (n *AssignStmt) nodePos() lexer.Token { return n.Token }
func (n *AssignStmt) stmtNode()            {}

// ReturnStmt is a return statement.
type ReturnStmt struct {
	Token lexer.Token
	Value Expr // nil for bare return
}

func (n *ReturnStmt) nodePos() lexer.Token { return n.Token }
func (n *ReturnStmt) stmtNode()            {}

// IfStmt is an if/else statement.
type IfStmt struct {
	Token     lexer.Token
	Condition Expr
	Then      *BlockStmt
	Else      Stmt // *BlockStmt or *IfStmt or nil
}

func (n *IfStmt) nodePos() lexer.Token { return n.Token }
func (n *IfStmt) stmtNode()            {}

// WhileStmt is a while loop.
type WhileStmt struct {
	Token     lexer.Token
	Condition Expr
	Body      *BlockStmt
}

func (n *WhileStmt) nodePos() lexer.Token { return n.Token }
func (n *WhileStmt) stmtNode()            {}

// ForStmt is a for-in loop.
type ForStmt struct {
	Token    lexer.Token
	Variable string
	Iterable Expr
	Body     *BlockStmt
}

func (n *ForStmt) nodePos() lexer.Token { return n.Token }
func (n *ForStmt) stmtNode()            {}

// ExprStmt is an expression used as a statement.
type ExprStmt struct {
	Token lexer.Token
	Expr  Expr
}

func (n *ExprStmt) nodePos() lexer.Token { return n.Token }
func (n *ExprStmt) stmtNode()            {}

// ---- Expressions ----

// Expr is the base interface for expressions.
type Expr interface {
	Node
	exprNode()
}

// IntLit is an integer literal.
type IntLit struct {
	Token lexer.Token
	Value int64
}

func (n *IntLit) nodePos() lexer.Token { return n.Token }
func (n *IntLit) exprNode()            {}

// FloatLit is a float literal.
type FloatLit struct {
	Token lexer.Token
	Value float64
}

func (n *FloatLit) nodePos() lexer.Token { return n.Token }
func (n *FloatLit) exprNode()            {}

// StringLit is a string literal.
type StringLit struct {
	Token lexer.Token
	Value string
}

func (n *StringLit) nodePos() lexer.Token { return n.Token }
func (n *StringLit) exprNode()            {}

// BoolLit is a boolean literal.
type BoolLit struct {
	Token lexer.Token
	Value bool
}

func (n *BoolLit) nodePos() lexer.Token { return n.Token }
func (n *BoolLit) exprNode()            {}

// NilLit is a nil literal.
type NilLit struct {
	Token lexer.Token
}

func (n *NilLit) nodePos() lexer.Token { return n.Token }
func (n *NilLit) exprNode()            {}

// Identifier is a variable or function reference.
type Identifier struct {
	Token lexer.Token
	Name  string
}

func (n *Identifier) nodePos() lexer.Token { return n.Token }
func (n *Identifier) exprNode()            {}

// BinaryExpr is a binary operation.
type BinaryExpr struct {
	Token lexer.Token
	Op    string
	Left  Expr
	Right Expr
}

func (n *BinaryExpr) nodePos() lexer.Token { return n.Token }
func (n *BinaryExpr) exprNode()            {}

// UnaryExpr is a unary operation.
type UnaryExpr struct {
	Token lexer.Token
	Op    string
	Expr  Expr
}

func (n *UnaryExpr) nodePos() lexer.Token { return n.Token }
func (n *UnaryExpr) exprNode()            {}

// CallExpr is a function call.
type CallExpr struct {
	Token  lexer.Token
	Callee Expr
	Args   []Expr
}

func (n *CallExpr) nodePos() lexer.Token { return n.Token }
func (n *CallExpr) exprNode()            {}

// FieldAccess is a field access (obj.field).
type FieldAccess struct {
	Token  lexer.Token
	Object Expr
	Field  string
}

func (n *FieldAccess) nodePos() lexer.Token { return n.Token }
func (n *FieldAccess) exprNode()            {}

// IndexExpr is an index expression (arr[i]).
type IndexExpr struct {
	Token  lexer.Token
	Object Expr
	Index  Expr
}

func (n *IndexExpr) nodePos() lexer.Token { return n.Token }
func (n *IndexExpr) exprNode()            {}

// ---- Parser ----

// ParseError is a parse error with position.
type ParseError struct {
	Message string
	Token   lexer.Token
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("parse error at %d:%d: %s", e.Token.Line, e.Token.Col, e.Message)
}

// Parser is a recursive-descent parser for Nova.
type Parser struct {
	tokens  []lexer.Token
	pos     int
	errors  []*ParseError
}

// New creates a new parser from a token slice.
func New(tokens []lexer.Token) *Parser {
	return &Parser{tokens: tokens}
}

// Parse parses the token stream into a Program AST.
func (p *Parser) Parse() (*Program, []*ParseError) {
	prog := &Program{}
	for !p.atEnd() {
		switch p.peek().Type {
		case lexer.TokenImport:
			if imp := p.parseImport(); imp != nil {
				prog.Imports = append(prog.Imports, imp)
			}
		case lexer.TokenStruct:
			if s := p.parseStruct(); s != nil {
				prog.Structs = append(prog.Structs, s)
			}
		case lexer.TokenFn:
			if f := p.parseFunc(); f != nil {
				prog.Functions = append(prog.Functions, f)
			}
		default:
			if stmt := p.parseStmt(); stmt != nil {
				prog.Stmts = append(prog.Stmts, stmt)
			}
		}
	}
	return prog, p.errors
}

func (p *Parser) parseImport() *ImportDecl {
	tok := p.consume(lexer.TokenImport)
	path := p.consume(lexer.TokenString)
	return &ImportDecl{Token: tok, Path: path.Lexeme}
}

func (p *Parser) parseStruct() *StructDecl {
	tok := p.consume(lexer.TokenStruct)
	name := p.consume(lexer.TokenIdent)
	p.consume(lexer.TokenLBrace)
	var fields []*FieldDecl
	for !p.atEnd() && p.peek().Type != lexer.TokenRBrace {
		fTok := p.consume(lexer.TokenIdent)
		p.consume(lexer.TokenColon)
		typ := p.parseType()
		fields = append(fields, &FieldDecl{Token: fTok, Name: fTok.Lexeme, Type: typ})
	}
	p.consume(lexer.TokenRBrace)
	return &StructDecl{Token: tok, Name: name.Lexeme, Fields: fields}
}

func (p *Parser) parseFunc() *FuncDecl {
	tok := p.consume(lexer.TokenFn)
	name := p.consume(lexer.TokenIdent)
	p.consume(lexer.TokenLParen)
	var params []*ParamDecl
	for !p.atEnd() && p.peek().Type != lexer.TokenRParen {
		pTok := p.consume(lexer.TokenIdent)
		p.consume(lexer.TokenColon)
		typ := p.parseType()
		params = append(params, &ParamDecl{Token: pTok, Name: pTok.Lexeme, Type: typ})
		if p.peek().Type == lexer.TokenComma {
			p.advance()
		}
	}
	p.consume(lexer.TokenRParen)
	var retType TypeExpr
	if p.peek().Type == lexer.TokenArrow {
		p.advance()
		retType = p.parseType()
	}
	body := p.parseBlock()
	return &FuncDecl{Token: tok, Name: name.Lexeme, Params: params, ReturnType: retType, Body: body}
}

func (p *Parser) parseType() TypeExpr {
	tok := p.advance()
	return TypeExpr{Token: tok, Name: tok.Lexeme}
}

func (p *Parser) parseBlock() *BlockStmt {
	tok := p.consume(lexer.TokenLBrace)
	var stmts []Stmt
	for !p.atEnd() && p.peek().Type != lexer.TokenRBrace {
		if stmt := p.parseStmt(); stmt != nil {
			stmts = append(stmts, stmt)
		}
	}
	p.consume(lexer.TokenRBrace)
	return &BlockStmt{Token: tok, Stmts: stmts}
}

func (p *Parser) parseStmt() Stmt {
	switch p.peek().Type {
	case lexer.TokenLet:
		return p.parseLet(false)
	case lexer.TokenConst:
		return p.parseLet(true)
	case lexer.TokenReturn:
		return p.parseReturn()
	case lexer.TokenIf:
		return p.parseIf()
	case lexer.TokenWhile:
		return p.parseWhile()
	case lexer.TokenFor:
		return p.parseFor()
	case lexer.TokenLBrace:
		return p.parseBlock()
	default:
		return p.parseExprOrAssign()
	}
}

func (p *Parser) parseLet(isConst bool) *LetStmt {
	tok := p.advance() // let or const
	name := p.consume(lexer.TokenIdent)
	var typ *TypeExpr
	if p.peek().Type == lexer.TokenColon {
		p.advance()
		t := p.parseType()
		typ = &t
	}
	p.consume(lexer.TokenAssign)
	val := p.parseExpr()
	return &LetStmt{Token: tok, Name: name.Lexeme, Type: typ, IsConst: isConst, Value: val}
}

func (p *Parser) parseReturn() *ReturnStmt {
	tok := p.consume(lexer.TokenReturn)
	if p.atEnd() || p.peek().Type == lexer.TokenRBrace {
		return &ReturnStmt{Token: tok}
	}
	val := p.parseExpr()
	return &ReturnStmt{Token: tok, Value: val}
}

func (p *Parser) parseIf() *IfStmt {
	tok := p.consume(lexer.TokenIf)
	cond := p.parseExpr()
	then := p.parseBlock()
	var elseBranch Stmt
	if p.peek().Type == lexer.TokenElse {
		p.advance()
		if p.peek().Type == lexer.TokenIf {
			elseBranch = p.parseIf()
		} else {
			elseBranch = p.parseBlock()
		}
	}
	return &IfStmt{Token: tok, Condition: cond, Then: then, Else: elseBranch}
}

func (p *Parser) parseWhile() *WhileStmt {
	tok := p.consume(lexer.TokenWhile)
	cond := p.parseExpr()
	body := p.parseBlock()
	return &WhileStmt{Token: tok, Condition: cond, Body: body}
}

func (p *Parser) parseFor() *ForStmt {
	tok := p.consume(lexer.TokenFor)
	varTok := p.consume(lexer.TokenIdent)
	p.consume(lexer.TokenIn)
	iter := p.parseExpr()
	body := p.parseBlock()
	return &ForStmt{Token: tok, Variable: varTok.Lexeme, Iterable: iter, Body: body}
}

func (p *Parser) parseExprOrAssign() Stmt {
	tok := p.peek()
	expr := p.parseExpr()
	if p.peek().Type == lexer.TokenAssign {
		p.advance()
		val := p.parseExpr()
		return &AssignStmt{Token: tok, Target: expr, Value: val}
	}
	return &ExprStmt{Token: tok, Expr: expr}
}

// parseExpr parses an expression with operator precedence (Pratt parser).
func (p *Parser) parseExpr() Expr {
	return p.parseOr()
}

func (p *Parser) parseOr() Expr {
	left := p.parseAnd()
	for p.peek().Type == lexer.TokenOr {
		op := p.advance()
		right := p.parseAnd()
		left = &BinaryExpr{Token: op, Op: "||", Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseAnd() Expr {
	left := p.parseEquality()
	for p.peek().Type == lexer.TokenAnd {
		op := p.advance()
		right := p.parseEquality()
		left = &BinaryExpr{Token: op, Op: "&&", Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseEquality() Expr {
	left := p.parseComparison()
	for p.peek().Type == lexer.TokenEq || p.peek().Type == lexer.TokenNeq {
		op := p.advance()
		right := p.parseComparison()
		left = &BinaryExpr{Token: op, Op: op.Lexeme, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseComparison() Expr {
	left := p.parseAddSub()
	for p.peek().Type == lexer.TokenLt || p.peek().Type == lexer.TokenLte ||
		p.peek().Type == lexer.TokenGt || p.peek().Type == lexer.TokenGte {
		op := p.advance()
		right := p.parseAddSub()
		left = &BinaryExpr{Token: op, Op: op.Lexeme, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseAddSub() Expr {
	left := p.parseMulDiv()
	for p.peek().Type == lexer.TokenPlus || p.peek().Type == lexer.TokenMinus {
		op := p.advance()
		right := p.parseMulDiv()
		left = &BinaryExpr{Token: op, Op: op.Lexeme, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseMulDiv() Expr {
	left := p.parseUnary()
	for p.peek().Type == lexer.TokenStar || p.peek().Type == lexer.TokenSlash ||
		p.peek().Type == lexer.TokenPercent {
		op := p.advance()
		right := p.parseUnary()
		left = &BinaryExpr{Token: op, Op: op.Lexeme, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseUnary() Expr {
	if p.peek().Type == lexer.TokenNot || p.peek().Type == lexer.TokenMinus {
		op := p.advance()
		expr := p.parseUnary()
		return &UnaryExpr{Token: op, Op: op.Lexeme, Expr: expr}
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() Expr {
	expr := p.parsePrimary()
	for {
		switch p.peek().Type {
		case lexer.TokenDot:
			p.advance()
			field := p.consume(lexer.TokenIdent)
			if p.peek().Type == lexer.TokenLParen {
				// Method call
				p.advance()
				args := p.parseArgs()
				p.consume(lexer.TokenRParen)
				expr = &CallExpr{Token: field, Callee: &FieldAccess{Token: field, Object: expr, Field: field.Lexeme}, Args: args}
			} else {
				expr = &FieldAccess{Token: field, Object: expr, Field: field.Lexeme}
			}
		case lexer.TokenLParen:
			tok := p.advance()
			args := p.parseArgs()
			p.consume(lexer.TokenRParen)
			expr = &CallExpr{Token: tok, Callee: expr, Args: args}
		case lexer.TokenLBracket:
			tok := p.advance()
			idx := p.parseExpr()
			p.consume(lexer.TokenRBracket)
			expr = &IndexExpr{Token: tok, Object: expr, Index: idx}
		default:
			return expr
		}
	}
}

func (p *Parser) parsePrimary() Expr {
	tok := p.peek()
	switch tok.Type {
	case lexer.TokenInt:
		p.advance()
		var v int64
		fmt.Sscanf(tok.Lexeme, "%d", &v)
		return &IntLit{Token: tok, Value: v}
	case lexer.TokenFloat:
		p.advance()
		var v float64
		fmt.Sscanf(tok.Lexeme, "%f", &v)
		return &FloatLit{Token: tok, Value: v}
	case lexer.TokenString:
		p.advance()
		return &StringLit{Token: tok, Value: tok.Lexeme}
	case lexer.TokenTrue:
		p.advance()
		return &BoolLit{Token: tok, Value: true}
	case lexer.TokenFalse:
		p.advance()
		return &BoolLit{Token: tok, Value: false}
	case lexer.TokenNil:
		p.advance()
		return &NilLit{Token: tok}
	case lexer.TokenIdent:
		p.advance()
		return &Identifier{Token: tok, Name: tok.Lexeme}
	case lexer.TokenLParen:
		p.advance()
		expr := p.parseExpr()
		p.consume(lexer.TokenRParen)
		return expr
	default:
		p.error(fmt.Sprintf("unexpected token %q in expression", tok.Lexeme), tok)
		p.advance()
		return &NilLit{Token: tok}
	}
}

func (p *Parser) parseArgs() []Expr {
	var args []Expr
	for !p.atEnd() && p.peek().Type != lexer.TokenRParen {
		args = append(args, p.parseExpr())
		if p.peek().Type == lexer.TokenComma {
			p.advance()
		}
	}
	return args
}

// ---- Helpers ----

func (p *Parser) peek() lexer.Token {
	if p.pos >= len(p.tokens) {
		return lexer.Token{Type: lexer.TokenEOF}
	}
	return p.tokens[p.pos]
}

func (p *Parser) advance() lexer.Token {
	tok := p.peek()
	if !p.atEnd() {
		p.pos++
	}
	return tok
}

func (p *Parser) consume(tt lexer.TokenType) lexer.Token {
	tok := p.peek()
	if tok.Type != tt {
		p.error(fmt.Sprintf("expected %s, got %q", tt, tok.Lexeme), tok)
		return tok
	}
	return p.advance()
}

func (p *Parser) atEnd() bool {
	return p.pos >= len(p.tokens) || p.tokens[p.pos].Type == lexer.TokenEOF
}

func (p *Parser) error(msg string, tok lexer.Token) {
	p.errors = append(p.errors, &ParseError{Message: msg, Token: tok})
}
