package settings

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	FolderKindNotes = "notes"
	FolderKindCode  = "code"
)

var FolderKinds = []string{FolderKindNotes, FolderKindCode}

var codeManifests = []string{
	"go.mod", "package.json", "deno.json", "Cargo.toml", "pyproject.toml", "setup.py",
	"pom.xml", "build.gradle", "build.gradle.kts", "CMakeLists.txt", "meson.build", "Gemfile", "composer.json",
	"mix.exs", "Package.swift", "pubspec.yaml", "stack.yaml", "dune-project", "build.zig",
}

var codeManifestExtensions = []string{".csproj", ".fsproj", ".vbproj", ".sln", ".cabal", ".gemspec", ".nimble"}

var sourceExtensions = []string{
	".go", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".py", ".rs", ".java", ".kt", ".scala", ".c", ".h",
	".cc", ".cpp", ".hpp", ".cs", ".fs", ".rb", ".php", ".swift", ".m", ".zig", ".hs", ".ml", ".ex", ".exs",
	".erl", ".clj", ".lua", ".dart", ".sh", ".bash", ".ps1", ".pl", ".r", ".jl", ".vue", ".svelte",
}

const minSourceFiles = 3

type Project struct {
	Root   string
	Kind   string
	Getenv func(string) string
	Names  func(dir string) []string
	Files  []string
}

func CodeProject(p Project) bool {
	switch p.Kind {
	case FolderKindNotes:
		return false
	case FolderKindCode:
		return true
	}
	if p.Root == "" {
		return false
	}
	for at := filepath.Clean(p.Root); !HomeLike(at, p.Getenv); at = filepath.Dir(at) {
		if slices.ContainsFunc(p.Names(at), codeManifest) {
			return true
		}
	}
	return mostlySource(p.Files)
}

func SourceFile(name string) bool {
	return slices.Contains(sourceExtensions, strings.ToLower(path.Ext(name)))
}

func codeManifest(name string) bool {
	return slices.Contains(codeManifests, name) || slices.Contains(codeManifestExtensions, strings.ToLower(path.Ext(name)))
}

var documentExtensions = []string{".md", ".markdown", ".csv", ".tsv", ".txt", ".org"}

const substantialDocuments = 3

func mostlySource(files []string) bool {
	source, documents := 0, 0
	for _, file := range files {
		switch {
		case SourceFile(file):
			source++
		case slices.Contains(documentExtensions, strings.ToLower(path.Ext(file))):
			documents++
		}
	}
	if documents >= substantialDocuments {
		return source > 2*documents
	}
	return source >= minSourceFiles && source > documents
}
