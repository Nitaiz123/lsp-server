// Package lexer implements a lexer for the Nova language.
//
// Nova is a statically-typed language with a clean syntax designed to
// demonstrate LSP features. It supports:
//   - Functions with typed parameters and return types
//   - Variables (let/const)
//   - Control flow (if/else, while, for, return)
//   - Types: int, float, bool, string, void
//   - Structs and methods
//   - Import statements
//
// Example Nova program:
//
//	import "math"
//
//	struct Point {
//	    x: int
//	    y: int
//	}
//
//	fn distance(a: Point, b: Point) -> float {
//	    let dx = a.x - b.x
//	    let dy = a.y - b.y
//	    return math.sqrt(dx*dx + dy*dy)
//	}
package lexer

import (
	"fmt"
	"strings"
	"unicode"
)

// TokenType identifies the type of a lexical token.
type TokenType int

const (
	// Literals
	TokenInt    TokenType = iota // 42
	TokenFloat                   // 3.14
	TokenString                  // "hello"
	TokenBool                    // true, false
	TokenIdent                   // identifier

	// Keywords
	TokenFn
	TokenLet
	TokenConst
	TokenReturn
	TokenIf
	TokenElse
	TokenWhile
	TokenFor
	TokenIn
	TokenStruct
	TokenImport
	TokenTrue
	TokenFalse
	TokenNil

	// Types
	TokenTypeInt
	TokenTypeFloat
	TokenTypeBool
	TokenTypeString
	TokenTypeVoid

	// Operators
	TokenPlus     // +
	TokenMinus    // -
	TokenStar     // *
	TokenSlash    // /
	TokenPercent  // %
	TokenEq       // ==
	TokenNeq      // !=
	TokenLt       // <
	TokenLte      // <=
	TokenGt       // >
	TokenGte      // >=
	TokenAnd      // &&
	TokenOr       // ||
	TokenNot      // !
	TokenAssign   // =
	TokenArrow    // ->
	TokenDot      // .
	TokenComma    // ,
	TokenColon    // :
	TokenSemicolon // ;

	// Delimiters
	TokenLParen   // (
	TokenRParen   // )
	TokenLBrace   // {
	TokenRBrace   // }
	TokenLBracket // [
	TokenRBracket // ]

	// Special
	TokenEOF
	TokenError
	TokenComment
	TokenNewline
)

var tokenNames = map[TokenType]string{
	TokenInt: "INT", TokenFloat: "FLOAT", TokenString: "STRING",
	TokenBool: "BOOL", TokenIdent: "IDENT",
	TokenFn: "fn", TokenLet: "let", TokenConst: "const",
	TokenReturn: "return", TokenIf: "if", TokenElse: "else",
	TokenWhile: "while", TokenFor: "for", TokenIn: "in",
	TokenStruct: "struct", TokenImport: "import",
	TokenTrue: "true", TokenFalse: "false", TokenNil: "nil",
	TokenTypeInt: "int", TokenTypeFloat: "float", TokenTypeBool: "bool",
	TokenTypeString: "string", TokenTypeVoid: "void",
	TokenPlus: "+", TokenMinus: "-", TokenStar: "*", TokenSlash: "/",
	TokenPercent: "%", TokenEq: "==", TokenNeq: "!=",
	TokenLt: "<", TokenLte: "<=", TokenGt: ">", TokenGte: ">=",
	TokenAnd: "&&", TokenOr: "||", TokenNot: "!",
	TokenAssign: "=", TokenArrow: "->", TokenDot: ".",
	TokenComma: ",", TokenColon: ":", TokenSemicolon: ";",
	TokenLParen: "(", TokenRParen: ")", TokenLBrace: "{", TokenRBrace: "}",
	TokenLBracket: "[", TokenRBracket: "]",
	TokenEOF: "EOF", TokenError: "ERROR", TokenComment: "COMMENT",
}

func (t TokenType) String() string {
	if s, ok := tokenNames[t]; ok {
		return s
	}
	return fmt.Sprintf("TOKEN(%d)", int(t))
}

var keywords = map[string]TokenType{
	"fn": TokenFn, "let": TokenLet, "const": TokenConst,
	"return": TokenReturn, "if": TokenIf, "else": TokenElse,
	"while": TokenWhile, "for": TokenFor, "in": TokenIn,
	"struct": TokenStruct, "import": TokenImport,
	"true": TokenTrue, "false": TokenFalse, "nil": TokenNil,
	"int": TokenTypeInt, "float": TokenTypeFloat, "bool": TokenTypeBool,
	"string": TokenTypeString, "void": TokenTypeVoid,
}

