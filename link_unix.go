//go:build !windows

package main

import "os"

func makeLink(src, dst string) error { return os.Symlink(src, dst) }
