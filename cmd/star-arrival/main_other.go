//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "star-arrival draws over a game that runs on Windows, and so runs only there")
	os.Exit(1)
}
