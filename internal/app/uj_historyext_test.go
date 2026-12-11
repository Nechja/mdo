package app

import (
	"strings"
	"testing"
)

func TestUJHistoryOfAYamlFileIsKeptAsYaml(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/deploy/values.yaml": "replicas: 2\n"})
	d := f.open("/vault/deploy/values.yaml")
	insertAt(t, d, 0, 0, "# tuned\n")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if !keptCopy(f, "/vault/deploy/values.yaml", "replicas: 2\n") {
		t.Fatalf("original not kept: %s", reasons(f.w.Versions("/vault/deploy/values.yaml")))
	}
	folders, _ := f.fs.ReadDir("/state/history")
	if len(folders) != 1 {
		t.Fatalf("history folders %d", len(folders))
	}
	files, _ := f.fs.ReadDir("/state/history/" + folders[0].Name())
	yaml := 0
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".md") {
			t.Fatalf("version stored as %s", file.Name())
		}
		if strings.HasSuffix(file.Name(), ".yaml") {
			yaml++
		}
	}
	if yaml != 2 {
		t.Fatalf("%d yaml versions in %v", yaml, files)
	}
}
