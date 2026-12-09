package launch

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitTarget(t *testing.T) {
	cases := map[string]target{
		"todo.md":               {path: "todo.md"},
		"todo.md:12":            {path: "todo.md", line: 12, col: 1},
		"todo.md:12:4":          {path: "todo.md", line: 12, col: 4},
		"notes/sub dir/a.md:3":  {path: "notes/sub dir/a.md", line: 3, col: 1},
		"/abs/path/a.md:7:2":    {path: "/abs/path/a.md", line: 7, col: 2},
		"10:30 meeting.md":      {path: "10:30 meeting.md"},
		"10:30 meeting.md:5":    {path: "10:30 meeting.md", line: 5, col: 1},
		"10:30 meeting.md:5:9":  {path: "10:30 meeting.md", line: 5, col: 9},
		"a:b:c.md":              {path: "a:b:c.md"},
		"todo.md:0":             {path: "todo.md:0"},
		"todo.md:-3":            {path: "todo.md:-3"},
		"todo.md:12:0":          {path: "todo.md:12:0"},
		"todo.md:x:4":           {path: "todo.md:x", line: 4, col: 1},
		"todo.md:":              {path: "todo.md:"},
		":12":                   {path: ":12"},
		"C:/notes/a.md":         {path: "C:/notes/a.md"},
		"journal/2026-12-01.md": {path: "journal/2026-12-01.md"},
	}
	for arg, want := range cases {
		if got := splitTarget(arg); got != want {
			t.Errorf("splitTarget(%q) = %+v, want %+v", arg, got, want)
		}
	}
}

func TestParseArgumentsTargetsAndPositions(t *testing.T) {
	cases := []struct {
		args []string
		want []target
	}{
		{nil, nil},
		{[]string{"a.md"}, []target{{path: "a.md"}}},
		{[]string{"+12", "a.md"}, []target{{path: "a.md", line: 12, col: 1}}},
		{[]string{"+12:3", "a.md"}, []target{{path: "a.md", line: 12, col: 3}}},
		{[]string{"a.md", "+12:3"}, []target{{path: "a.md", line: 12, col: 3}}},
		{[]string{"a.md:12:3"}, []target{{path: "a.md", line: 12, col: 3}}},
		{[]string{"a.md:12"}, []target{{path: "a.md", line: 12, col: 1}}},
		{[]string{"+12", "a.md", "b.md"}, []target{{path: "a.md", line: 12, col: 1}, {path: "b.md"}}},
		{[]string{"a.md", "+2", "b.md", "+7:5"}, []target{{path: "a.md", line: 2, col: 1}, {path: "b.md", line: 7, col: 5}}},
		{[]string{"+9", "a.md:5", "b.md"}, []target{{path: "a.md", line: 5, col: 1}, {path: "b.md"}}},
		{[]string{"a.md:5", "+9", "b.md"}, []target{{path: "a.md", line: 5, col: 1}, {path: "b.md", line: 9, col: 1}}},
		{[]string{"+9"}, nil},
		{[]string{"notes", "a:b.md"}, []target{{path: "notes"}, {path: "a:b.md"}}},
		{[]string{"--", "--theme", "+12", "-x.md", "a.md:3"}, []target{{path: "--theme"}, {path: "+12"}, {path: "-x.md"}, {path: "a.md:3"}}},
		{[]string{"a.md", "--", "b.md"}, []target{{path: "a.md"}, {path: "b.md"}}},
		{[]string{"-"}, []target{{path: "-"}}},
	}
	for _, c := range cases {
		got, err := parseArguments(c.args)
		if err != nil {
			t.Errorf("parseArguments(%q): unexpected error %v", c.args, err)
			continue
		}
		if !reflect.DeepEqual(got.targets, c.want) {
			t.Errorf("parseArguments(%q).targets = %+v, want %+v", c.args, got.targets, c.want)
		}
	}
}

func TestParseArgumentsOptions(t *testing.T) {
	cases := []struct {
		args []string
		want arguments
	}{
		{[]string{"--theme", "midnight"}, arguments{theme: "midnight"}},
		{[]string{"--theme=midnight"}, arguments{theme: "midnight"}},
		{[]string{"-theme", "paper", "a.md"}, arguments{theme: "paper", targets: []target{{path: "a.md"}}}},
		{[]string{"a.md", "--theme=paper"}, arguments{theme: "paper", targets: []target{{path: "a.md"}}}},
		{[]string{"--config-dir", "/tmp/x", "--theme", "paper"}, arguments{configDir: "/tmp/x", theme: "paper"}},
		{[]string{"--config-dir=/tmp/a=b"}, arguments{configDir: "/tmp/a=b"}},
		{[]string{"--theme", "--version"}, arguments{theme: "--version"}},
		{[]string{"--version"}, arguments{version: true}},
		{[]string{"-v"}, arguments{version: true}},
		{[]string{"--help"}, arguments{help: true}},
		{[]string{"-h", "a.md"}, arguments{help: true, targets: []target{{path: "a.md"}}}},
		{[]string{"--list-themes"}, arguments{listThemes: true}},
		{[]string{"--list-themes", "pride"}, arguments{listThemes: true, collection: "pride"}},
		{[]string{"--list-themes=My themes"}, arguments{listThemes: true, collection: "My themes"}},
		{[]string{"--list-themes", "--version"}, arguments{listThemes: true, version: true}},
	}
	for _, c := range cases {
		got, err := parseArguments(c.args)
		if err != nil {
			t.Errorf("parseArguments(%q): unexpected error %v", c.args, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("parseArguments(%q) = %+v, want %+v", c.args, got, c.want)
		}
	}
}

func TestParseArgumentsRejects(t *testing.T) {
	cases := map[string][]string{
		"unknown option --bogus":   {"--bogus"},
		"unknown option -x":        {"a.md", "-x"},
		"unknown option --version": {"--version=1"},
		"--theme needs a value":    {"a.md", "--theme"},
		"--config-dir needs":       {"--config-dir"},
		"+abc is not +LINE":        {"+abc", "a.md"},
		"+0 is not +LINE":          {"+0"},
		"+3:0 is not +LINE":        {"+3:0"},
		"+3: is not +LINE":         {"+3:"},
	}
	for want, args := range cases {
		_, err := parseArguments(args)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseArguments(%q) error = %v, want one mentioning %q", args, err, want)
		}
	}
}
