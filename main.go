package main

import (
	"embed"
	"io/fs"
	"log"
)

//go:embed all:frontend/dist
var frontend embed.FS

func main() {
	assets, err := fs.Sub(frontend, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	if err := run(assets); err != nil {
		log.Fatal(err)
	}
}
