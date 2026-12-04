//go:build !gui

// Command torall-gui is built with -tags gui. Without the tag this stub keeps
// `go build ./...`, `go vet ./...` and `go test ./...` working on machines
// without GTK4/WebKitGTK development packages.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "torall-gui: build with -tags gui (requires GTK4 and WebKitGTK 6.0 development packages)")
	os.Exit(1)
}
