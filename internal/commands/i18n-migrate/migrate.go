package i18nmigrate

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/open-cmi/gobase/essential/cli"
)

type legacyPlaceHolder struct {
	ID     string `json:"id"`
	String string `json:"string"`
	ArgNum int    `json:"argNum"`
}

type legacyMessageItem struct {
	ID           string              `json:"id"`
	Message      string              `json:"message"`
	Translation  string              `json:"translation"`
	PlaceHolders []legacyPlaceHolder `json:"placeholders"`
}

type legacyMessageStruct struct {
	Language string              `json:"language"`
	Messages []legacyMessageItem `json:"messages"`
}

type MigrateCommand struct{}

func (c *MigrateCommand) Synopsis() string {
	return "migrate legacy gotext JSON files to flat <lang>.json"
}

func (c *MigrateCommand) Run() error {
	fs := flag.NewFlagSet("i18n-migrate", flag.ContinueOnError)
	dir := fs.String("dir", "internal/translation/locales", "locales directory containing <lang>/out.gotext.json")
	langsFlag := fs.String("langs", "", "comma-separated list of languages (optional, auto-discovered if empty)")

	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}

	var langs []string
	for _, l := range strings.Split(*langsFlag, ",") {
		l = strings.TrimSpace(l)
		if l != "" {
			langs = append(langs, l)
		}
	}

	return run(*dir, langs)
}

func init() {
	cli.Register("i18n-migrate", &MigrateCommand{})
}

func run(dir string, langs []string) error {
	if len(langs) == 0 {
		discovered, err := discoverLangs(dir)
		if err != nil {
			return err
		}
		langs = discovered
	}
	if len(langs) == 0 {
		return errors.New("no legacy gotext locale directories found")
	}

	for _, lang := range langs {
		outPath := filepath.Join(dir, lang+".json")
		result, err := loadExistingFlat(outPath)
		if err != nil {
			return err
		}

		// Import out.gotext.json first, then messages.gotext.json so manual messages override if both exist.
		for _, name := range []string{"out.gotext.json", "messages.gotext.json"} {
			legacyPath := filepath.Join(dir, lang, name)
			if err := mergeLegacyFile(legacyPath, result); err != nil {
				return err
			}
		}

		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return err
		}
		data = append(data, '\n')
		if err := os.WriteFile(outPath, data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func discoverLangs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var langs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		langDir := filepath.Join(dir, e.Name())
		if fileExists(filepath.Join(langDir, "out.gotext.json")) || fileExists(filepath.Join(langDir, "messages.gotext.json")) {
			langs = append(langs, e.Name())
		}
	}
	return langs, nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func loadExistingFlat(outPath string) (map[string]string, error) {
	data, err := os.ReadFile(outPath)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]string), nil
		}
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", outPath, err)
	}
	if m == nil {
		m = make(map[string]string)
	}
	return m, nil
}

func mergeLegacyFile(legacyPath string, dst map[string]string) error {
	data, err := os.ReadFile(legacyPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var legacy legacyMessageStruct
	if err := json.Unmarshal(data, &legacy); err != nil {
		return fmt.Errorf("parse %s: %w", legacyPath, err)
	}
	for _, item := range legacy.Messages {
		if item.Translation == "" {
			continue
		}
		id := item.ID
		tr := item.Translation
		for _, ph := range item.PlaceHolders {
			tr = strings.Replace(tr, fmt.Sprintf("{%s}", ph.ID), ph.String, 1)
			placeHolder := fmt.Sprintf("[%d]", ph.ArgNum)
			id = strings.ReplaceAll(id, fmt.Sprintf("{%s}", ph.ID), strings.ReplaceAll(ph.String, placeHolder, ""))
		}
		dst[id] = tr
	}
	return nil
}
