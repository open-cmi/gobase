package initial

import (
	"fmt"
	"sort"

	"github.com/open-cmi/gobase/essential/logger"
)

const (
	PhaseZero      = 0
	PhaseEssential = 10
	PhaseDefault   = 50
	PhaseFinal     = 100
)

type business struct {
	Init        func() error
	Fini        func()
	Priority    int
	Name        string
	initialized bool
}

var businesses []business

func Init() error {
	var err error

	sort.SliceStable(businesses, func(i int, j int) bool {
		bz1 := businesses[i]
		bz2 := businesses[j]
		return bz1.Priority < bz2.Priority
	})

	for i := range businesses {
		bz := &businesses[i]
		if bz.Init == nil {
			bz.initialized = true
			continue
		}
		err = bz.Init()
		if err != nil {
			return fmt.Errorf("module %s init failed: %s", bz.Name, err.Error())
		}
		bz.initialized = true
	}

	return nil
}

// Fini releases all initialized businesses in reverse initialization order.
func Fini() {
	for i := len(businesses) - 1; i >= 0; i-- {
		bz := &businesses[i]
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
	for i := range businesses {
		bz := &businesses[i]
		if bz.Name == name {
			logger.Warnf("initial %s has been registered", name)
		}
	}

	businesses = append(businesses, business{
		Init:     initFn,
		Fini:     finiFn,
		Name:     name,
		Priority: priority,
	})
	return nil
}
