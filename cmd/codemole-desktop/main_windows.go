//go:build windows

package main

import (
	"fmt"
	"os"

	"github.com/JaviSarria/codemole/internal/desktop"
)

func main() {
	if err := desktop.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
