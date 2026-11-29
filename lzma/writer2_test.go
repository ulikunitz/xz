// Copyright 2014-2022 Ulrich Kunitz. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lzma

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"

	"github.com/ulikunitz/xz/internal/randtxt"
)

func TestWriter2SmallDictionaryRoundTrip(t *testing.T) {
	tests := []struct {
		dictCap, bufSize, size int
		flush                  bool
	}{
		{4096, 4096, 8192, false},
		{4096, 4096, 8300, false},
		{4096, 4096, 25600, true},
		{16384, 4096, 40000, false},
		{32768, 4096, 36000, true},
		{4096, maxMatchLen, 150000, true},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("dict=%d/buf=%d/size=%d/flush=%t",
			tc.dictCap, tc.bufSize, tc.size, tc.flush), func(t *testing.T) {
			data := make([]byte, tc.size)
			if _, err := rand.New(rand.NewSource(42)).Read(data); err != nil {
				t.Fatal(err)
			}
			var encoded bytes.Buffer
			w, err := (Writer2Config{DictCap: tc.dictCap, BufSize: tc.bufSize}).NewWriter2(&encoded)
			if err != nil {
				t.Fatal(err)
			}
			if n, err := w.Write(data); err != nil || n != len(data) {
				t.Fatalf("Write returned %d, %v; want %d, nil", n, err, len(data))
			}
			if tc.flush {
				if err := w.Flush(); err != nil {
					t.Fatalf("Flush: %v", err)
				}
				tail := data[:4096]
				if n, err := w.Write(tail); err != nil || n != len(tail) {
					t.Fatalf("Write tail returned %d, %v", n, err)
				}
				data = append(data, tail...)
			}
			if err := w.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if tc.dictCap == 4096 && tc.bufSize == 4096 && !tc.flush {
				ctype, err := headerChunkType(encoded.Bytes()[0])
				if err != nil {
					t.Fatal(err)
				}
				want := cUD
				if tc.size > 8192 {
					want = cLRND
				}
				if ctype != want {
					t.Fatalf("first chunk type %v; want %v", ctype, want)
				}
			}
			r, err := (Reader2Config{DictCap: tc.dictCap}).NewReader2(&encoded)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("ReadAll: %v", err)
			}
			if !bytes.Equal(got, data) {
				t.Fatalf("decoded %d bytes; want %d matching bytes", len(got), len(data))
			}
		})
	}
}

type failingWriter2 struct {
	err error
}

func (w failingWriter2) Write([]byte) (int, error) { return 0, w.err }

func TestWriter2CloseFlushError(t *testing.T) {
	want := errors.New("underlying write failed")
	for _, flush := range []bool{false, true} {
		t.Run(fmt.Sprintf("flush=%t", flush), func(t *testing.T) {
			w, err := NewWriter2(failingWriter2{err: want})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("data")); err != nil {
				t.Fatal(err)
			}
			if flush {
				if err := w.Flush(); !errors.Is(err, want) {
					t.Fatalf("Flush error %v; want underlying error", err)
				}
			}
			if err := w.Close(); !errors.Is(err, want) {
				t.Fatalf("Close error %v; want underlying error", err)
			}
		})
	}
}

func TestWriter2WriteErrorPersists(t *testing.T) {
	want := errors.New("underlying write failed")
	w, err := (Writer2Config{DictCap: 4096}).NewWriter2(failingWriter2{err: want})
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 150000)
	if _, err := rand.New(rand.NewSource(42)).Read(data); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); !errors.Is(err, want) {
		t.Fatalf("Write error %v; want underlying error", err)
	}
	if n, err := w.Write([]byte("more")); n != 0 || !errors.Is(err, want) {
		t.Fatalf("subsequent Write returned %d, %v; want 0 and underlying error", n, err)
	}
	if err := w.Flush(); !errors.Is(err, want) {
		t.Fatalf("Flush error %v; want underlying error", err)
	}
	if err := w.Close(); !errors.Is(err, want) {
		t.Fatalf("Close error %v; want underlying error", err)
	}
}

func TestWriter2(t *testing.T) {
	var buf bytes.Buffer
	w, err := Writer2Config{DictCap: 4096}.NewWriter2(&buf)
	if err != nil {
		t.Fatalf("NewWriter error %s", err)
	}
	n, err := w.Write([]byte{'a'})
	if err != nil {
		t.Fatalf("w.Write([]byte{'a'}) error %s", err)
	}
	if n != 1 {
		t.Fatalf("w.Write([]byte{'a'}) returned %d; want %d", n, 1)
	}
	if err = w.Flush(); err != nil {
		t.Fatalf("w.Flush() error %s", err)
	}
	// check that double Flush doesn't write another chunk
	if err = w.Flush(); err != nil {
		t.Fatalf("w.Flush() error %s", err)
	}
	if err = w.Close(); err != nil {
		t.Fatalf("w.Close() error %s", err)
	}
	p := buf.Bytes()
	want := []byte{1, 0, 0, 'a', 0}
	if !bytes.Equal(p, want) {
		t.Fatalf("bytes written %#v; want %#v", p, want)
	}
}

func TestCycle1(t *testing.T) {
	var buf bytes.Buffer
	w, err := Writer2Config{DictCap: 4096}.NewWriter2(&buf)
	if err != nil {
		t.Fatalf("NewWriter error %s", err)
	}
	n, err := w.Write([]byte{'a'})
	if err != nil {
		t.Fatalf("w.Write([]byte{'a'}) error %s", err)
	}
	if n != 1 {
		t.Fatalf("w.Write([]byte{'a'}) returned %d; want %d", n, 1)
	}
	if err = w.Close(); err != nil {
		t.Fatalf("w.Close() error %s", err)
	}
	r, err := Reader2Config{DictCap: 4096}.NewReader2(&buf)
	if err != nil {
		t.Fatalf("NewReader error %s", err)
	}
	p := make([]byte, 3)
	n, err = r.Read(p)
	t.Logf("n %d error %v", n, err)
}

func TestCycle2(t *testing.T) {
	buf := new(bytes.Buffer)
	w, err := Writer2Config{DictCap: 4096}.NewWriter2(buf)
	if err != nil {
		t.Fatalf("NewWriter error %s", err)
	}
	// const txtlen = 1024
	const txtlen = 2100000
	io.CopyN(buf, randtxt.NewReader(rand.NewSource(42)), txtlen)
	txt := buf.String()
	buf.Reset()
	n, err := io.Copy(w, strings.NewReader(txt))
	if err != nil {
		t.Fatalf("Compressing copy error %s", err)
	}
	if n != txtlen {
		t.Fatalf("Compressing data length %d; want %d", n, txtlen)
	}
	if err = w.Close(); err != nil {
		t.Fatalf("w.Close error %s", err)
	}
	t.Logf("buf.Len() %d", buf.Len())
	r, err := Reader2Config{DictCap: 4096}.NewReader2(buf)
	if err != nil {
		t.Fatalf("NewReader error %s", err)
	}
	out := new(bytes.Buffer)
	n, err = io.Copy(out, r)
	if err != nil {
		t.Fatalf("Decompressing copy error %s after %d bytes", err, n)
	}
	if n != txtlen {
		t.Fatalf("Decompression data length %d; want %d", n, txtlen)
	}
	if txt != out.String() {
		t.Fatal("decompressed data differs from original")
	}
}
