package initial

import (
	"errors"
	"fmt"
	"sort"

	"github.com/open-cmi/gobase/essential/logger"
)

const (
	PhaseZero    = 0
	PhaseDefault = 50
	PhaseFinal   = 100
)

type Business struct {
	Init        func() error
	Fini        func()
	Priority    int
	Name        string
	initialized bool
}

var initiales []Business

func Init() error {
	var err error

	sort.SliceStable(initiales, func(i int, j int) bool {
		bz1 := initiales[i]
		bz2 := initiales[j]
		return bz1.Priority < bz2.Priority
	})

	for i := range initiales {
		bz := &initiales[i]
		if bz.Init == nil {
			bz.initialized = true
			continue
		}
		err = bz.Init()
		if err != nil {
			errmsg := fmt.Sprintf("initial %s init failed: %s", bz.Name, err.Error())
			return errors.New(errmsg)
		}
		bz.initialized = true
	}

	return nil
}

// Fini releases all initialized businesses in reverse initialization order.
func Fini() {
	for i := len(initiales) - 1; i >= 0; i-- {
		bz := &initiales[i]
		if !bz.initialized || bz.Fini == nil {
			continue
		}
		bz.Fini()
		bz.initialized = false
	}
}

func Register(name string, priority int, fn func() error) error {
	return RegisterWithFini(name, priority, fn, nil)
}

// RegisterWithFini registers both Init and Fini callbacks for a business module.
func RegisterWithFini(name string, priority int, initFn func() error, finiFn func()) error {
	for i := range initiales {
		bz := &initiales[i]
		if bz.Name == name {
			logger.Warnf("initial %s has been registered", name)
		}
	}

	initiales = append(initiales, Business{
		Init:     initFn,
		Fini:     finiFn,
		Name:     name,
		Priority: priority,
	})
	return nil
}
