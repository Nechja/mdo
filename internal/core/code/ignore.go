package code

var defaultSkippedDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".jj": true,
	"node_modules": true, "vendor": true, "target": true, "dist": true,
	".venv": true, "venv": true, "__pycache__": true, ".mypy_cache": true, ".pytest_cache": true,
	".tox": true, ".next": true, ".nuxt": true, ".gradle": true, ".idea": true, ".cache": true,
	".terraform": true, "bower_components": true, ".svelte-kit": true, ".parcel-cache": true,
}

func SkippedByDefault(name string) bool { return defaultSkippedDirs[name] }

var projectMarkers = []string{
	".git", "go.mod", "go.work", "package.json", "Cargo.toml", "pyproject.toml", "setup.py", "setup.cfg",
	"requirements.txt", "pom.xml", "build.gradle", "build.gradle.kts", "CMakeLists.txt", "Makefile",
	"meson.build", "composer.json", "Gemfile", "mix.exs", "deno.json", "tsconfig.json", ".hg", "pubspec.yaml",
	"Package.swift", "stack.yaml", "dune-project", "build.zig", "flake.nix",
}

func IsProjectMarker(name string) bool {
	for _, m := range projectMarkers {
		if m == name {
			return true
		}
	}
	return false
}
