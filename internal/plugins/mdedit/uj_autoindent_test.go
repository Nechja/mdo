package mdedit

import "testing"

func TestUJAutoIndentOpensBlocksPerLanguage(t *testing.T) {
	opens := map[string][]string{
		"Python":       {"def area(w, h):", "    if w > h:", "else:", "class Shape(Base):  # base class", `for k in {"a": 1}:`, "with open(p) as f:", "try:"},
		"YAML":         {"services:", "  web:", "env:   # settings"},
		"Ruby":         {"def total", "class Invoice < Base", "items.each do |item|", "if paid?", "  5.times do", "module Billing"},
		"Lua":          {"if x > 1 then", "for i = 1, 3 do", "function greet(name)", "local function helper()", "else"},
		"Bash":         {"if [ -f x ]; then", "for f in *.md; do", "while read line; do", `case "$1" in`},
		"Elixir":       {"def run(x) do", "defmodule Shop do", "fn x ->"},
		"Julia":        {"function f(x)", "for i in 1:3", "if x > 0"},
		"Haskell":      {"main = do", "where"},
		"Nim":          {"proc greet(name: string) =", "if x:"},
		"CoffeeScript": {"square = (x) ->"},
		"Erlang":       {"loop(N) ->"},
	}
	for language, lines := range opens {
		for _, line := range lines {
			if !opensBlock(language, line) {
				t.Errorf("%s: %q should open a block", language, line)
			}
		}
	}
	stays := map[string][]string{
		"Python":   {"x = 1  # note:", `print("a:")`, "return total", "", "# heading:", `s = 'key:'`, "d = {'a': 1}"},
		"YAML":     {"name: web", "- item", "url: 'http://x:'"},
		"Ruby":     {"if paid? then ship end", "items.each { |x| x }", "total = 3 # do", "puts 'do'", "x = 1"},
		"Lua":      {"print('then')", "x = 1 -- then", "if x then return end"},
		"Bash":     {"echo then", "ls # then", `echo "do"`},
		"Go":       {"if x:", "switch v:"},
		"Rust":     {"match x:"},
		"Markdown": {"Note:"},
	}
	for language, lines := range stays {
		for _, line := range lines {
			if opensBlock(language, line) {
				t.Errorf("%s: %q should not open a block", language, line)
			}
		}
	}
}
