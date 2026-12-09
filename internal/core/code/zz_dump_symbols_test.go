package code

import (
	"fmt"
	"strings"
	"testing"
)

func dumpSyms(lang, src string) {
	fmt.Println("==", lang)
	for _, s := range Symbols(lang, strings.Split(src, "\n")) {
		fmt.Printf("%-9s %-14s c=%-8q d=%d sel=%d:%d-%d rng=%d-%d %q\n", s.Kind.Label(), s.Name, s.Container, s.Depth, s.Select.Start.Line, s.Select.Start.Col, s.Select.End.Col, s.Range.Start.Line, s.Range.End.Line, s.Detail)
	}
}

func TestZZDumpSymbols(t *testing.T) {
	dumpSyms("Go", "package x\n\ntype Repo struct {\n\tName string\n\t*Base\n}\n\ntype Loader interface {\n\tLoad() error\n}\n\nconst (\n\tA = iota\n\tB\n)\n\nvar café, Œuvre = 1, 2\n\nfunc (r *Repo[T]) Load(ctx context.Context) error {\n\treturn nil\n}\n\nfunc main() {\n}\n")
	dumpSyms("Go", "package x\n\nfunc (r *Repo) Load() error {\n\tif x {\n}\n\nfunc Broken(\n\ntype T struct {\n\tA int\n}\n")
	dumpSyms("Python", "import os\n\nMAX_SIZE = 10\nlower = 3\n\nclass Outer:\n    \"\"\"doc\n    def fake(): pass\n    \"\"\"\n    class Inner:\n        def method(self):\n            def local():\n                pass\n            return local\n\n    async def run(self, x=(1,\n            2)):\n        pass\n\ndef top():\n    pass\n")
	dumpSyms("JavaScript", "import x from 'y'\n// function commented() {}\nexport default function main() {\n  if (x) {\n    foo(() => {\n    })\n  }\n}\nconst add = (a, b) => a + b\nconst handler = async function () {\n}\nconst LIMIT = 5\nexport class Widget extends Base {\n  count = 0\n  static create() {\n    return new Widget()\n  }\n  get size() { return 1 }\n  #secret() {}\n  render = () => {\n  }\n}\nlet s = `template ${x} function fake() {`\n")
	dumpSyms("TypeScript", "export interface Shape {\n  area(): number\n  name?: string\n}\nexport type ID = string | number\nenum Color { Red, Green }\nexport abstract class Base<T> implements Shape {\n  private readonly items: T[] = []\n  constructor(private x: number) {\n    super()\n  }\n  abstract area(): number;\n}\n")
	dumpSyms("Rust", "use std::fmt;\n\npub struct Point {\n    pub x: f64,\n    y: f64,\n}\n\nimpl fmt::Display for Point {\n    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {\n        let c = 'x';\n        write!(f, \"{}\", c)\n    }\n}\n\nimpl<T> Stack<T> {\n    pub fn push(&mut self, t: T) {}\n}\n\npub trait Shape {\n    fn area(&self) -> f64;\n}\n\npub enum Kind { A, B }\nconst MAX: usize = 3;\nstatic mut COUNT: u32 = 0;\nmacro_rules! square {\n    ($x:expr) => { $x * $x };\n}\nmod tests {\n    #[test]\n    fn it_works() {}\n}\npub(crate) async fn fetch<'a>(s: &'a str) -> &'a str { s }\n")
	dumpSyms("C", "#include <stdio.h>\n#define MAX(a, b) \\\n  ((a) > (b) ? (a) : (b))\n\nstruct point {\n  int x, y;\n};\n\nstruct point *make(void);\n\nstatic int\ncompute(int a)\n{\n  if (a) {\n    return printf(\"x\");\n  }\n  while (a) {}\n  return 0;\n}\n\nint main(int argc, char **argv) {\n  struct point p;\n  foo(p);\n  return 0;\n}\ntypedef int (*callback)(int);\ntypedef struct point point_t;\n")
	dumpSyms("C++", "namespace geo {\nclass Shape {\npublic:\n  Shape();\n  virtual ~Shape() {}\n  double area() const {\n    return 0;\n  }\n};\n}\n\nShape::Shape() : x(1) {\n}\n\nstd::vector<int> Shape::points() const {\n  return {};\n}\nenum class Color { Red };\n")
	dumpSyms("Java", "package a;\n\n@Entity\npublic final class Account extends Base {\n  private int balance = compute(1);\n  public Account(int b) {\n    super(b);\n  }\n  @Override\n  public <T> List<T> items(Class<T> c) throws IOException {\n    if (x) {\n      run();\n    }\n    return null;\n  }\n  interface Listener {\n    void changed(int v);\n  }\n  enum State { OPEN, CLOSED }\n}\n")
	dumpSyms("Kotlin", "data class User(val name: String)\n\nfun String.shout(): String = uppercase()\n\nclass Repo {\n  companion object {\n    const val LIMIT = 3\n  }\n  suspend fun load(id: Int): User {\n    return User(\"x\")\n  }\n}\n")
	dumpSyms("Bash", "#!/bin/bash\n# build() { fake\nbuild() {\n  echo \"$#\"\n}\nfunction deploy {\n  x\n}\n")
	dumpSyms("YAML", "# comment\nname: demo\non:\n  push:\n    branches: [main]\njobs:\n  test:\n    runs-on: ubuntu\n    steps:\n      - name: checkout\n        uses: actions/checkout@v4\n      - run: |\n          echo hi: there\n          make: test\n    env:\n      a:\n        b:\n          c: 1\n\"quoted key\": 2\n")
	dumpSyms("TOML", "title = \"x\"\n\n[package]\nname = \"demo\"\nversion = \"1.0\"\n\n[dependencies]\nserde = { version = \"1\" }\nlist = [\n  \"a\",\n  \"b = c\",\n]\ndesc = \"\"\"\nfake = 1\n\"\"\"\n[[bin]]\nname = \"x\"\n")
	dumpSyms("JSON", "{\n  \"name\": \"demo\",\n  \"scripts\": {\n    \"build\": \"tsc\",\n    \"test\": \"jest\"\n  },\n  \"files\": [\n    {\"path\": \"a\"},\n    {\"path\": \"b\"}\n  ],\n  \"n\": 12 ,\n  \"deep\": {\"a\": {\"b\": {\"c\": {\"d\": 1}}}}\n}\n")
	dumpSyms("Ruby", "module Shop\n  class Cart < Base\n    def self.build\n    end\n    def total\n      items.sum\n    end\n    def empty?; items.none?; end\n  end\nend\n")
	dumpSyms("Lua", "local M = {}\nfunction M.new(x)\n  return x\nend\nlocal function helper()\nend\nreturn M\n")
	dumpSyms("PHP", "<?php\nclass User {\n  public function name() {\n    return $this->n;\n  }\n}\nfunction helper($x) {\n}\n")
}