// IsKeyword returns true if the token type is a keyword.
func IsKeyword(t TokenType) bool {
	return t >= TokenFn && t <= TokenTypeVoid
}

// Token is a lexical token with position information.
type Token struct {
	Type    TokenType
	Lexeme  string
	Line    int // 0-indexed (LSP convention)
	Col     int // 0-indexed
	EndLine int
	EndCol  int
}

func (t Token) String() string {
	return fmt.Sprintf("Token{%s %q line=%d col=%d}", t.Type, t.Lexeme, t.Line, t.Col)
}

// Lexer tokenizes Nova source code.
type Lexer struct {
	source  []rune
	pos     int
	line    int
	col     int
	tokens  []Token
	errors  []LexError
}

// LexError is a lexer error with position.
type LexError struct {
	Message string
	Line    int
	Col     int
}

func (e LexError) Error() string {
	return fmt.Sprintf("lex error at %d:%d: %s", e.Line, e.Col, e.Message)
}

// New creates a new lexer for the given source.
func New(source string) *Lexer {
	return &Lexer{source: []rune(source)}
}

// Tokenize lexes the entire source and returns all tokens.
func (l *Lexer) Tokenize() ([]Token, []LexError) {
	for !l.atEnd() {
		l.skipWhitespace()
		if l.atEnd() {
			break
		}
		tok := l.nextToken()
		if tok.Type != TokenComment {
			l.tokens = append(l.tokens, tok)
		}
	}
	l.tokens = append(l.tokens, Token{Type: TokenEOF, Line: l.line, Col: l.col})
	return l.tokens, l.errors
}

func (l *Lexer) nextToken() Token {
	startLine, startCol := l.line, l.col
	ch := l.advance()

	switch {
	case ch == '"':
		return l.string(startLine, startCol)
	case unicode.IsDigit(ch):
		return l.number(ch, startLine, startCol)
	case unicode.IsLetter(ch) || ch == '_':
		return l.ident(ch, startLine, startCol)
	case ch == '/':
		if l.peek() == '/' {
			return l.lineComment(startLine, startCol)
		} else if l.peek() == '*' {
			return l.blockComment(startLine, startCol)
		}
		return l.makeToken(TokenSlash, "/", startLine, startCol)
	case ch == '+':
		return l.makeToken(TokenPlus, "+", startLine, startCol)
	case ch == '-':
		if l.peek() == '>' {
			l.advance()
			return l.makeToken(TokenArrow, "->", startLine, startCol)
		}
		return l.makeToken(TokenMinus, "-", startLine, startCol)
	case ch == '*':
		return l.makeToken(TokenStar, "*", startLine, startCol)
	case ch == '%':
		return l.makeToken(TokenPercent, "%", startLine, startCol)
	case ch == '=':
		if l.peek() == '=' {
			l.advance()
			return l.makeToken(TokenEq, "==", startLine, startCol)
		}
		return l.makeToken(TokenAssign, "=", startLine, startCol)
	case ch == '!':
		if l.peek() == '=' {
			l.advance()
			return l.makeToken(TokenNeq, "!=", startLine, startCol)
		}
		return l.makeToken(TokenNot, "!", startLine, startCol)
	case ch == '<':
		if l.peek() == '=' {
			l.advance()
			return l.makeToken(TokenLte, "<=", startLine, startCol)
		}
		return l.makeToken(TokenLt, "<", startLine, startCol)
	case ch == '>':
		if l.peek() == '=' {
			l.advance()
			return l.makeToken(TokenGte, ">=", startLine, startCol)
		}
		return l.makeToken(TokenGt, ">", startLine, startCol)
	case ch == '&' && l.peek() == '&':
		l.advance()
		return l.makeToken(TokenAnd, "&&", startLine, startCol)
	case ch == '|' && l.peek() == '|':
		l.advance()
		return l.makeToken(TokenOr, "||", startLine, startCol)
	case ch == '.':
		return l.makeToken(TokenDot, ".", startLine, startCol)
	case ch == ',':
		return l.makeToken(TokenComma, ",", startLine, startCol)
	case ch == ':':
		return l.makeToken(TokenColon, ":", startLine, startCol)
	case ch == ';':
		return l.makeToken(TokenSemicolon, ";", startLine, startCol)
	case ch == '(':
		return l.makeToken(TokenLParen, "(", startLine, startCol)
	case ch == ')':
		return l.makeToken(TokenRParen, ")", startLine, startCol)
	case ch == '{':
		return l.makeToken(TokenLBrace, "{", startLine, startCol)
	case ch == '}':
		return l.makeToken(TokenRBrace, "}", startLine, startCol)
	case ch == '[':
		return l.makeToken(TokenLBracket, "[", startLine, startCol)
	case ch == ']':
		return l.makeToken(TokenRBracket, "]", startLine, startCol)
	default:
		l.errors = append(l.errors, LexError{
			Message: fmt.Sprintf("unexpected character %q", ch),
			Line:    startLine,
			Col:     startCol,
		})
		return l.makeToken(TokenError, string(ch), startLine, startCol)
	}
}

