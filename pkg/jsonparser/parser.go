package jsonparser

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strings"
)

// Parser parser struct
type Parser struct {
	path string
	fd   *os.File
}

// NewParser create a new parser
func NewParser(file string) *Parser {
	if file == "" || !strings.HasSuffix(file, ".json") {
		return nil
	}

	fd, err := os.OpenFile(file, os.O_RDWR, 0644)
	if err != nil {
		return nil
	}
	return &Parser{
		path: file,
		fd:   fd,
	}
}

// Load load data from file description, skipping comment lines starting with #, /, or /*.
func (p *Parser) Load(v interface{}) error {
	p.fd.Seek(0, 0)

	var buf bytes.Buffer
	scanner := bufio.NewScanner(p.fd)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") {
			continue
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return json.Unmarshal(buf.Bytes(), v)
}

// Save save data to file
func (p *Parser) Save(v interface{}) error {
	p.fd.Seek(0, 0)

	content, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}

	p.fd.Truncate(0)
	_, err = p.fd.Write(content)
	return err
}
