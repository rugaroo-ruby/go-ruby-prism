package wasm

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed prism.wasm
var prismWasm []byte

type Memory struct {
	mem api.Memory
}

func NewMemory(mem api.Memory) *Memory {
	return &Memory{mem: mem}
}

func (m *Memory) Write(ptr uint64, data []byte) bool {
	return m.mem.Write(uint32(ptr), data)
}

func (m *Memory) Read(offset uint64, byteCount uint64) ([]byte, bool) {
	return m.mem.Read(uint32(offset), uint32(byteCount))
}

type ModFunc struct {
	fn api.Function
}

func NewModFunc(mod api.Module, name string) *ModFunc {
	return &ModFunc{fn: mod.ExportedFunction(name)}
}

func (f *ModFunc) Call(ctx context.Context, params ...uint64) (uint64, error) {
	result, err := f.fn.Call(ctx, params...)
	if err != nil {
		return 0, fmt.Errorf("failed to call the wasm func: %w", err)
	}

	if len(result) > 0 {
		return result[0], nil
	} else {
		return 0, nil
	}
}

type Runtime struct {
	runtime             wazero.Runtime
	mem                 *Memory
	modMalloc           *ModFunc
	modFree             *ModFunc
	modPmSerializeParse *ModFunc
	modPmBufferNew      *ModFunc
	modPmBufferValue    *ModFunc
	modPmBufferLength   *ModFunc
	modPmBufferFree     *ModFunc
}

// NewRuntime instantiates prism with wazero's default configuration.
func NewRuntime(ctx context.Context) (*Runtime, error) {
	return NewRuntimeWithConfig(ctx, nil)
}

// NewRuntimeWithConfig instantiates prism with the given wazero configuration;
// nil means the default. A config carrying a wazero.CompilationCache skips
// AOT-compiling prism.wasm after the first run.
func NewRuntimeWithConfig(ctx context.Context, config wazero.RuntimeConfig) (*Runtime, error) {
	var runtime wazero.Runtime
	if config == nil {
		runtime = wazero.NewRuntime(ctx)
	} else {
		runtime = wazero.NewRuntimeWithConfig(ctx, config)
	}

	wasi_snapshot_preview1.MustInstantiate(ctx, runtime)

	compiled, err := runtime.CompileModule(ctx, prismWasm)
	if err != nil {
		return nil, fmt.Errorf("failed to compile prism: %w", err)
	}

	// prism.wasm is a WASI reactor: _initialize runs its constructors before any export is called.
	mod, err := runtime.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("failed to instantiate prism: %w", err)
	}

	return &Runtime{
		runtime:             runtime,
		mem:                 NewMemory(mod.Memory()),
		modMalloc:           NewModFunc(mod, "malloc"),
		modFree:             NewModFunc(mod, "free"),
		modPmSerializeParse: NewModFunc(mod, "pm_serialize_parse"),
		modPmBufferNew:      NewModFunc(mod, "pm_buffer_new"),
		modPmBufferValue:    NewModFunc(mod, "pm_buffer_value"),
		modPmBufferLength:   NewModFunc(mod, "pm_buffer_length"),
		modPmBufferFree:     NewModFunc(mod, "pm_buffer_free"),
	}, nil
}

// Bytes returns prism.wasm, for a host that runs the same module itself (rugaroo's compiled programs embed it).
func Bytes() []byte {
	return append([]byte(nil), prismWasm...)
}

func (r *Runtime) Close(ctx context.Context) error {
	if err := r.runtime.Close(ctx); err != nil {
		return fmt.Errorf("failed to close the runtime: %w", err)
	}

	return nil
}

// Calloc is malloc plus zeroing: prism 2's wasm exports malloc but not calloc.
func (r *Runtime) Calloc(ctx context.Context, size uint64, count uint64) (uint64, error) {
	n := size * count
	ptr, err := r.modMalloc.Call(ctx, n)
	if err != nil {
		return 0, err
	}

	if ptr == 0 {
		return 0, fmt.Errorf("failed to allocate %d bytes", n)
	}

	if !r.mem.Write(ptr, make([]byte, n)) {
		return 0, fmt.Errorf("failed to zero %d bytes", n)
	}

	return ptr, nil
}

func (r *Runtime) Free(ctx context.Context, ptr uint64) error {
	_, err := r.modFree.Call(ctx, ptr)
	if err != nil {
		return fmt.Errorf("failed to free the memory: %w", err)
	}
	return nil
}

// BufferNew allocates and initializes a pm_buffer_t; pm_buffer_free releases it.
func (r *Runtime) BufferNew(ctx context.Context) (uint64, error) {
	ptr, err := r.modPmBufferNew.Call(ctx)
	if err != nil {
		return 0, err
	}

	if ptr == 0 {
		return 0, fmt.Errorf("failed to allocate a buffer")
	}

	return ptr, nil
}

func (r *Runtime) BufferValue(ctx context.Context, bufferPtr uint64) (uint64, error) {
	return r.modPmBufferValue.Call(ctx, bufferPtr)
}

func (r *Runtime) BufferLength(ctx context.Context, bufferPtr uint64) (uint64, error) {
	return r.modPmBufferLength.Call(ctx, bufferPtr)
}

func (r *Runtime) BufferFree(ctx context.Context, bufferPtr uint64) error {
	_, err := r.modPmBufferFree.Call(ctx, bufferPtr)
	if err != nil {
		return fmt.Errorf("failed to free the buffer: %w", err)
	}

	return nil
}

func (r *Runtime) SerializeParse(ctx context.Context, bufferPtr, sourcePtr, sourceLen, optPtr uint64) (uint64, error) {
	return r.modPmSerializeParse.Call(ctx, bufferPtr, sourcePtr, sourceLen, optPtr)
}

func (r *Runtime) MemoryWrite(ptr uint64, data []byte) bool {
	return r.mem.Write(ptr, data)
}

func (r *Runtime) MemoryRead(offset uint64, byteCount uint64) ([]byte, bool) {
	return r.mem.Read(offset, byteCount)
}
