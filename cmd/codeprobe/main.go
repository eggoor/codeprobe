package main

import (
	"fmt"
	"os"

	"github.com/eggoor/codeprobe/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "codeprobe:", err)
		os.Exit(1)
	}
}
