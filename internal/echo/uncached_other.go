//go:build !darwin

package echo

import "os"

func uncached(*os.File) {}
