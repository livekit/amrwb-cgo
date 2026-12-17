// Package amrdec implements AMR-WB decoding. Implementation is based on opencore-amr.
package amrdec

/*
#include "dec_if.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// ErrClosed is returned by Decode after Close.
var ErrClosed = errors.New("amrdec: decoder closed")

// New creates a new Decoder. Caller must call Close to avoid resource leak.
func New() *Decoder {
	return &Decoder{
		p: C.D_IF_init(),
	}
}

// Decoder for AMR-WB audio codec.
type Decoder struct {
	p unsafe.Pointer
}

// Close the decoder and free up resources.
func (d *Decoder) Close() {
	if d.p != nil {
		C.D_IF_exit(d.p)
		d.p = nil
	}
}

// Decode an AMR-WB storage frame (TOC byte |P|FT|Q|P|P| and speech bits) into PCM16 audio.
// The decoder reads only as many bytes as the frame type needs. Q=0 decodes the frame as damaged,
// and noData decodes it as NO_DATA regardless of its type.
func (d *Decoder) Decode(audio *[320]int16, block *[61]byte, noData bool) error {
	if d.p == nil {
		return ErrClosed
	}
	bfi := 0
	if noData {
		bfi = 1
	}
	C.D_IF_decode(d.p, (*C.uchar)(&block[0]), (*C.short)(&audio[0]), C.int(bfi))
	return nil
}
