package i18nextract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractAndIncrementalMerge(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	outDir := filepath.Join(tmp, "locales")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}

	goSrc := `package demo

import (
	"fmt"
	myi18n "github.com/open-cmi/gobase/essential/i18n"
)

func Demo() {
	// myi18n.Sprintf("commented out")
	_ = fmt.Sprintf("not i18n")
	_ = myi18n.Sprintf("user %s not found", "a")
	_ = myi18n.Sprint("hello " + "world")
	_ = myi18n.Println(` + "`raw line`" + `)
}
`
	if err := os.WriteFile(filepath.Join(srcDir, "demo.go"), []byte(goSrc), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "zh-CN.json"), []byte(`{
  "user %s not found": "用户 %s 不存在",
  "manual override": "手动覆盖"
}
`), 0644); err != nil {
		t.Fatal(err)
	}

	if err := run(srcDir, outDir, []string{"en-US", "zh-CN"}, "en-US", false); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	zhData, err := os.ReadFile(filepath.Join(outDir, "zh-CN.json"))
	if err != nil {
		t.Fatal(err)
	}
	var zhMap map[string]string
	if err := json.Unmarshal(zhData, &zhMap); err != nil {
		t.Fatal(err)
	}

	if zhMap["user %s not found"] != "用户 %s 不存在" {
		t.Fatalf("existing translation lost: %v", zhMap)
	}
	if zhMap["manual override"] != "手动覆盖" {
		t.Fatalf("manual override lost when prune=false: %v", zhMap)
	}
	if _, ok := zhMap["hello world"]; !ok {
		t.Fatalf("concatenated key missing: %v", zhMap)
	}
	if _, ok := zhMap["raw line"]; !ok {
		t.Fatalf("raw string key missing: %v", zhMap)
	}
	if _, ok := zhMap["commented out"]; ok {
		t.Fatalf("commented key should not be extracted: %v", zhMap)
	}
	if _, ok := zhMap["not i18n"]; ok {
		t.Fatalf("fmt.Sprintf key should not be extracted: %v", zhMap)
	}

	enData, err := os.ReadFile(filepath.Join(outDir, "en-US.json"))
	if err != nil {
		t.Fatal(err)
	}
	var enMap map[string]string
	if err := json.Unmarshal(enData, &enMap); err != nil {
		t.Fatal(err)
	}
	if enMap["hello world"] != "hello world" {
		t.Fatalf("en-US default value = %q, want %q", enMap["hello world"], "hello world")
	}

	if err := run(srcDir, outDir, []string{"zh-CN"}, "en-US", true); err != nil {
		t.Fatalf("run with prune failed: %v", err)
	}
	zhData2, _ := os.ReadFile(filepath.Join(outDir, "zh-CN.json"))
	var zhMap2 map[string]string
	_ = json.Unmarshal(zhData2, &zhMap2)
	if _, ok := zhMap2["manual override"]; ok {
		t.Fatalf("manual override should be pruned when prune=true")
	}
}
