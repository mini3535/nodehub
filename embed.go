package main

import (
	"embed"
	"io/fs"
)

//go:embed web/dist
var webAssets embed.FS

//go:embed examples/nodes.yaml
var sample []byte

func embeddedWeb() fs.FS {
	root, err := fs.Sub(webAssets, "web/dist")
	if err != nil {
		panic(err)
	}
	return root
}
