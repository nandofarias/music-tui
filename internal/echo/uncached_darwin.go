package echo

import (
	"os"

	"golang.org/x/sys/unix"
)

func uncached(f *os.File) { unix.FcntlInt(f.Fd(), unix.F_NOCACHE, 1) }
