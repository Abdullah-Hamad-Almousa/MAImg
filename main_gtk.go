//go:build freebsd || (linux && gtkhost)

package main

import (
	"io/fs"

	"modelai.website/maiimg/internal/gtkhost"
)

func run(assets fs.FS) error {
	return gtkhost.Run(assets)
}
