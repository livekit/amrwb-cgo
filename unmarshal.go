package amrwb

import "fmt"

// Unmarshal parses a whole payload in the given format into p, reusing p's slices across calls.
// Frame.Data of p's frames is overwritten, so it must not alias memory the caller still needs.
//
// Malformed input returns an error wrapping ErrInvalidPacket, and p's contents are then unspecified:
//   - a reserved frame type (10-13): RFC 4867 #4.3.2 says to discard the whole packet;
//   - truncation, including a ToC whose F bit never ends it;
//   - for RTP, data after the last frame beyond octet padding: RFC 4867 #4.5.1 says to discard
//     a packet whose length doesn't match the one computed from its header;
//   - an empty payload.
//
// Padding, P and R bits are ignored. A CMR that is neither a mode (0-8) nor NO_DATA is ignored
// (RFC 4867 #4.3.1) and reported as CMRNoRequest. Storage has no CMR, so it is always CMRNoRequest.
func (p *Packet) Unmarshal(format Format, b []byte) error {
	p.CMR = CMRNoRequest
	p.Frames = p.Frames[:0]
	if len(b) == 0 {
		return fmt.Errorf("%w: empty payload", ErrInvalidPacket)
	}
	switch format {
	case Storage:
		return p.unmarshalStorage(b)
	case RTPBandwidthEfficient:
		return p.unmarshalRTP(b, false)
	case RTPOctetAligned:
		return p.unmarshalRTP(b, true)
	}
	return fmt.Errorf("%w: unknown format %d", ErrInvalidPacket, format)
}

// unmarshalStorage parses storage frames (RFC 4867 #5.3): each is a ToC byte |P|FT|Q|P|P| followed by its data.
func (p *Packet) unmarshalStorage(b []byte) error {
	r := bitReader{b: b}
	for r.remaining() > 0 {
		toc, _ := r.read(8)
		f, err := p.appendFrame(FrameType(toc>>3&0xf), toc&0x4 == 0)
		if err != nil {
			return err
		}
		if !r.readBits(f.Data, f.Type.Bits()) {
			return fmt.Errorf("%w: truncated frame %d", ErrInvalidPacket, len(p.Frames)-1)
		}
		r.pos = (r.pos + 7) &^ 7
	}
	return nil
}

// unmarshalRTP parses an RTP payload (RFC 4867 #4.3 and #4.4): CMR, all ToC entries, then all speech data.
// The octet-aligned format is the same with CMR and each ToC entry padded to 8 bits, and each frame's data
// padded to a whole octet.
func (p *Packet) unmarshalRTP(b []byte, octet bool) error {
	cmrBits, tocBits := 4, 6
	if octet {
		cmrBits, tocBits = 8, 8
	}
	r := bitReader{b: b}
	cmr, _ := r.read(cmrBits)
	if t := FrameType(cmr >> (cmrBits - 4)); t.IsSpeech() || t == FrameNoData {
		p.CMR = t
	}
	for more := true; more; {
		toc, ok := r.read(tocBits)
		if !ok {
			return fmt.Errorf("%w: truncated ToC", ErrInvalidPacket)
		}
		toc >>= tocBits - 6 // |F|FT|Q|
		more = toc&0x20 != 0
		if _, err := p.appendFrame(FrameType(toc>>1&0xf), toc&1 == 0); err != nil {
			return err
		}
	}
	for i := range p.Frames {
		f := &p.Frames[i]
		if !r.readBits(f.Data, f.Type.Bits()) {
			return fmt.Errorf("%w: truncated frame %d", ErrInvalidPacket, i)
		}
		if octet {
			r.pos = (r.pos + 7) &^ 7
		}
	}
	if r.remaining() >= 8 {
		return fmt.Errorf("%w: %d trailing bytes", ErrInvalidPacket, r.remaining()/8)
	}
	return nil
}

// appendFrame appends a frame of type t to p, with Data sized for t and backed by the slot's previous Data if it fits.
func (p *Packet) appendFrame(t FrameType, damaged bool) (*Frame, error) {
	if !t.Valid() {
		return nil, fmt.Errorf("%w: reserved frame type %d", ErrInvalidPacket, t)
	}
	n := len(p.Frames)
	if n < cap(p.Frames) {
		p.Frames = p.Frames[:n+1]
	} else {
		p.Frames = append(p.Frames, Frame{})
	}
	f := &p.Frames[n]
	data := f.Data
	if cap(data) < t.Bytes() {
		data = make([]byte, t.Bytes())
	}
	*f = Frame{Type: t, Damaged: damaged, Data: data[:t.Bytes()]}
	return f, nil
}
