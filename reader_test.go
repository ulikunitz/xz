// Copyright 2014-2022 Ulrich Kunitz. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xz

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"math/rand"
	"os"
	"testing"

	"github.com/ulikunitz/xz/lzma"
)

func readerTestStream(t *testing.T, dictCap int64) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := (WriterConfig{DictCap: 4096}).NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("sample")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	setReaderTestDict(t, data, HeaderLen, dictCap)
	return data
}

func setReaderTestDict(t *testing.T, data []byte, offset int, dictCap int64) {
	t.Helper()
	h := blockHeader{
		compressedSize:   -1,
		uncompressedSize: -1,
		filters:          []filter{&lzmaFilter{dictCap: dictCap}},
	}
	block, err := h.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(block) != (int(data[offset])+1)*4 {
		t.Fatal("replacement block header has a different size")
	}
	copy(data[offset:], block)
}

func TestReaderConfigVerifyDoesNotChangeConfig(t *testing.T) {
	tests := []struct {
		config ReaderConfig
		valid  bool
	}{
		{ReaderConfig{}, true},
		{ReaderConfig{DictCap: 4096, SingleStream: true}, true},
		{ReaderConfig{DictCap: 1, SingleStream: true}, false},
	}
	for _, tc := range tests {
		config := tc.config
		err := config.Verify()
		if (err == nil) != tc.valid {
			t.Fatalf("Verify(%+v) returned %v", tc.config, err)
		}
		if config != tc.config {
			t.Fatalf("Verify changed config from %+v to %+v", tc.config, config)
		}
	}
	var config *ReaderConfig
	if err := config.Verify(); err == nil {
		t.Fatal("Verify(nil) returned no error")
	}
}

func TestReaderDefaultDictionaryLimit(t *testing.T) {
	const limit = 128 << 20
	for _, tc := range []struct {
		dictCap int64
		reject  bool
	}{
		{64 << 20, false},
		{limit, false},
		{192 << 20, true},
	} {
		t.Run(fmt.Sprintf("dictionary=%d", tc.dictCap), func(t *testing.T) {
			src := bytes.NewReader(readerTestStream(t, tc.dictCap))
			r, err := NewReader(src)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(r)
			if !tc.reject {
				if err != nil || string(data) != "sample" {
					t.Fatalf("ReadAll returned %q, %v; want sample, nil", data, err)
				}
				return
			}
			var dictErr *lzma.ErrDictSize
			if !errors.As(err, &dictErr) || dictErr.ConfigDictCap != limit ||
				dictErr.HeaderDictSize != uint32(tc.dictCap) {
				t.Fatalf("ReadAll error %v; want dictionary limit error", err)
			}
			if len(data) != 0 || src.Size()-int64(src.Len()) != HeaderLen+12 {
				t.Fatalf("rejected after %d decoded bytes and %d input bytes",
					len(data), src.Size()-int64(src.Len()))
			}
		})
	}
}

func TestFilterReaderDefaultDictionaryLimit(t *testing.T) {
	for _, cfg := range []*ReaderConfig{nil, {}} {
		f := lzmaFilter{dictCap: 64 << 20}
		r, err := f.reader(bytes.NewReader([]byte{0}), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
		f.dictCap = 192 << 20
		_, err = f.reader(bytes.NewReader([]byte{0}), cfg)
		var dictErr *lzma.ErrDictSize
		if !errors.As(err, &dictErr) || dictErr.ConfigDictCap != 128<<20 {
			t.Fatalf("filter error %v; want default dictionary limit error", err)
		}
		if cfg != nil && cfg.DictCap != 0 {
			t.Fatalf("filter changed caller's DictCap to %d", cfg.DictCap)
		}
	}
}

func TestReaderDictionaryLimit(t *testing.T) {
	tests := []struct {
		dictCap int64
		limit   int
		reject  bool
	}{
		{4096, 0, false},
		{8 << 20, 0, false},
		{16 << 20, 0, false},
		{lzma.MaxDictCap, 0, true},
		{4096, 8192, false},
		{8192, 8192, false},
		{12288, 8192, true},
		{16 << 20, 16 << 20, false},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("dictionary=%d/limit=%d", tc.dictCap, tc.limit), func(t *testing.T) {
			src := bytes.NewReader(readerTestStream(t, tc.dictCap))
			r, err := (ReaderConfig{DictCap: tc.limit}).NewReader(src)
			if err != nil {
				t.Fatal(err)
			}
			limit := tc.limit
			if limit == 0 {
				limit = 128 << 20
			}
			if r.DictCap != limit {
				t.Fatalf("reader DictCap %d; want %d", r.DictCap, limit)
			}
			data, err := io.ReadAll(r)
			if tc.reject {
				var dictErr *lzma.ErrDictSize
				if !errors.As(err, &dictErr) {
					t.Fatalf("ReadAll error %v; want *lzma.ErrDictSize", err)
				}
				if dictErr.ConfigDictCap != limit || uint64(dictErr.HeaderDictSize) != uint64(tc.dictCap) {
					t.Fatalf("dictionary error: limit %d, header %d", dictErr.ConfigDictCap, dictErr.HeaderDictSize)
				}
				if len(data) != 0 || src.Size()-int64(src.Len()) != HeaderLen+12 {
					t.Fatalf("rejected after %d decoded bytes and %d input bytes",
						len(data), src.Size()-int64(src.Len()))
				}
				return
			}
			if err != nil || string(data) != "sample" {
				t.Fatalf("ReadAll returned %q, %v; want sample, nil", data, err)
			}
		})
	}
}

