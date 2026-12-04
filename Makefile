ROOT := $(shell pwd)

VERSION=$(shell git describe --tags --long)
TARGET=$(ROOT)/main/gobase
all:build

.PHONY:dep
dep:
	go mod tidy

.PHONY:build
build:dep
	cd main && CGO_ENABLED=0 go build -ldflags "-X github.com/open-cmi/gobase/essential/cli.Version=${VERSION} -s -w" -o $(TARGET) main.go
	# 如需切回 CGo 版 sqlite3，可注释上一行并启用下面这行：
	# cd main && CGO_ENABLED=1 go build -tags cgo_sqlite -ldflags "-X github.com/open-cmi/gobase/essential/cli.Version=${VERSION} -s -w" -o $(TARGET) main.go

BUILDDIR?=/usr/local
.PHONY:install
install:
	mkdir -p ${BUILDDIR}/bin
	cp -rfp ${TARGET} ${BUILDDIR}/bin/

.PHONY:clean
clean:
	rm -r build/*
