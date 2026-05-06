VERSION ?= 0.1.0
TARGET_OS ?= windows
TARGET_ARCH ?= amd64
CHANNEL ?= release

run:
	go run main.go

tidy:
	go mod tidy

windows:
	VERSION=$(VERSION) TARGET_OS=$(TARGET_OS) TARGET_ARCH=$(TARGET_ARCH) CHANNEL=$(CHANNEL) ./build.sh
