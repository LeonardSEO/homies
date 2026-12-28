// Command homies gives every client its own home folder, so every CLI keeps separate logins.
package main

import (
	"os"

	"github.com/LeonardSEO/homies/internal/homies"
)

var version string // set by GoReleaser

func main() { os.Exit(homies.Main(version)) }
