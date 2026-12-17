package main

import (
	"context"
	"fmt"
	"os"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

func main() {
	ctx := context.Background()
	wasm, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	r := wazero.NewRuntime(ctx)
	defer r.Close(ctx)
	if os.Getenv("SKIP_WASI") != "1" {
		if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
			fmt.Println("init error:", err)
			os.Exit(1)
		}
	}
	cfg := wazero.NewModuleConfig().
		WithArgs("guest", "42").
		WithEnv("GREETING", "hello wasi").
		WithStdout(os.Stdout).WithStderr(os.Stderr)
	if _, err := r.InstantiateWithConfig(ctx, wasm, cfg); err != nil {
		fmt.Println("instantiate error:", err)
		os.Exit(1)
	}
	fmt.Println("wazero done")
}
