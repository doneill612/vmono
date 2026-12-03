package cli

import (
	"os"

	"github.com/muesli/termenv"
)

// enableEscapes turns on escape code processing in a Windows console, which is
// off by default in some. It fails on consoles too old to have it.
func enableEscapes(f *os.File) (restore func(), err error) {
	undo, err := termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(f))
	if err != nil {
		return nil, err
	}
	return func() { _ = undo() }, nil
}
