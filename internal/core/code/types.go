package code

import (
	"context"

	"mdoffice/internal/core/buffer"
)

type SymbolKind int

const (
	SymbolUnknown SymbolKind = iota
	SymbolFunction
	SymbolMethod
	SymbolType
	SymbolStruct
	SymbolInterface
	SymbolClass
	SymbolEnum
	SymbolConstant
	SymbolVariable
	SymbolField
	SymbolModule
	SymbolKey
	SymbolMacro
)

type Symbol struct {
	Name      string
	Kind      SymbolKind
	Path      string
	Container string
	Range     buffer.Range
	Select    buffer.Range
	Depth     int
	Detail    string
}

type Location struct {
	Path  string
	Range buffer.Range
}

type Severity int

const (
	SeverityError Severity = iota + 1
	SeverityWarning
	SeverityInformation
	SeverityHint
)

type Diagnostic struct {
	Range    buffer.Range
	Severity Severity
	Message  string
	Source   string
	Code     string
}

type ServerSpec struct {
	Language string
	Name     string
	Command  string
	Args     []string
}

type ServerEvents struct {
	Diagnostics func(path string, diags []Diagnostic)
	Exited      func(err error)
}

type LanguageServer interface {
	Name() string
	Open(path, languageID string, lines []string, version int)
	Change(path string, edit LineEdit, version int)
	Close(path string)
	Definition(ctx context.Context, path string, pos buffer.Pos) ([]Location, error)
	References(ctx context.Context, path string, pos buffer.Pos) ([]Location, error)
	Hover(ctx context.Context, path string, pos buffer.Pos) (string, error)
	DocumentSymbols(ctx context.Context, path string) ([]Symbol, error)
	WorkspaceSymbols(ctx context.Context, query string) ([]Symbol, error)
	Shutdown(ctx context.Context) error
}

type LanguageServers interface {
	Find(language string) (ServerSpec, bool)
	Start(ctx context.Context, spec ServerSpec, root string, events ServerEvents) (LanguageServer, error)
}
