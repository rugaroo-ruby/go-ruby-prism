PRISM_SOURCE_DIR := prism

.PHONY: all init_submodules wasm_build config generate format test clean

all: init_submodules wasm_build config generate format

init_submodules:
		@echo "Initializing submodules"
		git submodule update --init --recursive

# Builds prism.wasm inside a container from the released gem (Dockerfile.wasm),
# so that neither Ruby nor the WASI SDK has to be installed on the host.
# prism.wasm is committed, so this only needs to run when prism moves.
# The last stage is a scratch layer holding only prism.wasm, exported as files:
# a container cannot be created from an image without a command.
wasm_build:
		@echo "Building wasm"
		docker build --no-cache -f Dockerfile.wasm --output type=local,dest=wasm .
		@echo "Wrote wasm/prism.wasm"

# Copies the node definitions out of the pinned submodule. The generator reads
# this file, so it has to stay in step with prism.wasm.
config:
		@echo "Syncing config.yml from $(PRISM_SOURCE_DIR)"
		cp $(PRISM_SOURCE_DIR)/config.yml config.yml

generate:
		@echo "Generating go files"
		go generate ./...
		go fmt ./...

format:
		@echo "Formatting go files"
		go fmt ./...

test:
		@echo "Running tests"
		go test -race ./...

clean:
		@echo "Cleaning up"
		rm -fr wasm/prism.wasm