func TestReaderDictionaryLimitMultipleStreams(t *testing.T) {
	first := readerTestStream(t, 4096)
	second := readerTestStream(t, 8192)
	r, err := (ReaderConfig{DictCap: 4096}).NewReader(bytes.NewReader(append(first, second...)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	var dictErr *lzma.ErrDictSize
	if !errors.As(err, &dictErr) || dictErr.ConfigDictCap != 4096 || dictErr.HeaderDictSize != 8192 {
		t.Fatalf("ReadAll error %v; want dictionary limit error", err)
	}
	if string(data) != "sample" {
		t.Fatalf("ReadAll returned %q; want sample", data)
	}
}

func TestReaderDictionaryLimitMultipleBlocks(t *testing.T) {
	var encoded bytes.Buffer
	w, err := (WriterConfig{DictCap: 4096, BlockSize: 6}).NewWriter(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("sample")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("second")); err != nil {
		t.Fatal(err)
	}
	secondHeader := encoded.Len() - w.bw.headerLen
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	setReaderTestDict(t, encoded.Bytes(), secondHeader, 8192)
	r, err := (ReaderConfig{DictCap: 4096}).NewReader(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	var dictErr *lzma.ErrDictSize
	if !errors.As(err, &dictErr) || dictErr.ConfigDictCap != 4096 || dictErr.HeaderDictSize != 8192 {
		t.Fatalf("ReadAll error %v; want dictionary limit error", err)
	}
	if string(data) != "sample" {
		t.Fatalf("ReadAll returned %q; want sample", data)
	}
}

func TestReaderRejectsOversizedDictionaryBeforePayload(t *testing.T) {
	data, err := hex.DecodeString("fd377a585a000000ff12d9410200210128000000e6a011b300")
	if err != nil {
		t.Fatal(err)
	}
	src := bytes.NewReader(data)
	r, err := NewReader(src)
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Read(make([]byte, 1))
	var dictErr *lzma.ErrDictSize
	if n != 0 || !errors.As(err, &dictErr) ||
		dictErr.ConfigDictCap != 128<<20 || dictErr.HeaderDictSize != lzma.MaxDictCap {
		t.Fatalf("Read returned %d, %v; want oversized dictionary error", n, err)
	}
	if src.Len() != 1 {
		t.Fatalf("remaining input %d; want 1 byte", src.Len())
	}
}

func TestReaderUsesBlockDictionary(t *testing.T) {
	first := make([]byte, 6000)
	if _, err := rand.New(rand.NewSource(42)).Read(first); err != nil {
		t.Fatal(err)
	}
	data := append(append([]byte(nil), first...), first...)
	var encoded bytes.Buffer
	w, err := (WriterConfig{DictCap: 8192}).NewWriter(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	config := ReaderConfig{DictCap: 8192}
	r, err := config.NewReader(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("valid stream: decoded %d bytes, error %v", len(got), err)
	}

	setReaderTestDict(t, encoded.Bytes(), HeaderLen, 4096)
	r, err = config.NewReader(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatal("accepted a match beyond the declared block dictionary")
	}
}

func TestReaderSimple(t *testing.T) {
	const file = "fox.xz"
	xz, err := os.Open(file)
	if err != nil {
		t.Fatalf("os.Open(%q) error %s", file, err)
	}
	r, err := NewReader(xz)
	if err != nil {
		t.Fatalf("NewReader error %s", err)
	}
	var buf bytes.Buffer
	if _, err = io.Copy(&buf, r); err != nil {
		t.Fatalf("io.Copy error %s", err)
	}
}

func TestReaderSingleStream(t *testing.T) {
	data, err := ioutil.ReadFile("fox.xz")
	if err != nil {
		t.Fatalf("ReadFile error %s", err)
	}
	xz := bytes.NewReader(data)
	rc := ReaderConfig{SingleStream: true}
	r, err := rc.NewReader(xz)
	if err != nil {
		t.Fatalf("NewReader error %s", err)
	}
	var buf bytes.Buffer
	if _, err = io.Copy(&buf, r); err != nil {
		t.Fatalf("io.Copy error %s", err)
	}
	buf.Reset()
	data = append(data, 0)
	xz = bytes.NewReader(data)
	r, err = rc.NewReader(xz)
	if err != nil {
		t.Fatalf("NewReader error %s", err)
	}
	if _, err = io.Copy(&buf, r); err != errUnexpectedData {
		t.Fatalf("io.Copy returned %v; want %v", err, errUnexpectedData)
	}
}

func TestReaderMultipleStreams(t *testing.T) {
	data, err := ioutil.ReadFile("fox.xz")
	if err != nil {
		t.Fatalf("ReadFile error %s", err)
	}
	m := make([]byte, 0, 4*len(data)+4*4)
	m = append(m, data...)
	m = append(m, data...)
	m = append(m, 0, 0, 0, 0)
	m = append(m, data...)
	m = append(m, 0, 0, 0, 0)
	m = append(m, 0, 0, 0, 0)
	m = append(m, data...)
	m = append(m, 0, 0, 0, 0)
	xz := bytes.NewReader(m)
	r, err := NewReader(xz)
	if err != nil {
		t.Fatalf("NewReader error %s", err)
	}
	var buf bytes.Buffer
	if _, err = io.Copy(&buf, r); err != nil {
		t.Fatalf("io.Copy error %s", err)
	}
}

func TestReaderTruncatedStreams(t *testing.T) {
	for _, payload := range [][]byte{nil, []byte("small payload split into several blocks")} {
		var compressed bytes.Buffer
		w, err := (WriterConfig{DictCap: 4096, BlockSize: 16}).NewWriter(&compressed)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		good := compressed.Bytes()
		for _, later := range []bool{false, true} {
			for end := 0; end <= len(good); end++ {
				if later && end == 0 {
					// No second stream is an ordinary complete first stream.
					continue
				}
				data, want := good[:end], payload
				if later {
					data = append(append([]byte(nil), good...), data...)
					want = bytes.Repeat(payload, 2)
				}
				r, err := (ReaderConfig{DictCap: 4096}).NewReader(bytes.NewReader(data))
				var got []byte
				if err == nil {
					got, err = io.ReadAll(r)
				}
				if end == len(good) {
					if err != nil || !bytes.Equal(got, want) {
						t.Fatalf("payload=%d later=%v: complete stream returned %q, %v", len(payload), later, got, err)
					}
				} else if err == nil {
					t.Errorf("payload=%d later=%v: accepted truncated prefix %d/%d", len(payload), later, end, len(good))
				}
			}
		}
		if len(payload) == 0 {
			continue
		}
		// Both a missing block header and every partial header must report
		// truncation, rather than a successful stream end to io.ReadAll.
		blockHeaderLen := (int(good[HeaderLen]) + 1) * 4
		for end := HeaderLen; end < HeaderLen+blockHeaderLen; end++ {
			r, err := NewReader(bytes.NewReader(good[:end]))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadAll(r); err != io.ErrUnexpectedEOF {
				t.Errorf("block-header prefix %d/%d: got %v, want io.ErrUnexpectedEOF", end-HeaderLen, blockHeaderLen, err)
			}
		}
	}
}

func TestCheckNone(t *testing.T) {
	const file = "fox-check-none.xz"
	xz, err := os.Open(file)
	if err != nil {
		t.Fatalf("os.Open(%q) error %s", file, err)
	}
	r, err := NewReader(xz)
	if err != nil {
		t.Fatalf("NewReader error %s", err)
	}
	var buf bytes.Buffer
	if _, err = io.Copy(&buf, r); err != nil {
		t.Fatalf("io.Copy error %s", err)
	}
}

func BenchmarkReader(b *testing.B) {
	const testFile = "testdata/enwik7"
	data, err := os.ReadFile(testFile)
	if err != nil {
		b.Fatalf("os.ReadFile(%q) error %s", testFile, err)
	}
	buf := new(bytes.Buffer)
	uncompressedLen := int64(len(data))
	b.SetBytes(int64(uncompressedLen))
	b.ReportAllocs()
	buf.Reset()
	w, err := NewWriter(buf)
	if err != nil {
		b.Fatalf("NewWriter(buf) error %s", err)
	}
	if _, err = w.Write(data); err != nil {
		b.Fatalf("w.Write(data) error %s", err)
	}
	if err = w.Close(); err != nil {
		b.Fatalf("w.Write(data)")
	}
	data = make([]byte, buf.Len())
	copy(data, buf.Bytes())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		r, err := NewReader(bytes.NewReader(data))
		if err != nil {
			b.Fatalf("NewReader(data) error %s", err)
		}
		n, err := io.Copy(buf, r)
		if err != nil {
			b.Fatalf("io.Copy(buf, r) error %s", err)
		}
		if n != uncompressedLen {
			b.Fatalf("io.Copy got %d; want %d", n, uncompressedLen)
		}
	}
}
