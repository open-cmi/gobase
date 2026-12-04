package i18n

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/message/catalog"
)

type translationSource struct {
	priority int
	seq      uint64
	langs    map[string]map[string]string
}

var (
	langMu         sync.RWMutex
	gLang          string
	printerMapping = make(map[string]*message.Printer)
	supportedLang  = []string{"en-US", "zh-CN"}
	sources        []translationSource
	nextSeq        uint64
)

func init() {
	gLang = "zh-CN"
	rebuildLocked()
}

func resetForTest() {
	langMu.Lock()
	defer langMu.Unlock()
	gLang = "zh-CN"
	supportedLang = []string{"en-US", "zh-CN"}
	printerMapping = make(map[string]*message.Printer)
	sources = nil
	nextSeq = 0
	rebuildLocked()
}

func getPrinter() *message.Printer {
	langMu.RLock()
	p := printerMapping[gLang]
	langMu.RUnlock()
	return p
}

// SupportedLangs returns a copy of currently supported language tags.
func SupportedLangs() []string {
	langMu.RLock()
	defer langMu.RUnlock()
	out := make([]string, len(supportedLang))
	copy(out, supportedLang)
	return out
}

func resolvePriority(priority ...int) int {
	if len(priority) > 0 {
		return priority[0]
	}
	return 0
}

// RegisterFS loads translation JSON files from fsys and merges them into the global catalog.
// Optional priority controls override order: higher priority wins; equal priority uses later-wins.
func RegisterFS(fsys fs.FS, priority ...int) error {
	if fsys == nil {
		return errors.New("i18n: fsys is nil")
	}
	prio := resolvePriority(priority...)
	langs := make(map[string]map[string]string)
	parsedFiles := 0

	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		lang, entries, err := parseTranslationJSON(p, data)
		if err != nil {
			return fmt.Errorf("i18n: parse %s: %w", p, err)
		}
		parsedFiles++
		if langs[lang] == nil {
			langs[lang] = make(map[string]string, len(entries))
		}
		for k, v := range entries {
			if v == "" {
				continue
			}
			langs[lang][k] = v
		}
		return nil
	})
	if err != nil {
		return err
	}
	if parsedFiles == 0 {
		return errors.New("i18n: no translation json files found")
	}

	addSource(langs, prio)
	return nil
}

// MustRegisterFS is like RegisterFS but panics on error.
func MustRegisterFS(fsys fs.FS, priority ...int) {
	if err := RegisterFS(fsys, priority...); err != nil {
		panic(err)
	}
}

// RegisterDir loads translation JSON files from a directory on disk.
func RegisterDir(dir string, priority ...int) error {
	return RegisterFS(os.DirFS(dir), priority...)
}

// RegisterMessages registers a map of translations for a single language.
func RegisterMessages(lang string, messages map[string]string, priority ...int) error {
	tag, err := language.Parse(strings.ReplaceAll(lang, "_", "-"))
	if err != nil {
		return fmt.Errorf("i18n: invalid language %q: %w", lang, err)
	}
	canon := tag.String()
	copied := make(map[string]string, len(messages))
	for k, v := range messages {
		if v == "" {
			continue
		}
		copied[k] = v
	}
	addSource(map[string]map[string]string{canon: copied}, resolvePriority(priority...))
	return nil
}

func addSource(langs map[string]map[string]string, prio int) {
	langMu.Lock()
	defer langMu.Unlock()

	nextSeq++
	sources = append(sources, translationSource{
		priority: prio,
		seq:      nextSeq,
		langs:    langs,
	})
	rebuildLocked()
}

func rebuildLocked() {
	sorted := make([]translationSource, len(sources))
	copy(sorted, sources)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].priority != sorted[j].priority {
			return sorted[i].priority < sorted[j].priority
		}
		return sorted[i].seq < sorted[j].seq
	})

	merged := make(map[string]map[string]string)
	langSet := map[string]struct{}{
		"en-US": {},
		"zh-CN": {},
	}
	for _, src := range sorted {
		for lang, entries := range src.langs {
			langSet[lang] = struct{}{}
			if merged[lang] == nil {
				merged[lang] = make(map[string]string, len(entries))
			}
			for k, v := range entries {
				merged[lang][k] = v
			}
		}
	}

	newSupported := []string{"en-US", "zh-CN"}
	var extra []string
	for lang := range langSet {
		if lang != "en-US" && lang != "zh-CN" {
			extra = append(extra, lang)
		}
	}
	sort.Strings(extra)
	supportedLang = append(newSupported, extra...)

	builder := catalog.NewBuilder(catalog.Fallback(language.MustParse("en-US")))
	for lang, entries := range merged {
		tag := language.MustParse(lang)
		for k, v := range entries {
			_ = builder.SetString(tag, k, v)
		}
	}

	printerMapping = make(map[string]*message.Printer, len(supportedLang))
	for _, lang := range supportedLang {
		tag := language.MustParse(lang)
		printerMapping[lang] = message.NewPrinter(tag, message.Catalog(builder))
	}
}

func parseTranslationJSON(filePath string, data []byte) (string, map[string]string, error) {
	var flat map[string]string
	if err := json.Unmarshal(data, &flat); err != nil {
		return "", nil, err
	}
	base := strings.TrimSuffix(path.Base(filePath), ".json")
	tag, err := language.Parse(strings.ReplaceAll(base, "_", "-"))
	if err != nil {
		return "", nil, err
	}
	return tag.String(), flat, nil
}

// Sprint is like fmt.Sprint, but using language-specific formatting.
func Sprint(args ...interface{}) string {
	return getPrinter().Sprint(args...)
}

// Print is like fmt.Print, but using language-specific formatting.
func Print(args ...interface{}) (n int, err error) {
	return getPrinter().Print(args...)
}

// Sprintln is like fmt.Sprintln, but using language-specific formatting.
func Sprintln(args ...interface{}) string {
	return getPrinter().Sprintln(args...)
}

// Println is like fmt.Println, but using language-specific formatting.
func Println(args ...interface{}) (n int, err error) {
	return getPrinter().Println(args...)
}

// Sprintf is like fmt.Sprintf, but using language-specific formatting.
func Sprintf(format string, args ...interface{}) string {
	return getPrinter().Sprintf(format, args...)
}

// Printf is like fmt.Printf, but using language-specific formatting.
func Printf(format string, args ...interface{}) (n int, err error) {
	return getPrinter().Printf(format, args...)
}

func SetLang(lang string) error {
	langMu.RLock()
	var support bool
	for _, l := range supportedLang {
		if l == lang {
			support = true
			break
		}
	}
	langMu.RUnlock()
	if !support {
		return errors.New("lang not support")
	}
	langMu.Lock()
	gLang = lang
	langMu.Unlock()
	return nil
}

func GetLang() string {
	langMu.RLock()
	lang := gLang
	langMu.RUnlock()
	return lang
}
