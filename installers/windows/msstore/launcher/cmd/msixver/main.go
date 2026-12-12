// Command msixver prints the four-part MSIX version for a Lomorage release version.
//
//	go run ./cmd/msixver 2026-12-07.12-22-30.0.7bb2713   # 2026.1207.1222.0
package main

import (
	"fmt"
	"os"

	"github.com/lomorage/lomod/installers/windows/msstore/launcher/internal/storever"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: msixver <release-version>")
		os.Exit(2)
	}
	v, err := storever.FromRelease(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(v)
}
