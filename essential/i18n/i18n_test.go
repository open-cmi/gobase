package i18n

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
)

func TestSprintfAndConcurrency(t *testing.T) {
	resetForTest()
	if err := SetLang("en-US"); err != nil {
		t.Fatal(err)
	}
	if got := Sprintf("hello %s %d", "world", 42); got != "hello world 42" {
		t.Fatalf("Sprintf = %q, want %q", got, "hello world 42")
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				_ = SetLang("zh-CN")
			} else {
				_ = SetLang("en-US")
			}
			_ = Sprintf("v=%d", idx)
		}(i)
	}
	wg.Wait()
}

func TestRegisterFSFlatAndFormatVerbs(t *testing.T) {
	resetForTest()
	fsys := fstest.MapFS{
		"locales/zh-CN.json": &fstest.MapFile{
			Data: []byte(`{
				"set network": "设置网络",
				"user %s not found": "用户 %s 不存在",
				"untranslated": ""
			}`),
		},
		"locales/en-US.json": &fstest.MapFile{
			Data: []byte(`{
				"set network": "set network"
			}`),
		},
	}

	if err := RegisterFS(fsys); err != nil {
		t.Fatalf("RegisterFS failed: %v", err)
	}
	if err := SetLang("zh-CN"); err != nil {
		t.Fatal(err)
	}
	if got := Sprintf("set network"); got != "设置网络" {
		t.Fatalf("got %q, want %q", got, "设置网络")
	}
	if got := Sprintf("user %s not found", "alice"); got != "用户 alice 不存在" {
		t.Fatalf("got %q, want %q", got, "用户 alice 不存在")
	}
	if got := Sprintf("untranslated"); got != "untranslated" {
		t.Fatalf("got %q, want %q", got, "untranslated")
	}
}

func TestRegisterFSMergeAndPriority(t *testing.T) {
	resetForTest()
	baseFS := fstest.MapFS{
		"zh-CN.json": &fstest.MapFile{Data: []byte(`{"k1": "base1", "k2": "base2"}`)},
	}
	highFS := fstest.MapFS{
		"zh-CN.json": &fstest.MapFile{Data: []byte(`{"k1": "high1", "k3": "high3"}`)},
	}
	lowFS := fstest.MapFS{
		"zh-CN.json": &fstest.MapFile{Data: []byte(`{"k1": "low1", "k2": "low2"}`)},
	}
	samePrioLaterFS := fstest.MapFS{
		"zh-CN.json": &fstest.MapFile{Data: []byte(`{"k2": "later2"}`)},
	}

	// Register high priority BEFORE low priority to verify priority beats registration order.
	MustRegisterFS(baseFS, -100)
	MustRegisterFS(highFS, 100)
	MustRegisterFS(lowFS, 0)
	MustRegisterFS(samePrioLaterFS, 0)

	_ = SetLang("zh-CN")
	if got := Sprintf("k1"); got != "high1" {
		t.Fatalf("k1 = %q, want %q", got, "high1")
	}
	if got := Sprintf("k2"); got != "later2" {
		t.Fatalf("k2 = %q, want %q", got, "later2")
	}
	if got := Sprintf("k3"); got != "high3" {
		t.Fatalf("k3 = %q, want %q", got, "high3")
	}
}

func TestRegisterDirAndDynamicLanguage(t *testing.T) {
	resetForTest()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ja-JP.json"), []byte(`{"hello": "こんにちは"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := RegisterDir(dir); err != nil {
		t.Fatalf("RegisterDir failed: %v", err)
	}
	if err := SetLang("ja-JP"); err != nil {
		t.Fatalf("SetLang(ja-JP) failed: %v", err)
	}
	if got := Sprintf("hello"); got != "こんにちは" {
		t.Fatalf("got %q, want %q", got, "こんにちは")
	}
}
