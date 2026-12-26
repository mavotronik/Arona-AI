package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"golang.org/x/term"
)

// lineReader reads one dialog line. A terminal gets cursor movement; other input stays line-based.
type lineReader struct {
	out  io.Writer
	sc   *bufio.Scanner
	file *os.File
	tty  bool
}

func newLineReader(in io.Reader, out io.Writer) *lineReader {
	r := &lineReader{out: out, sc: bufio.NewScanner(in)}
	file, ok := in.(*os.File)
	if ok && term.IsTerminal(int(file.Fd())) {
		r.tty = true
		r.file = file
	}
	return r
}

func (r *lineReader) Read() (string, error) {
	if !r.tty {
		fmt.Fprint(r.out, "> ")
		if !r.sc.Scan() {
			if err := r.sc.Err(); err != nil {
				return "", err
			}
			return "", io.EOF
		}
		return r.sc.Text(), nil
	}
	return readTerminalLine(r.file, r.out)
}

func readTerminalLine(file *os.File, out io.Writer) (string, error) {
	fd := int(file.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = term.Restore(fd, state)
		EnsureCooked(file)
	}()

	fmt.Fprint(out, "> ")
	var ed lineEdit
	for {
		var buf [8]byte
		n, err := file.Read(buf[:1])
		if err != nil {
			return "", err
		}
		if n == 0 {
			continue
		}
		b := buf[0]
		switch b {
		case 3: // Ctrl-C
			fmt.Fprint(out, "\r\n")
			return "", io.EOF
		case 4: // Ctrl-D
			if len(ed.runes) == 0 {
				fmt.Fprint(out, "\r\n")
				return "", io.EOF
			}
		case '\r', '\n':
			fmt.Fprint(out, "\r\n")
			return string(ed.runes), nil
		case 127, 8:
			ed.backspace()
			ed.redraw(out)
		case 27:
			seq, err := readEscape(file)
			if err != nil {
				return "", err
			}
			ed.apply(seq)
			ed.redraw(out)
		default:
			if b < 32 {
				continue
			}
			r, err := readRune(file, b)
			if err != nil {
				return "", err
			}
			ed.insert(r)
			ed.redraw(out)
		}
	}
}

func readRune(file *os.File, first byte) (rune, error) {
	if first < utf8.RuneSelf {
		return rune(first), nil
	}
	buf := []byte{first}
	for !utf8.FullRune(buf) {
		var next [1]byte
		if _, err := file.Read(next[:]); err != nil {
			return 0, err
		}
		buf = append(buf, next[0])
		if len(buf) > utf8.UTFMax {
			break
		}
	}
	r, _ := utf8.DecodeRune(buf)
	return r, nil
}

func readEscape(file *os.File) (string, error) {
	var seq [1]byte
	if _, err := file.Read(seq[:]); err != nil {
		return "", err
	}
	if seq[0] != '[' && seq[0] != 'O' {
		return string(seq[0]), nil
	}
	out := []byte{seq[0]}
	for {
		if _, err := file.Read(seq[:]); err != nil {
			return "", err
		}
		out = append(out, seq[0])
		if seq[0] >= 0x40 && seq[0] <= 0x7e {
			return string(out), nil
		}
		if len(out) > 8 {
			return string(out), nil
		}
	}
}

type lineEdit struct {
	runes  []rune
	cursor int
}

func (e *lineEdit) insert(r rune) {
	e.runes = append(e.runes, 0)
	copy(e.runes[e.cursor+1:], e.runes[e.cursor:])
	e.runes[e.cursor] = r
	e.cursor++
}

func (e *lineEdit) backspace() {
	if e.cursor == 0 {
		return
	}
	e.runes = append(e.runes[:e.cursor-1], e.runes[e.cursor:]...)
	e.cursor--
}

func (e *lineEdit) apply(seq string) {
	switch seq {
	case "[D", "OD":
		if e.cursor > 0 {
			e.cursor--
		}
	case "[C", "OC":
		if e.cursor < len(e.runes) {
			e.cursor++
		}
	case "[H", "OH", "[1~":
		e.cursor = 0
	case "[F", "OF", "[4~":
		e.cursor = len(e.runes)
	case "[3~":
		if e.cursor < len(e.runes) {
			e.runes = append(e.runes[:e.cursor], e.runes[e.cursor+1:]...)
		}
	}
}

func (e *lineEdit) redraw(out io.Writer) {
	fmt.Fprint(out, "\r\033[K> ")
	fmt.Fprint(out, string(e.runes))
	if back := len(e.runes) - e.cursor; back > 0 {
		fmt.Fprintf(out, "\033[%dD", back)
	}
}
