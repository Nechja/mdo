package launch

import (
	"fmt"
	"strconv"
	"strings"
)

type target struct {
	path      string
	line, col int
}

type arguments struct {
	targets    []target
	theme      string
	configDir  string
	version    bool
	help       bool
	listThemes bool
	collection string
}

const usage = `mdo: Write, Mathlines, Deck and Pixels for plain Markdown files.

Usage:
  mdo [options] [path…] [+LINE[:COL]]

  mdo                    open the current folder as your notes folder (from your
                         home folder: the notes folder set in Preferences, if any)
  mdo notes/             open that folder
  mdo todo.md            open a file in the folder you started mdo in if it holds
                         the file, else the notes folder set in Preferences if it
                         holds the file, else the nearest folder above it with
                         .mdo, .obsidian or .git, else the file's own folder
  mdo todo.md:12:4       open a file at line 12, column 4
  mdo +12 todo.md        the same, the way editors usually take it
  mdo mcp [folder]       serve a notes folder to AI agents (see mdo mcp --help)

Options:
  --theme NAME           start with this theme (see --list-themes)
  --config-dir DIR       read and write settings in DIR
  --list-themes [GROUP]  print the available themes, by collection, and exit
  --version              print the version and exit
  --help                 show this help

Environment:
  MDO_CONFIG_DIR=DIR     the same as --config-dir
`

const helpFooter = `
Files:
  settings               %s
  session, recovery, log %s

Inside mdo: F1 runs any command, Ctrl+F1 lists the keys, Ctrl+Q quits.
`

func parseArguments(args []string) (arguments, error) {
	var out arguments
	var pending *target
	valueOf := func(i *int, name, inline string, hasInline bool) (string, error) {
		if hasInline {
			return inline, nil
		}
		if *i+1 >= len(args) {
			return "", fmt.Errorf("%s needs a value", name)
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, inline, hasInline := strings.Cut(arg, "=")
		switch {
		case arg == "--":
			for _, rest := range args[i+1:] {
				out.targets = append(out.targets, target{path: rest})
			}
			return out, nil
		case name == "--theme" || name == "-theme":
			v, err := valueOf(&i, "--theme", inline, hasInline)
			if err != nil {
				return out, err
			}
			out.theme = v
		case name == "--config-dir" || name == "-config-dir":
			v, err := valueOf(&i, "--config-dir", inline, hasInline)
			if err != nil {
				return out, err
			}
			out.configDir = v
		case arg == "--version" || arg == "-version" || arg == "-v":
			out.version = true
		case arg == "--help" || arg == "-help" || arg == "-h":
			out.help = true
		case name == "--list-themes" || name == "-list-themes":
			out.listThemes = true
			switch {
			case hasInline:
				out.collection = inline
			case i+1 < len(args) && !strings.HasPrefix(args[i+1], "-"):
				i++
				out.collection = args[i]
			}
		case strings.HasPrefix(arg, "+") && len(arg) > 1:
			line, col, ok := parsePosition(arg[1:])
			if !ok {
				return out, fmt.Errorf("%s is not +LINE or +LINE:COL", arg)
			}
			pending = &target{line: line, col: col}
			if n := len(out.targets); n > 0 && out.targets[n-1].line == 0 {
				out.targets[n-1].line, out.targets[n-1].col = line, col
				pending = nil
			}
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			return out, fmt.Errorf("unknown option %s", arg)
		default:
			t := splitTarget(arg)
			if pending != nil && t.line == 0 {
				t.line, t.col = pending.line, pending.col
			}
			pending = nil
			out.targets = append(out.targets, t)
		}
	}
	return out, nil
}

func parsePosition(s string) (line, col int, ok bool) {
	head, tail, hasCol := strings.Cut(s, ":")
	line, err := strconv.Atoi(head)
	if err != nil || line < 1 {
		return 0, 0, false
	}
	col = 1
	if hasCol {
		if col, err = strconv.Atoi(tail); err != nil || col < 1 {
			return 0, 0, false
		}
	}
	return line, col, true
}

func splitTarget(arg string) target {
	parts := strings.Split(arg, ":")
	for take := min(2, len(parts)-1); take >= 1; take-- {
		head := strings.Join(parts[:len(parts)-take], ":")
		if line, col, ok := parsePosition(strings.Join(parts[len(parts)-take:], ":")); ok && head != "" {
			return target{path: head, line: line, col: col}
		}
	}
	return target{path: arg}
}
