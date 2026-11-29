// Copyright 2014-2022 Ulrich Kunitz. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lzma

import (
	"bytes"
	"testing"
)

func TestNewDecoderDict(t *testing.T) {
	if _, err := newDecoderDict(0); err == nil {
		t.Fatalf("no error for zero dictionary capacity")
	}
	if _, err := newDecoderDict(8); err != nil {
		t.Fatalf("error %s", err)
	}
}

func TestDecoderDictMatchAcrossGrowth(t *testing.T) {
	d, err := newDecoderDict(16384)
	if err != nil {
		t.Fatal(err)
	}
	initial := bytes.Repeat([]byte("ab"), 2048)
	if _, err := d.Write(initial); err != nil {
		t.Fatal(err)
	}
	read := make([]byte, len(initial))
	if n, err := d.Read(read); n != len(read) || err != nil {
		t.Fatalf("Read returned %d, %v", n, err)
	}
	if err := d.writeMatch(2, maxMatchLen); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, maxMatchLen)
	if n, err := d.Read(got); n != len(got) || err != nil {
		t.Fatalf("Read match returned %d, %v", n, err)
	}
	want := bytes.Repeat([]byte("ab"), (maxMatchLen+1)/2)[:maxMatchLen]
	if !bytes.Equal(got, want) {
		t.Fatal("match differs after buffer growth")
	}
	if got := d.byteAt(4096); got != 'b' {
		t.Fatalf("byteAt(4096) = %q; want 'b'", got)
	}
}
