package jsonparser

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Parser parser struct
type Parser struct {
	path string
}

// NewParser create a new parser
func NewParser(file string) *Parser {
	if file == "" || !strings.HasSuffix(file, ".json") {
		return nil
	}

	fi, err := os.Stat(file)
	if err != nil || fi.IsDir() {
		return nil
	}
	return &Parser{
		path: file,
	}
}

// Load load data from file description, skipping comment lines starting with #, /, or /*.
func (p *Parser) Load(v interface{}) error {
	data, err := os.ReadFile(p.path)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") {
			continue
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	return json.Unmarshal(buf.Bytes(), v)
}

// Save save data to file atomically via temp file + rename.
func (p *Parser) Save(v interface{}) error {
	content, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(p.path)
	tmpFile, err := os.CreateTemp(dir, ".tmp-jsonparser-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(content); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Chmod(0644); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, p.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