func TestZZDumpScores(t *testing.T) {
	for _, c := range [][3]string{
		{"Go", "func Load(ctx context.Context) error {", "Load"},
		{"Go", "\tif err := r.Load(ctx); err != nil {", "Load"},
		{"Go", "func (r *Repo) Load() error {", "Load"},
		{"Go", "type Repo struct {", "Repo"},
		{"Go", "\tLoad() error", "Load"},
		{"Go", "\tLoad()", "Load"},
		{"Go", "\tName string", "Name"},
		{"Go", "\tx, err := f()", "err"},
		{"Go", "\tcount := 0", "count"},
		{"Go", "\tcount = 1", "count"},
		{"Go", "// Load loads", "Load"},
		{"Go", "\tStateIdle State = iota", "StateIdle"},
		{"Go", "var cache = map[string]int{}", "cache"},
		{"Python", "def run(self):", "run"},
		{"Python", "    self.run()", "run"},
		{"Python", "MAX = 3", "MAX"},
		{"Python", "from x import run", "run"},
		{"Python", "    # run it", "run"},
		{"JavaScript", "export function render(a) {", "render"},
		{"JavaScript", "  render(a) {", "render"},
		{"JavaScript", "  render(a, () => {", "render"},
		{"JavaScript", "const render = () => {", "render"},
		{"JavaScript", "render()", "render"},
		{"JavaScript", "  \"render\": 1,", "render"},
		{"Rust", "pub fn render(&self) {", "render"},
		{"Rust", "impl Render for Widget {", "Widget"},
		{"Rust", "pub struct Widget {", "Widget"},
		{"Rust", "    let widget = Widget::new();", "widget"},
		{"Rust", "    pub name: String,", "name"},
		{"C", "static int compute(int a) {", "compute"},
		{"C", "int compute(int a);", "compute"},
		{"C", "    return compute(1);", "compute"},
		{"C", "    x = compute(1);", "compute"},
		{"C", "#define compute(x) x", "compute"},
		{"C", "#include \"compute.h\"", "compute"},
		{"Java", "  public int compute(int a) {", "compute"},
		{"Java", "    int total = compute(1);", "total"},
		{"Java", "    obj.compute(1);", "compute"},
		{"YAML", "name: x", "name"},
		{"", "def thing", "thing"},
	} {
		fmt.Printf("%-10s %4d  %q\n", c[0], DefinitionScore(c[0], c[1], c[2]), c[1])
	}
}
