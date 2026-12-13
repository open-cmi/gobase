# version 
VERSION      := $(shell git describe --tags --long 2>/dev/null)
LATEST_TAG   := $(shell git describe --tags --abbrev=0 2>/dev/null)
MINOR_TAG    := $(shell echo "$(LATEST_TAG)" | sed -E 's/^([vV]?[0-9]+\.[0-9]+)\.[0-9]+.*/\1.0/')
RELEASE_DATE := $(firstword $(shell git for-each-ref --format='%(creatordate:short)' "refs/tags/$(MINOR_TAG)" "refs/tags/$(LATEST_TAG)" 2>/dev/null) $(shell git show -s --format=%cs HEAD))
BUILD_TIME   := $(shell date '+%Y-%m-%dT%H:%M:%S%z')

CLI_PKG      := github.com/open-cmi/gobase/essential/cli
LDFLAGS      += -X $(CLI_PKG).Version=$(VERSION) -X $(CLI_PKG).ReleaseDate=$(RELEASE_DATE) -X $(CLI_PKG).BuildTime=$(BUILD_TIME)

# build tag variable
TAG_LIST := nomsgpack cgo_sqlite3
ifeq ($(DEV),1)
    TAG_LIST += dev
endif
TAG_LIST += $(EXTRA_TAGS)

FINAL_TAGS := $(strip $(TAG_LIST))
BUILD_TAGS := $(if $(FINAL_TAGS),-tags="$(FINAL_TAGS)")
