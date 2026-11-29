package nlzma

import (
	"errors"
	"fmt"
	"io"
	"math"
)

type lzDecoder struct {
	data []byte
	r    int

	// off is the total offset of the end of the data slice
	off int64

	windowSize int
	bufSize    int
}

func (d *lzDecoder) init(windowSize int) error {
	if !(0 <= windowSize && int64(windowSize) <= math.MaxUint32) {
		return fmt.Errorf("lzma: window size: %d out of range [%d..%d]",
			windowSize, 0, int64(math.MaxUint32))
	}
	bufSize := 2 * windowSize
	if !(0 <= bufSize && int64(bufSize) <= math.MaxUint32) {
		bufSize = math.MaxUint32
	}
	if cap(d.data) > bufSize {
		bufSize = cap(d.data)
	}

	*d = lzDecoder{
		data:       d.data[:0],
		r:          0,
		off:        0,
		windowSize: windowSize,
		bufSize:    bufSize,
	}

	return nil
}

func (d *lzDecoder) reset() {
	d.data = d.data[:0]
	d.r = 0
	d.off = 0

	if cap(d.data) > d.bufSize {
		d.bufSize = cap(d.data)
	}
}

func (d *lzDecoder) byteAtEnd(off int) byte {
	i := len(d.data) - off
	if !(0 <= i && i < len(d.data)) {
		return 0
	}
	return d.data[i]
}

func (d *lzDecoder) Read(p []byte) (n int, err error) {
	n = copy(p, d.data[d.r:])
	d.r += n
	return n, nil
}

func (d *lzDecoder) WriteTo(w io.Writer) (n int64, err error) {
	k, err := w.Write(d.data[d.r:])
	d.r += k
	return int64(k), err
}

func (d *lzDecoder) available() int {
	k := min(d.r, max(len(d.data)-d.windowSize, 0))
	return d.bufSize - len(d.data) + k
}

// prune evicts data from the buffer and returns the available space
func (d *lzDecoder) prune() int {
	k := min(d.r, max(len(d.data)-d.windowSize, 0))
	if k > 0 {
		l := copy(d.data, d.data[k:])
		d.data = d.data[:l]
		d.r -= k
	}
	return d.bufSize - len(d.data)
}

func (d *lzDecoder) add(p ...byte) {
	a := cap(d.data) - len(d.data)
	if a < len(p) {
		k := min(max(2*cap(d.data), 1024), d.bufSize)
		q := d.data
		d.data = make([]byte, len(q), k)
		copy(d.data, q)
	}
	d.data = append(d.data, p...)
}

// ErrFullBuffer is returned when the buffer is full and no more data can be
// written to it.
var ErrFullBuffer = errors.New("lzma: full buffer")

func (d *lzDecoder) WriteByte(c byte) error {
	if a := d.bufSize - len(d.data); a < 1 {
		if d.prune() < 1 {
			return ErrFullBuffer
		}
	}
	d.add(c)
	d.off++
	return nil
}

func (d *lzDecoder) Write(p []byte) (n int, err error) {
	n = len(p)
	if a := d.bufSize - len(d.data); a < n {
		if n > d.prune() {
			return 0, ErrFullBuffer
		}
	}
	d.add(p...)
	d.off += int64(n)
	return n, nil
}
