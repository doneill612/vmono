//go:build !windows

package cli

import "os"

// enableEscapes prepares a terminal to interpret escape codes, which Unix
// terminals already do.
func enableEscapes(*os.File) (restore func(), err error) {
	return func() {}, nil
}
