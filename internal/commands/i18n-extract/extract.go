package i18nextract

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/open-cmi/gobase/essential/cli"
)

const i18nImportPath = "github.com/open-cmi/gobase/essential/i18n"

var targetFuncs = map[string]bool{
	"Sprint":   true,
	"Sprintln": true,
	"Sprintf":  true,
	"Print":    true,
	"Println":  true,
	"Printf":   true,
}

type ExtractCommand struct{}

func (c *ExtractCommand) Synopsis() string {
	return "extract i18n keys from Go source files"
}

func (c *ExtractCommand) Run() error {
	fs := flag.NewFlagSet("i18n-extract", flag.ContinueOnError)
	srcDir := fs.String("src", ".", "root directory of Go source files to scan")
	outDir := fs.String("out", "internal/translation/locales", "output directory for <lang>.json files")
	langsFlag := fs.String("langs", "en-US,zh-CN", "comma-separated list of languages")
	srcLang := fs.String("srclang", "en-US", "source language")
	prune := fs.Bool("prune", false, "remove keys not found in source code")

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
	if len(langs) == 0 {
		return errors.New("no languages specified")
	}

	return run(*srcDir, *outDir, langs, *srcLang, *prune)
}

func init() {
	cli.Register("i18n-extract", &ExtractCommand{})
}

func run(srcDir, outDir string, langs []string, srcLang string, prune bool) error {
	keys, err := extractKeysFromDir(srcDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}

	for _, lang := range langs {
		outPath := filepath.Join(outDir, lang+".json")
		existing, err := loadLang(outPath)
		if err != nil {
			return err
		}

		merged := mergeKeys(existing, keys, lang == srcLang, prune)
		data, err := json.MarshalIndent(merged, "", "  ")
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

func extractKeysFromDir(root string) ([]string, error) {
	seen := make(map[string]struct{})
	var keys []string
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "vendor" || name == "node_modules" || name == "build" || name == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}

		fileKeys, err := extractKeysFromFile(fset, p)
		if err != nil {
			return err
		}
		for _, k := range fileKeys {
			if _, ok := seen[k]; !ok {
				seen[k] = struct{}{}
				keys = append(keys, k)
			}
		}
		return nil
	})
	return keys, err
}

func extractKeysFromFile(fset *token.FileSet, filePath string) ([]string, error) {
	f, err := parser.ParseFile(fset, filePath, nil, 0)
	if err != nil {
		return nil, err
	}

	var i18nIdent string
	for _, imp := range f.Imports {
		importVal, err := strconv.Unquote(imp.Path.Value)
		if err != nil || importVal != i18nImportPath {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				continue
			}
			i18nIdent = imp.Name.Name
		} else {
			i18nIdent = "i18n"
		}
		break
	}
	if i18nIdent == "" {
		return nil, nil
	}

	var keys []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok || ident.Name != i18nIdent || !targetFuncs[sel.Sel.Name] {
			return true
		}
		if s, ok := evalStringExpr(call.Args[0]); ok && s != "" {
			keys = append(keys, s)
		}
		return true
	})
	return keys, nil
}

func evalStringExpr(expr ast.Expr) (string, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		if err != nil {
			return "", false
		}
		return s, true
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, ok1 := evalStringExpr(e.X)
		right, ok2 := evalStringExpr(e.Y)
		if !ok1 || !ok2 {
			return "", false
		}
		return left + right, true
	case *ast.ParenExpr:
		return evalStringExpr(e.X)
	default:
		return "", false
	}
}

func loadLang(outPath string) (map[string]string, error) {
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

func mergeKeys(existing map[string]string, extracted []string, isSrcLang, prune bool) map[string]string {
	extractedSet := make(map[string]struct{}, len(extracted))
	for _, k := range extracted {
		extractedSet[k] = struct{}{}
	}

	out := make(map[string]string, len(existing)+len(extracted))
	for k, v := range existing {
		if prune {
			if _, ok := extractedSet[k]; !ok {
				continue
			}
		}
		out[k] = v
	}

	for _, k := range extracted {
		if _, ok := out[k]; ok {
			continue
		}
		if isSrcLang {
			out[k] = k
		} else {
			out[k] = ""
		}
	}
	return out
}
