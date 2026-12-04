package i18n

import (
	"sync"
	"testing"
)

func TestSprintfAndConcurrency(t *testing.T) {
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
