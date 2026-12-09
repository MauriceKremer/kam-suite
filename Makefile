# Local development helpers for KAM and KAMmon.
#
#   make run          build both, then run KAM and KAMmon side by side
#   make run-kam      run only KAM
#   make run-kammon   run only KAMmon
#   make demo         run KAMmon in demo mode (fake KAM, no radio needed)
#   make build        build kam/kam and kammon/kammon
#   make test         vet and test all three modules
#   make clean        remove the built binaries
#
# Each program runs from its own module directory, so relative paths in the
# configs (kam.db, rooms/) resolve the same way as with `go run .`.
# Override the configs on the command line, for example:
#   make run KAM_CONFIG=kam.yml.local KAMMON_CONFIG=kammon.local.yml

SHELL := bash

KAM_CONFIG    ?= kam.yml
# Prefer the local KAMmon copy with your own passwords when it exists.
KAMMON_CONFIG ?= $(if $(wildcard kammon/kammon.local.yml),kammon.local.yml,kammon.yml)

KAM_BIN    := kam/kam
KAMMON_BIN := kammon/kammon

.PHONY: all build build-kam build-kammon run run-kam run-kammon demo test clean

all: build

build: build-kam build-kammon

build-kam:
	cd kam && go build -o kam .

build-kammon:
	cd kammon && go build -o kammon ./cmd/kammon

# Start both in the background. Ctrl-C reaches both (same process group) and
# each shuts down gracefully. If one exits on its own, the other is stopped.
run: build
	@echo "kam    -config $(KAM_CONFIG)"
	@echo "kammon -config $(KAMMON_CONFIG)"
	@(cd kam && exec ./kam -config $(KAM_CONFIG)) & kam_pid=$$!; \
	(cd kammon && exec ./kammon -config $(KAMMON_CONFIG)) & mon_pid=$$!; \
	trap 'kill -INT $$kam_pid $$mon_pid 2>/dev/null; wait' INT TERM; \
	wait -n; status=$$?; \
	kill -INT $$kam_pid $$mon_pid 2>/dev/null; wait; \
	exit $$status

run-kam: build-kam
	cd kam && ./kam -config $(KAM_CONFIG)

run-kammon: build-kammon
	cd kammon && ./kammon -config $(KAMMON_CONFIG)

demo: build-kammon
	cd kammon && ./kammon -demo

test:
	go vet ./kam/... ./kammon/... ./kamstack/...
	go test -race ./kam/... ./kammon/... ./kamstack/...

clean:
	rm -f $(KAM_BIN) $(KAMMON_BIN)
