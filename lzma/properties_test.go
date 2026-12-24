// Copyright 2014-2022 Ulrich Kunitz. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lzma

import (
	"strings"
	"testing"
)

// TestPropertiesVerifyLCLPSum locks in the lc+lp <= 4 constraint from the
// LZMA specification (liblzma enforces the same bound via LZMA_LCLP_MAX in
// src/liblzma/lzma/lzma_common.h). This check is also required by the
// read path: unmarshalBinary now calls verify() after PropertiesForCode so
// that a header byte like LC=5,LP=4 (which is still within the per-field
// maxLC/maxLP ranges) is rejected before the oversized 0x300<<(lc+lp)
// probability table is allocated by literalcodec.go.
func TestPropertiesVerifyLCLPSum(t *testing.T) {
	tests := []struct {
		name    string
		p       Properties
		wantErr bool
	}{
		{"default (lc=3 lp=0)", Properties{LC: 3, LP: 0, PB: 2}, false},
		{"boundary lc=4 lp=0", Properties{LC: 4, LP: 0, PB: 2}, false},
		{"boundary lc=0 lp=4", Properties{LC: 0, LP: 4, PB: 2}, false},
		{"boundary lc=2 lp=2", Properties{LC: 2, LP: 2, PB: 2}, false},
		{"over lc=5 lp=0", Properties{LC: 5, LP: 0, PB: 2}, true},
		{"over lc=4 lp=1", Properties{LC: 4, LP: 1, PB: 2}, true},
		{"over lc=4 lp=3", Properties{LC: 4, LP: 3, PB: 3}, true},
		{"over lc=8 lp=4", Properties{LC: 8, LP: 4, PB: 2}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.p.verify()
			if (err != nil) != tt.wantErr {
				t.Fatalf("verify() = %v, wantErr=%v", err, tt.wantErr)
			}
			if tt.wantErr && err != nil && tt.p.LC+tt.p.LP > 4 &&
				!strings.Contains(err.Error(), "lc+lp") &&
				!strings.Contains(err.Error(), "out of range") {
				t.Fatalf("error %q should mention lc+lp or out of range", err)
			}
		})
	}
}

// TestHeaderRejectsLCLPSumOnRead locks in that unmarshalBinary refuses a
// header byte whose encoded (lc, lp) pair violates lc+lp<=4, which the
// decode path previously accepted (PropertiesForCode only rejected bytes
// above maxPropertyCode).
func TestHeaderRejectsLCLPSumOnRead(t *testing.T) {
	// Properties{LC:4, LP:1, PB:0} encodes to (0*5+1)*9+4 = 13.
	// Within maxPropertyCode, individually in range, but lc+lp=5.
	badByte := byte((0*5+1)*9 + 4)
	data := make([]byte, HeaderLen)
	data[0] = badByte
	// dictSize = 8 MiB (little-endian uint32)
	data[1] = 0x00
	data[2] = 0x00
	data[3] = 0x80
	data[4] = 0x00
	// size: noHeaderSize sentinel (uint64 all 0xff)
	for i := 5; i < HeaderLen; i++ {
		data[i] = 0xff
	}
	var h Header
	err := h.unmarshalBinary(data)
	if err == nil {
		t.Fatalf("unmarshalBinary accepted lc+lp=5; want error")
	}
	if !strings.Contains(err.Error(), "lc+lp") {
		t.Fatalf("error %q should mention lc+lp", err)
	}
}
