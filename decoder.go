package amrwb

import (
	"errors"
	"fmt"
	"slices"

	amrdec "github.com/livekit/amrwb-cgo/dec"
)

// ErrInvalidBlock is returned by Decode for malformed input.
//
// Deprecated: it is the same error as ErrInvalidPacket; use errors.Is.
var ErrInvalidBlock = ErrInvalidPacket

// NewDecoder creates a new Decoder.
// Caller must call Close to avoid resource leak.
func NewDecoder(format Format) *Decoder {
	return &Decoder{
		dec:    amrdec.New(),
		format: format,
	}
}

// Decoder for AMR-WB audio codec.
type Decoder struct {
	dec    *amrdec.Decoder
	buf    [FrameSizeMax]byte
	pkt    Packet
	format Format
}

// Close the decoder and free its resources. It is safe to call Close more than once.
func (d *Decoder) Close() {
	d.dec.Close()
}

// DecodeFrame decodes one frame into dst.
// A damaged frame is concealed, and SPEECH_LOST and NO_DATA frames still produce a full PCM frame,
// so the output keeps timing.
// Format does not apply: DecodeFrame takes a parsed frame.
func (d *Decoder) DecodeFrame(dst *PCMFrame, f *Frame) error {
	if !f.Type.Valid() || len(f.Data) != f.Type.Bytes() {
		return fmt.Errorf("%w: frame type %d with %d bytes", ErrInvalidPacket, f.Type, len(f.Data))
	}
	// The C decoder takes a storage frame: |P|FT|Q|P|P| followed by the data.
	d.buf[0] = byte(f.Type) << 3
	if !f.Damaged {
		d.buf[0] |= 0x4
	}
	copy(d.buf[1:], f.Data)
	err := d.dec.Decode(dst, &d.buf, false)
	if errors.Is(err, amrdec.ErrClosed) {
		return ErrClosed
	}
	return err
}

// DecodeMissing produces one PCM frame for 20ms with no frame received, such as a gap between
// SID updates during DTX. The decoder fills it with comfort noise or conceals it, as it would a NO_DATA frame.
func (d *Decoder) DecodeMissing(dst *PCMFrame) error {
	return d.DecodeFrame(dst, &Frame{Type: FrameNoData})
}

// DecodePacket parses a whole payload in the decoder's format and appends PCMFrameSize samples per frame to dst.
// A malformed payload is rejected as a whole, before anything is decoded.
func (d *Decoder) DecodePacket(dst []int16, src []byte) ([]int16, error) {
	if err := d.pkt.Unmarshal(d.format, src); err != nil {
		return dst, err
	}
	for i := range d.pkt.Frames {
		n := len(dst)
		dst = slices.Grow(dst, PCMFrameSize)[:n+PCMFrameSize]
		if err := d.DecodeFrame((*PCMFrame)(dst[n:]), &d.pkt.Frames[i]); err != nil {
			return dst[:n], err
		}
	}
	return dst, nil
}

// Decode decodes one frame into dst and returns the number of bytes of src it consumed.
//
// For Storage, it decodes the first storage frame of src, so src may hold several frames.
// For RTP, src must be a whole single-frame payload, and Decode consumes all of it.
// RTP frames are not contiguous in a multi-frame payload, so such a payload is rejected; use DecodePacket.
//
// Deprecated: use DecodePacket or DecodeFrame.
func (d *Decoder) Decode(dst *PCMFrame, src []byte) (int, error) {
	n := len(src)
	if d.format == Storage {
		if n = BlockSize(src); n <= 0 {
			// Let Unmarshal tell why.
			n = len(src)
		}
	}
	if err := d.pkt.Unmarshal(d.format, src[:n]); err != nil {
		return 0, err
	}
	if len(d.pkt.Frames) != 1 {
		return 0, fmt.Errorf("%w: %d frames in payload, Decode supports one; use DecodePacket", ErrInvalidPacket, len(d.pkt.Frames))
	}
	if err := d.DecodeFrame(dst, &d.pkt.Frames[0]); err != nil {
		return 0, err
	}
	return n, nil
}
