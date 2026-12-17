package amrwb

import "errors"

// ErrInvalidPacket is returned when a payload cannot be parsed or a packet cannot be marshaled.
var ErrInvalidPacket = errors.New("amrwb: invalid packet")

// FrameType is the AMR-WB frame type index (FT), as described in RFC 4867 #4.3.2 and 3GPP TS 26.201.
type FrameType byte

const (
	FrameSID        = FrameType(9)  // comfort noise frame
	FrameSpeechLost = FrameType(14) // speech lost, no data
	FrameNoData     = FrameType(15) // no data (nothing transmitted)
)

// CMRNoRequest is the CMR value meaning no codec mode request.
// CMR values are frame type indices: a speech mode (0-8), or NO_DATA for no request.
const CMRNoRequest = FrameNoData

// frameBits is the number of speech bits for each frame type, excluding TOC.
// Reserved types (10-13) are zero; use FrameType.Valid to tell them apart from 14 and 15.
var frameBits = [16]uint16{
	132, // 0: 6.60k
	177, // 1: 8.85k
	253, // 2: 12.65k
	285, // 3: 14.25k
	317, // 4: 15.85k
	365, // 5: 18.25k
	397, // 6: 19.85k
	461, // 7: 23.05k
	477, // 8: 23.85k
	40,  // 9: SID
}

// Valid reports whether the frame type is defined (not reserved).
func (t FrameType) Valid() bool {
	return t <= FrameSID || t == FrameSpeechLost || t == FrameNoData
}

// IsSpeech reports whether the frame type is one of the speech modes (0-8).
func (t FrameType) IsSpeech() bool {
	return t < FrameSID
}

// Bits returns the number of speech bits in a frame of this type, excluding TOC.
func (t FrameType) Bits() int {
	if t >= 16 {
		return 0
	}
	return int(frameBits[t])
}

// Bytes returns the number of bytes speech bits occupy when octet-aligned, excluding TOC.
func (t FrameType) Bytes() int {
	return (t.Bits() + 7) / 8
}

// Frame is a single AMR-WB frame (20ms) with its TOC information.
type Frame struct {
	Type FrameType
	// Damaged is the inverse of the Q bit. A damaged frame is concealed by the decoder.
	// The zero value is a good frame.
	Damaged bool
	// Data holds Type.Bits() speech bits, MSB first, in Type.Bytes() bytes. Unused trailing bits are zero.
	Data []byte
}

// Packet is a parsed AMR-WB payload: an optional codec mode request and frames in time order (oldest first).
// For the Storage format, CMR is ignored and set to CMRNoRequest.
type Packet struct {
	CMR    FrameType
	Frames []Frame
}

// bitReader reads MSB-first bit fields.
type bitReader struct {
	b   []byte
	pos int // in bits
}

// remaining returns the number of unread bits.
func (r *bitReader) remaining() int {
	return len(r.b)*8 - r.pos
}

// read returns the next n bits (n <= 32), or false if there are not enough bits left.
func (r *bitReader) read(n int) (uint32, bool) {
	if n < 0 || n > 32 || n > r.remaining() {
		return 0, false
	}
	var v uint32
	for i := 0; i < n; i++ {
		bit := (r.b[r.pos/8] >> (7 - r.pos%8)) & 1
		v = v<<1 | uint32(bit)
		r.pos++
	}
	return v, true
}

// readBits reads n bits into dst, MSB first, zeroing unused trailing bits of the last byte.
// dst must hold at least (n+7)/8 bytes. It returns false if there are not enough bits left.
func (r *bitReader) readBits(dst []byte, n int) bool {
	if n < 0 || n > r.remaining() || len(dst) < (n+7)/8 {
		return false
	}
	if r.pos%8 == 0 {
		copy(dst, r.b[r.pos/8:r.pos/8+(n+7)/8])
		r.pos += n
	} else {
		for i := 0; i*8 < n; i++ {
			k := min(8, n-i*8)
			v, _ := r.read(k)
			dst[i] = byte(v << (8 - k))
		}
	}
	if n%8 != 0 {
		dst[n/8] &= ^byte(0xff >> (n % 8))
	}
	return true
}

// bitWriter appends MSB-first bit fields to a byte slice.
type bitWriter struct {
	b   []byte
	pos int // total bits in b; the writer starts byte-aligned at the end of the initial slice
}

func newBitWriter(dst []byte) bitWriter {
	return bitWriter{b: dst, pos: len(dst) * 8}
}

// write appends the low n bits of v (n <= 32).
func (w *bitWriter) write(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		if w.pos%8 == 0 {
			w.b = append(w.b, 0)
		}
		if (v>>i)&1 != 0 {
			w.b[w.pos/8] |= 1 << (7 - w.pos%8)
		}
		w.pos++
	}
}

// writeBits appends the first n bits of src, MSB first.
func (w *bitWriter) writeBits(src []byte, n int) {
	if w.pos%8 == 0 {
		w.b = append(w.b, src[:(n+7)/8]...)
		w.pos += n
		if n%8 != 0 {
			w.b[len(w.b)-1] &= ^byte(0xff >> (n % 8))
		}
		return
	}
	for i := 0; i*8 < n; i++ {
		k := min(8, n-i*8)
		w.write(uint32(src[i]>>(8-k)), k)
	}
}

// bytes returns the written data, zero-padded to a whole byte.
func (w *bitWriter) bytes() []byte {
	return w.b
}
