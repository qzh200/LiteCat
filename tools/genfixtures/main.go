// Command genfixtures writes the sample cottage in every supported format
// into samples/.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"litecat/internal/formats"
	"litecat/internal/model"
	"litecat/internal/sample"
)

func main() {
	dir := "samples"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	doc := sample.BuildHouse()
	for _, f := range model.AllFormats {
		res, err := formats.Encode(doc, f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", f, err)
			os.Exit(1)
		}
		path := filepath.Join(dir, "cottage"+f.Ext())
		if err := os.WriteFile(path, res.Data, 0o644); err != nil {
			panic(err)
		}
		fmt.Printf("%-28s %7d bytes  %d blocks", path, len(res.Data), doc.NonAirCount())
		if len(res.Warnings) > 0 {
			fmt.Printf("  warnings=%v", res.Warnings)
		}
		fmt.Println()
	}
}
