package cli

import (
	"os"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// EnsureCooked puts a terminal back into a normal line-oriented mode.
// ble.sh and a previous raw session can leave OPOST off, so a plain Restore
// of the inherited state is not enough.
func EnsureCooked(file *os.File) {
	if file == nil || !term.IsTerminal(int(file.Fd())) {
		return
	}
	fd := int(file.Fd())
	termios, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return
	}
	termios.Iflag |= unix.ICRNL | unix.IXON
	termios.Oflag |= unix.OPOST | unix.ONLCR
	termios.Lflag |= unix.ICANON | unix.ECHO | unix.ECHOE | unix.ECHOK | unix.ISIG | unix.IEXTEN
	_ = unix.IoctlSetTermios(fd, unix.TCSETS, termios)
}
