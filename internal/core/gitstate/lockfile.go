package gitstate

import (
	"path"
	"strings"
)

var lockfileTools = map[string]string{
	"pnpm-lock.yaml":    "pnpm install",
	"package-lock.json": "npm install",
	"yarn.lock":         "yarn install",
	"bun.lock":          "bun install",
	"cargo.lock":        "cargo update --workspace",
	"go.sum":            "go mod tidy",
	"poetry.lock":       "poetry lock",
	"uv.lock":           "uv lock",
	"pipfile.lock":      "pipenv lock",
	"gemfile.lock":      "bundle install",
	"composer.lock":     "composer update --lock",
	"podfile.lock":      "pod install",
	"mix.lock":          "mix deps.get",
	"flake.lock":        "nix flake lock",
	"pubspec.lock":      "dart pub get",
}

func LockfileTool(file string) (string, bool) {
	tool, ok := lockfileTools[strings.ToLower(path.Base(file))]
	return tool, ok
}
