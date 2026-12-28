//go:build !windows

package homies

import "os"

func makeLink(src, dst string) error { return os.Symlink(src, dst) }
