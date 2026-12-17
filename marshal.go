package amrwb

import "fmt"

// Append marshals p in the given format and appends it to dst.
// It is the inverse of Unmarshal. For Storage, CMR is ignored and an empty packet appends nothing.
// It returns an error wrapping ErrInvalidPacket if a frame type is reserved, a frame's Data length
// does not match its type, the CMR does not fit in 4 bits, or an RTP packet has no frames.
func (p *Packet) Append(dst []byte, format Format) ([]byte, error) {
	if err := p.validate(format); err != nil {
		return dst, err
	}
	switch format {
	case Storage:
		// RFC 4867 #5.3: each frame is a header byte (P FT Q P P) and its octet-aligned speech bits.
		for i := range p.Frames {
			f := &p.Frames[i]
			dst = append(dst, tocByte(f, false))
			dst = appendFrameData(dst, f)
		}
	case RTPOctetAligned:
		// RFC 4867 #4.4: CMR R R R R, then all TOC bytes (F FT Q P P), then each frame's speech bits octet-aligned.
		dst = append(dst, byte(p.CMR)<<4)
		for i := range p.Frames {
			dst = append(dst, tocByte(&p.Frames[i], i < len(p.Frames)-1))
		}
		for i := range p.Frames {
			dst = appendFrameData(dst, &p.Frames[i])
		}
	case RTPBandwidthEfficient:
		// RFC 4867 #4.3: 4-bit CMR, all 6-bit TOC entries (F FT Q), all speech bits back to back, zero padding.
		w := newBitWriter(dst)
		w.write(uint32(p.CMR), 4)
		for i := range p.Frames {
			w.write(uint32(tocByte(&p.Frames[i], i < len(p.Frames)-1)>>2), 6)
		}
		for i := range p.Frames {
			f := &p.Frames[i]
			w.writeBits(f.Data, f.Type.Bits())
		}
		dst = w.bytes()
	}
	return dst, nil
}

func (p *Packet) validate(format Format) error {
	switch format {
	case Storage:
	case RTPBandwidthEfficient, RTPOctetAligned:
		if len(p.Frames) == 0 {
			// The last TOC entry (F=0) is mandatory.
			return fmt.Errorf("%w: no frames", ErrInvalidPacket)
		}
		if p.CMR > CMRNoRequest {
			return fmt.Errorf("%w: CMR %d", ErrInvalidPacket, p.CMR)
		}
	default:
		return fmt.Errorf("%w: unknown format %d", ErrInvalidPacket, format)
	}
	for i := range p.Frames {
		f := &p.Frames[i]
		if !f.Type.Valid() {
			return fmt.Errorf("%w: frame %d: reserved type %d", ErrInvalidPacket, i, f.Type)
		}
		if len(f.Data) != f.Type.Bytes() {
			return fmt.Errorf("%w: frame %d: type %d with %d bytes, want %d", ErrInvalidPacket, i, f.Type, len(f.Data), f.Type.Bytes())
		}
	}
	return nil
}

// tocByte returns the octet-aligned TOC entry: F FT Q P P.
// With F=0 it is also the storage frame header (P FT Q P P).
func tocByte(f *Frame, more bool) byte {
	b := byte(f.Type) << 3
	if more {
		b |= 0x80
	}
	if !f.Damaged {
		b |= 0x04
	}
	return b
}

// appendFrameData appends the frame's speech bits, zeroing the padding bits of the last byte.
func appendFrameData(dst []byte, f *Frame) []byte {
	dst = append(dst, f.Data...)
	if r := f.Type.Bits() % 8; r != 0 {
		dst[len(dst)-1] &^= 0xff >> r
	}
	return dst
}
