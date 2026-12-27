package main

import (
	"embed"
	"io/fs"
	"log"
	"strings"
)

//go:embed all:frontend/dist
var frontend embed.FS

//go:embed VERSION
var versionFile string

func main() {
	assets, err := fs.Sub(frontend, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	if err := run(assets, strings.TrimSpace(versionFile)); err != nil {
		log.Fatal(err)
	}
}
