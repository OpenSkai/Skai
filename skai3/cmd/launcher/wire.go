package launcher

import (
	"encoding/binary"
	"fmt"
	"io"
)

const header = 5

type frame struct {
	kind byte
	data []byte
	err  error
}

func readFrame(r io.Reader) frame {
	var h [header]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return frame{err: err}
	}
	size := binary.BigEndian.Uint32(h[1:])
	limit := uint32(1024)
	switch h[0] {
	case 'A':
		limit = 1 << 20
	case 'H', 'I', 'F', 'Q', 'R':
	default:
		return frame{err: fmt.Errorf("unknown frame %q", h[0])}
	}
	if size > limit-header || size == 0 {
		return frame{err: fmt.Errorf("invalid %c length %d", h[0], size)}
	}
	f := frame{kind: h[0], data: make([]byte, size)}
	_, f.err = io.ReadFull(r, f.data)
	return f
}

func readLoop(r io.Reader, in chan<- frame, done <-chan struct{}) {
	for {
		f := readFrame(r)
		select {
		case in <- f:
		case <-done:
			return
		}
		if f.err != nil {
			return
		}
	}
}

func (f frame) write(w io.Writer) error {
	var h [header]byte
	h[0] = f.kind
	binary.BigEndian.PutUint32(h[1:], uint32(len(f.data)))
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	_, err := w.Write(f.data)
	return err
}

func writeLoop(w io.Writer, out <-chan frame, written chan<- error, done <-chan struct{}) {
	for {
		select {
		case f := <-out:
			err := f.write(w)
			written <- err
			if err != nil {
				return
			}
		case <-done:
			return
		}
	}
}