func (l *Lexer) string(startLine, startCol int) Token {
	var sb strings.Builder
	sb.WriteRune('"')
	for !l.atEnd() && l.peek() != '"' {
		ch := l.advance()
		if ch == '\\' && !l.atEnd() {
			esc := l.advance()
			sb.WriteRune('\\')
			sb.WriteRune(esc)
		} else {
			sb.WriteRune(ch)
		}
	}
	if l.atEnd() {
		l.errors = append(l.errors, LexError{"unterminated string", startLine, startCol})
		return l.makeToken(TokenError, sb.String(), startLine, startCol)
	}
	l.advance() // closing "
	sb.WriteRune('"')
	return l.makeToken(TokenString, sb.String(), startLine, startCol)
}

func (l *Lexer) number(first rune, startLine, startCol int) Token {
	var sb strings.Builder
	sb.WriteRune(first)
	isFloat := false
	for !l.atEnd() && (unicode.IsDigit(l.peek()) || (l.peek() == '.' && !isFloat)) {
		ch := l.advance()
		if ch == '.' {
			isFloat = true
		}
		sb.WriteRune(ch)
	}
	if isFloat {
		return l.makeToken(TokenFloat, sb.String(), startLine, startCol)
	}
	return l.makeToken(TokenInt, sb.String(), startLine, startCol)
}

func (l *Lexer) ident(first rune, startLine, startCol int) Token {
	var sb strings.Builder
	sb.WriteRune(first)
	for !l.atEnd() && (unicode.IsLetter(l.peek()) || unicode.IsDigit(l.peek()) || l.peek() == '_') {
		sb.WriteRune(l.advance())
	}
	word := sb.String()
	if tt, ok := keywords[word]; ok {
		return l.makeToken(tt, word, startLine, startCol)
	}
	return l.makeToken(TokenIdent, word, startLine, startCol)
}

func (l *Lexer) lineComment(startLine, startCol int) Token {
	var sb strings.Builder
	sb.WriteString("//")
	for !l.atEnd() && l.peek() != '\n' {
		sb.WriteRune(l.advance())
	}
	return l.makeToken(TokenComment, sb.String(), startLine, startCol)
}

func (l *Lexer) blockComment(startLine, startCol int) Token {
	var sb strings.Builder
	sb.WriteString("/*")
	l.advance() // consume '*'
	for !l.atEnd() {
		ch := l.advance()
		sb.WriteRune(ch)
		if ch == '*' && l.peek() == '/' {
			sb.WriteRune(l.advance())
			break
		}
	}
	return l.makeToken(TokenComment, sb.String(), startLine, startCol)
}

func (l *Lexer) skipWhitespace() {
	for !l.atEnd() {
		ch := l.peek()
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			l.advance()
		} else {
			break
		}
	}
}

func (l *Lexer) advance() rune {
	ch := l.source[l.pos]
	l.pos++
	if ch == '\n' {
		l.line++
		l.col = 0
	} else {
		l.col++
	}
	return ch
}

func (l *Lexer) peek() rune {
	if l.atEnd() {
		return 0
	}
	return l.source[l.pos]
}

func (l *Lexer) atEnd() bool {
	return l.pos >= len(l.source)
}

func (l *Lexer) makeToken(tt TokenType, lexeme string, startLine, startCol int) Token {
	return Token{
		Type:    tt,
		Lexeme:  lexeme,
		Line:    startLine,
		Col:     startCol,
		EndLine: l.line,
		EndCol:  l.col,
	}
}
