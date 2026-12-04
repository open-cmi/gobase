package i18n

import (
	"errors"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var printerMapping map[string]*message.Printer = make(map[string]*message.Printer)

var supportedLang []string = []string{"en-US", "zh-CN"}

var (
	langMu sync.RWMutex
	gLang  string
)

func getPrinter() *message.Printer {
	langMu.RLock()
	p := printerMapping[gLang]
	langMu.RUnlock()
	return p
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
	var support bool = false
	for _, l := range supportedLang {
		if l == lang {
			support = true
			break
		}
	}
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

func init() {
	gLang = "zh-CN"
	for _, lang := range supportedLang {
		tag := language.MustParse(lang)
		p := message.NewPrinter(tag)
		printerMapping[lang] = p
	}
}
