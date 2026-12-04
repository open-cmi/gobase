package i18nmigrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateLegacyGotext(t *testing.T) {
	dir := t.TempDir()
	zhDir := filepath.Join(dir, "zh-CN")
	if err := os.MkdirAll(zhDir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "zh-CN.json"), []byte(`{
  "existing": "已有翻译"
}
`), 0644); err != nil {
		t.Fatal(err)
	}

	outJSON := `{
  "language": "zh-CN",
  "messages": [
    {
      "id": "hello {Name}",
      "message": "hello {Name}",
      "translation": "你好 {Name}",
      "placeholders": [{"id": "Name", "string": "%[1]s", "argNum": 1}]
    },
    {
      "id": "override key",
      "message": "override key",
      "translation": "from out"
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(zhDir, "out.gotext.json"), []byte(outJSON), 0644); err != nil {
		t.Fatal(err)
	}

	msgJSON := `{
  "language": "zh-CN",
  "messages": [
    {
      "id": "override key",
      "message": "override key",
      "translation": "from messages"
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(zhDir, "messages.gotext.json"), []byte(msgJSON), 0644); err != nil {
		t.Fatal(err)
	}

	if err := run(dir, nil); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "zh-CN.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m["existing"] != "已有翻译" {
		t.Fatalf("existing = %q, want %q", m["existing"], "已有翻译")
	}
	if m["hello %s"] != "你好 %[1]s" {
		t.Fatalf("hello %%s = %q, want %q", m["hello %s"], "你好 %[1]s")
	}
	if m["override key"] != "from messages" {
		t.Fatalf("override key = %q, want %q", m["override key"], "from messages")
	}
}
