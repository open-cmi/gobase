ROOT := $(shell pwd)

include util.mk

TARGET=$(ROOT)/main/gobase
all:build

.PHONY:dep
dep:
	go mod tidy

.PHONY:build
build:dep
	CGO_ENABLED=0 go build $(BUILD_TAGS) -trimpath -ldflags "$(LDFLAGS) -s -w" -o $(TARGET) ./main
	# 如需切回 CGo 版 sqlite3，可注释上一行并启用下面这行：
	# CGO_ENABLED=1 go build -tags cgo_sqlite -ldflags "$(LDFLAGS) -s -w" -o $(TARGET) ./main

BUILDDIR?=/usr/local
.PHONY:install
install:
	mkdir -p ${BUILDDIR}/bin
	cp -rfp ${TARGET} ${BUILDDIR}/bin/

.PHONY:clean
clean:
	rm -r build/*
