//go:build lith

package main

import _ "embed"

// Lithium внутри программы: отдельный файл не нужен.
//
//go:embed lithium.gguf
var embedded []byte
