package code

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func outline(lang, src string) []string {
	var out []string
	for _, s := range Symbols(lang, strings.Split(src, "\n")) {
		entry := fmt.Sprintf("%s %s", s.Kind.Label(), s.Name)
		if s.Container != "" {
			entry += " in " + s.Container
		}
		out = append(out, fmt.Sprintf("%s @%d d%d", entry, s.Select.Start.Line, s.Depth))
	}
	return out
}

func expectOutline(t *testing.T, lang, src string, want ...string) {
	t.Helper()
	got := outline(lang, src)
	if !slices.Equal(got, want) {
		t.Errorf("%s outline\n got: %q\nwant: %q", lang, got, want)
	}
}

func symbolNamed(t *testing.T, lang, src, name string) Symbol {
	t.Helper()
	for _, s := range Symbols(lang, strings.Split(src, "\n")) {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("%s: no symbol %q in %q", lang, name, outline(lang, src))
	return Symbol{}
}

func TestGoSymbolsCarryReceiversFieldsAndByteAccurateNames(t *testing.T) {
	src := "package x\n\ntype Repo[T any] struct {\n\tName string\n\t*Base\n}\n\ntype Loader interface {\n\tLoad() error\n\tio.Closer\n}\n\nconst (\n\tA = iota\n\t_\n)\n\nvar café, Œuvre = 1, 2\n\nfunc (r *Repo[T]) Load(ctx context.Context) error {\n\treturn nil\n}\n\nfunc main() {}\n"
	expectOutline(t, "Go", src,
		"struct Repo @2 d0", "field Name in Repo @3 d1", "field Base in Repo @4 d1",
		"interface Loader @7 d0", "method Load in Loader @8 d1", "field Closer in Loader @9 d1",
		"constant A @13 d0", "variable café @17 d0", "variable Œuvre @17 d0",
		"method Load in Repo @19 d0", "function main @23 d0")
	oeuvre := symbolNamed(t, "Go", src, "Œuvre")
	if line := strings.Split(src, "\n")[17]; line[oeuvre.Select.Start.Col:oeuvre.Select.End.Col] != "Œuvre" {
		t.Errorf("Select %v does not cover the name in %q", oeuvre.Select, line)
	}
	load := Symbols("Go", strings.Split(src, "\n"))[9]
	if load.Range.Start.Line != 19 || load.Range.End.Line != 21 {
		t.Errorf("method range = %v, want lines 19..21", load.Range)
	}
	if load.Detail != "func (r *Repo[T]) Load(ctx context.Context) error" {
		t.Errorf("detail = %q", load.Detail)
	}
}

func TestGoSymbolsSurviveAFileBeingEdited(t *testing.T) {
	src := "package x\n\nfunc (r *Repo) Load() error {\n\tif x {\n}\n\nfunc Broken(\n\ntype T struct {\n\tA int\n}\n\nconst (\n\tLimit = 3\n)\n"
	expectOutline(t, "Go", src, "method Load in Repo @2 d0", "function Broken @6 d0", "struct T @8 d0", "constant Limit @13 d0")
}

func TestPythonSymbolsNestByIndentationAndIgnoreStrings(t *testing.T) {
	src := "MAX_SIZE = 10\nlower = 3\n\nclass Outer:\n    \"\"\"doc\n    def fake(): pass\n    \"\"\"\n    class Inner:\n        def method(self):\n            def local():\n                pass\n            return local\n\n    async def run(self, x=(1,\n2)):\n        pass\n\n@decorator\ndef top():\n    # def commented():\n    pass\n"
	expectOutline(t, "Python", src,
		"constant MAX_SIZE @0 d0", "class Outer @3 d0", "class Inner in Outer @7 d1",
		"method method in Inner @8 d2", "function local in method @9 d3", "method run in Outer @13 d1", "function top @18 d0")
	inner := symbolNamed(t, "Python", src, "Inner")
	if inner.Range.End.Line != 11 {
		t.Errorf("Inner ends on line %d, want 11", inner.Range.End.Line)
	}
	run := symbolNamed(t, "Python", src, "run")
	if run.Range.End.Line != 15 {
		t.Errorf("run spans its wrapped parameters and body; ends on %d, want 15", run.Range.End.Line)
	}
}

func TestScriptSymbolsFindArrowConstsClassMembersAndSkipCalls(t *testing.T) {
	src := "// function commented() {}\nexport default function main() {\n  if (x) {\n    foo(() => {\n    })\n  }\n}\nconst add = (a, b) => a + b\nconst handler = async function () {\n}\nconst LIMIT = 5\nexport class Widget extends Base {\n  count = 0\n  static create() {\n    return new Widget()\n  }\n  get size() { return 1 }\n  #secret() {}\n  render = () => {\n  }\n}\nlet s = `template ${x}\nfunction fake() {`\ndescribe('x', () => {\n  it('y', () => {})\n})\n"
	expectOutline(t, "JavaScript", src,
		"function main @1 d0", "function add @7 d0", "function handler @8 d0", "constant LIMIT @10 d0",
		"class Widget @11 d0", "field count in Widget @12 d1", "method create in Widget @13 d1",
		"method size in Widget @16 d1", "method #secret in Widget @17 d1", "method render in Widget @18 d1",
		"variable s @21 d0")
	main := symbolNamed(t, "JavaScript", src, "main")
	if main.Range.End.Line != 6 {
		t.Errorf("main ends on %d, want 6 (its closing brace)", main.Range.End.Line)
	}
}

func TestTypeScriptSymbolsCoverInterfacesAliasesAndAbstractMembers(t *testing.T) {
	src := "export interface Shape {\n  area(): number\n  name?: string\n}\nexport type ID = string | number\nconst enum Color { Red, Green }\nexport abstract class Base<T> implements Shape {\n  private readonly items: T[] = []\n  constructor(private x: number) {\n    super()\n  }\n  abstract area(): number;\n}\nnamespace Util {\n  export function helper() {}\n}\n"
	expectOutline(t, "TypeScript", src,
		"interface Shape @0 d0", "method area in Shape @1 d1", "field name in Shape @2 d1",
		"type ID @4 d0", "enum Color @5 d0", "class Base @6 d0", "field items in Base @7 d1",
		"method constructor in Base @8 d1", "method area in Base @11 d1", "module Util @13 d0", "function helper in Util @14 d1")
}

func TestRustSymbolsUseTheImplSelfTypeAsContainer(t *testing.T) {
	src := "pub struct Point {\n    pub x: f64,\n    y: f64,\n}\n\nimpl fmt::Display for Point {\n    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {\n        let c = '{';\n        write!(f, \"{}\", c)\n    }\n}\n\nimpl<T: Clone> Stack<T> {\n    pub fn push(&mut self, t: T) {}\n}\n\npub trait Shape {\n    fn area(&self) -> f64;\n}\n\npub enum Kind { A, B }\nconst MAX: usize = 3;\nstatic mut COUNT: u32 = 0;\nmacro_rules! square {\n    ($x:expr) => { $x * $x };\n}\nmod tests {\n    #[test]\n    fn it_works() {}\n}\npub(crate) async fn fetch<'a>(s: &'a str) -> &'a str { s }\n"
	expectOutline(t, "Rust", src,
		"struct Point @0 d0", "field x in Point @1 d1", "field y in Point @2 d1",
		"method fmt in Point @6 d1", "method push in Stack @13 d1",
		"interface Shape @16 d0", "method area in Shape @17 d1", "enum Kind @20 d0",
		"constant MAX @21 d0", "variable COUNT @22 d0", "macro square @23 d0",
		"module tests @26 d0", "function it_works in tests @28 d1", "function fetch @30 d0")
	fmtMethod := symbolNamed(t, "Rust", src, "fmt")
	if fmtMethod.Range.End.Line != 9 {
		t.Errorf("a '{' char literal must not unbalance braces: fmt ends on %d, want 9", fmtMethod.Range.End.Line)
	}
}

func TestCSymbolsTellDefinitionsFromPrototypesCallsAndControlFlow(t *testing.T) {
	src := "#include <stdio.h>\n#define MAX(a, b) \\\n  { (a) > (b) }\n\nstruct point {\n  int x, y;\n};\n\nstruct point *make(void);\nstruct point origin;\n\nstatic int\ncompute(int a)\n{\n  if (a) {\n    return printf(\"}\");\n  }\n  while (a) {}\n  return 0;\n}\n\nint main(int argc, char **argv) {\n  struct point p;\n  foo(p);\n  return 0;\n}\ntypedef int (*callback)(int);\n"
	expectOutline(t, "C", src,
		"macro MAX @1 d0", "struct point @4 d0", "function compute @12 d0", "function main @21 d0", "type callback @26 d0")
	compute := symbolNamed(t, "C", src, "compute")
	if compute.Range.End.Line != 19 {
		t.Errorf("compute ends on %d, want 19", compute.Range.End.Line)
	}
}

func TestCPlusPlusSymbolsQualifyOutOfClassMethods(t *testing.T) {
	src := "namespace geo {\nclass Shape {\npublic:\n  virtual ~Shape() {}\n  double area() const {\n    return 0;\n  }\n};\n}\n\nShape::Shape() : x(1) {\n}\n\nstd::vector<int> geo::Shape::points() const {\n  return {};\n}\nbool operator==(const Shape& a, const Shape& b) {\n  return true;\n}\nenum class Color { Red };\n"
	expectOutline(t, "C++", src,
		"module geo @0 d0", "class Shape in geo @1 d1", "method ~Shape in Shape @3 d2", "method area in Shape @4 d2",
		"method Shape in Shape @10 d0", "method points in Shape @13 d0", "function operator== @16 d0", "enum Color @19 d0")
}

func TestJVMSymbolsFindConstructorsGenericMethodsAndNestedTypes(t *testing.T) {
	java := "package a;\n\n@Entity\npublic final class Account extends Base {\n  private int balance = compute(1);\n  public Account(int b) {\n    super(b);\n  }\n  @Override\n  public <T> List<T> items(Class<T> c) throws IOException {\n    if (x) {\n      run();\n    }\n    return null;\n  }\n  interface Listener {\n    void changed(int v);\n  }\n}\n"
	expectOutline(t, "Java", java,
		"class Account @3 d0", "method Account in Account @5 d1", "method items in Account @9 d1",
		"interface Listener in Account @15 d1", "method changed in Listener @16 d2")
	kotlin := "data class User(val name: String)\n\nfun String.shout(): String = uppercase()\n\nclass Repo {\n  companion object {\n    const val LIMIT = 3\n  }\n  suspend fun load(id: Int): User {\n    return User(\"x\")\n  }\n}\n"
	expectOutline(t, "Kotlin", kotlin,
		"class User @0 d0", "function shout @2 d0", "class Repo @4 d0", "class Companion in Repo @5 d1",
		"constant LIMIT in Companion @6 d2", "method load in Repo @8 d1")
}

func TestScriptingSymbolsForShellRubyLuaAndPHP(t *testing.T) {
	expectOutline(t, "Bash", "# build() { fake\nbuild() {\n  echo \"$# }\"\n}\nfunction deploy-all {\n  x\n}\n",
		"function build @1 d0", "function deploy-all @4 d0")
	expectOutline(t, "Ruby", "module Shop\n  class Cart < Base\n    def self.build\n    end\n    def empty?; items.none?; end\n    def total\n    end\n  end\nend\n",
		"module Shop @0 d0", "class Cart in Shop @1 d1", "method build in Cart @2 d2", "method empty? in Cart @4 d2", "method total in Cart @5 d2")
	expectOutline(t, "Lua", "local M = {}\nfunction M.new(x)\n  return x\nend\nlocal function helper()\nend\n",
		"method new in M @1 d0", "function helper @4 d0")
	expectOutline(t, "PHP", "<?php\nclass User {\n  public function name() {\n    return $this->n;\n  }\n}\nfunction helper($x) {\n}\n",
		"class User @1 d0", "method name in User @2 d1", "function helper @6 d0")
}

func TestYAMLKeysCarryDottedPathsAndSkipBlockScalars(t *testing.T) {
	src := "# comment\nname: demo\njobs:\n  test:\n    steps:\n      - name: checkout\n        uses: actions/checkout@v4\n      - run: |\n          echo hi: there\n          make: test\n    env:\n      a:\n        b:\n          c: 1\n\"quoted key\": 2\n---\nnext: 1\n"
	expectOutline(t, "YAML", src,
		"key name @1 d0", "key jobs @2 d0", "key test in jobs @3 d1", "key steps in jobs.test @4 d2",
		"key name in jobs.test.steps @5 d3", "key uses in jobs.test.steps @6 d3", "key run in jobs.test.steps @7 d3",
		"key env in jobs.test @10 d2", "key a in jobs.test.env @11 d3", "key quoted key @14 d0", "key next @16 d0")
	jobs := symbolNamed(t, "YAML", src, "jobs")
	if jobs.Range.End.Line != 13 {
		t.Errorf("jobs ends on %d, want 13", jobs.Range.End.Line)
	}
}

func TestTOMLTablesOwnTheirKeysAndSkipMultilineValues(t *testing.T) {
	src := "title = \"x\"\n\n[package]\nname = \"demo\"\n\n[dependencies]\nserde = { version = \"1\" }\nlist = [\n  \"a\",\n  \"b = c\",\n]\ndesc = \"\"\"\nfake = 1\n\"\"\"\n[[bin]]\nname = \"x\"\n"
	expectOutline(t, "TOML", src,
		"key title @0 d0", "module package @2 d0", "key name in package @3 d1", "module dependencies @5 d0",
		"key serde in dependencies @6 d1", "key list in dependencies @7 d1", "key desc in dependencies @11 d1",
		"module bin @14 d0", "key name in bin @15 d1")
}

func TestJSONKeysCarryPathsThroughArraysAndStopAtDepthFour(t *testing.T) {
	src := "{\n  \"name\": \"demo\",\n  \"scripts\": {\n    \"build\": \"tsc\"\n  },\n  // comment \"fake\": 1\n  \"files\": [\n    {\"path\": \"a\"},\n    {\"path\": \"b, c\"}\n  ],\n  \"deep\": {\"a\": {\"b\": {\"c\": {\"d\": 1}}}}\n}\n"
	expectOutline(t, "JSON", src,
		"key name @1 d0", "key scripts @2 d0", "key build in scripts @3 d1", "key files @6 d0",
		"key path in files[0] @7 d2", "key path in files[1] @8 d2",
		"key deep @10 d0", "key a in deep @10 d1", "key b in deep.a @10 d2", "key c in deep.a.b @10 d3")
	scripts := symbolNamed(t, "JSON", src, "scripts")
	if scripts.Range.End.Line != 4 {
		t.Errorf("scripts ends on %d, want 4", scripts.Range.End.Line)
	}
}

func TestSymbolsSkipOverlongLinesAndUnknownLanguages(t *testing.T) {
	long := "var x = 1; function hidden() {}" + strings.Repeat(" ", maxSymbolLine)
	expectOutline(t, "JavaScript", long+"\nfunction shown() {}\n", "function shown @1 d0")
	if got := Symbols("Brainfuck", []string{"func main() {}"}); got != nil {
		t.Errorf("unknown language produced %v", got)
	}
	expectOutline(t, "golang", "package x\nfunc f() {}\n", "function f @1 d0")
}

func TestDefinitionScoreRanksDefinitionsAboveUses(t *testing.T) {
	cases := []struct {
		lang, name, definition string
		uses                   []string
	}{
		{"Go", "Load", "func (r *Repo) Load(ctx context.Context) error {", []string{"\tif err := r.Load(ctx); err != nil {", "\treturn Load(x)", "// Load loads the repo", "\tLoad()"}},
		{"Go", "Repo", "type Repo struct {", []string{"func (r *Repo) Load() {", "\tr := &Repo{}", "var _ Loader = (*Repo)(nil)"}},
		{"Go", "count", "\tcount := 0", []string{"\tcount++", "\treturn count", "\tfmt.Println(count)"}},
		{"Go", "Name", "\tName string", []string{"\tr.Name = x", "\treturn r.Name"}},
		{"Python", "run", "    def run(self):", []string{"        self.run()", "run()", "from x import run", "    # def run"}},
		{"Python", "LIMIT", "LIMIT = 3", []string{"    if x > LIMIT:", "    return LIMIT"}},
		{"JavaScript", "render", "  render(props) {", []string{"  this.render(props)", "  render(a, () => {", "render()", "const x = render(1)"}},
		{"JavaScript", "add", "const add = (a, b) => a + b", []string{"add(1, 2)", "export { add }", "  return add(x)"}},
		{"TypeScript", "Shape", "export interface Shape {", []string{"class Box implements Shape {", "const s: Shape = x"}},
		{"Rust", "Widget", "pub struct Widget {", []string{"impl Widget {", "    let w = Widget::new();", "use crate::Widget;"}},
		{"Rust", "render", "    pub fn render(&self) -> String {", []string{"    w.render()", "    render(x);"}},
		{"C", "compute", "static int compute(int a) {", []string{"int compute(int a);", "    return compute(1);", "    x = compute(1);", "#include \"compute.h\""}},
		{"C", "MAX", "#define MAX 10", []string{"  if (x > MAX)", "  int a[MAX];"}},
		{"Java", "compute", "  public int compute(int a) {", []string{"    obj.compute(1);", "    return compute(2);", "    int x = compute(3);"}},
		{"Ruby", "total", "  def total", []string{"    total + 1", "    self.total"}},
		{"YAML", "image", "  image: nginx", []string{"  # image: old", "  args: [image]"}},
		{"", "thing", "def thing():", []string{"thing()", "  x = thing"}},
	}
	for _, c := range cases {
		def := DefinitionScore(c.lang, c.definition, c.name)
		if def <= 0 {
			t.Errorf("%s %q: definition line %q scored %d", c.lang, c.name, c.definition, def)
		}
		for _, use := range c.uses {
			if got := DefinitionScore(c.lang, use, c.name); got >= def {
				t.Errorf("%s %q: use %q scored %d, not below the definition %q (%d)", c.lang, c.name, use, got, c.definition, def)
			}
		}
	}
}

func TestDefinitionScoreNeedsAWholeWord(t *testing.T) {
	if got := DefinitionScore("Go", "func LoadAll() {", "Load"); got != 0 {
		t.Errorf("a longer identifier containing the name scored %d", got)
	}
	if got := DefinitionScore("Go", "func load() {}; func Load() {", "Load"); got != scoreKeyword {
		t.Errorf("the later whole-word occurrence should score as a definition, got %d", got)
	}
}

func TestDefinitionScoreOrdersKindsOfDefinition(t *testing.T) {
	keyword := DefinitionScore("JavaScript", "function go() {", "go")
	binding := DefinitionScore("JavaScript", "let go = 1", "go")
	reassign := DefinitionScore("JavaScript", "go = 2", "go")
	if !(keyword > binding && binding > reassign && reassign > 0) {
		t.Errorf("want function > let > reassignment > 0, got %d, %d, %d", keyword, binding, reassign)
	}
}
