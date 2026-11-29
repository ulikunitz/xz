// Copyright 2026 Ulrich Kunitz. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lzma

import (
	"errors"
	"io"
	"os"
	"testing"
)

func TestReader2BadLcLpFile(t *testing.T) {
	f, err := os.Open("../testdata/bad_lc_lp.lzma2")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	r, err := NewReader2(f)
	if err != nil {
		t.Fatalf("NewReader2: %s", err)
	}
	_, err = io.ReadAll(r)
	if !errors.Is(err, errInvalidLCLP) {
		t.Fatalf("ReadAll error %v; want LC(4) + LP(1) violation", err)
	}
}
