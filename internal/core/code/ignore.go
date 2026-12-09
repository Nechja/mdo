package code

var defaultSkippedDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".jj": true,
	"node_modules": true, "vendor": true, "target": true, "dist": true,
	".venv": true, "venv": true, "__pycache__": true, ".mypy_cache": true, ".pytest_cache": true,
	".tox": true, ".next": true, ".nuxt": true, ".gradle": true, ".idea": true, ".cache": true,
	".terraform": true, "bower_components": true, ".svelte-kit": true, ".parcel-cache": true,
}

func SkippedByDefault(name string) bool { return defaultSkippedDirs[name] }
