package amrwb

import (
	"errors"
	"fmt"

	amrenc "github.com/livekit/amrwb-cgo/enc"
)

// ErrClosed is returned when encoding or decoding after Close.
var ErrClosed = errors.New("amrwb: closed")

// Mode specifies the bit rate the codec supports.
type Mode = amrenc.Mode

const (
	Mode6Kb  = amrenc.Mode6Kb  // 6.60kbps
	Mode8Kb  = amrenc.Mode8Kb  // 8.85kbps
	Mode12Kb = amrenc.Mode12Kb // 12.65kbps
	Mode14Kb = amrenc.Mode14Kb // 14.25kbps
	Mode16Kb = amrenc.Mode16Kb // 15.85bps
	Mode18Kb = amrenc.Mode18Kb // 18.25bps
	Mode20Kb = amrenc.Mode20Kb // 19.85kbps
	Mode23Kb = amrenc.Mode23Kb // 23.05kbps
	Mode24Kb = amrenc.Mode24Kb // 23.85kbps

	Fastest = Mode6Kb  // fastest encoding
	Best    = Mode24Kb // best encoding
)

// NewEncoder creates a new Encoder.
// Caller must call Close to avoid resource leak.
func NewEncoder(format Format, mode Mode) *Encoder {
	return &Encoder{
		Encoder: amrenc.New(mode),
		format:  format,
		cmr:     CMRNoRequest,
	}
}

// Encoder for AMR-WB audio codec.
type Encoder struct {
	*amrenc.Encoder
	buf    [FrameSizeMax]byte
	frames [1]Frame
	format Format
	cmr    byte
}

// SetCMR sets the codec mode request sent in RTP payloads: a Mode (0-8) or CMRNoRequest (the default).
func (e *Encoder) SetCMR(cmr byte) error {
	if cmr > byte(Mode24Kb) && cmr != CMRNoRequest {
		return fmt.Errorf("amrwb: invalid CMR %d", cmr)
	}
	e.cmr = cmr
	return nil
}

// EncodeFrame encodes one 20ms PCM frame. Frame.Data is valid until the next call.
// With DTX enabled, the frame may be SID or NO_DATA.
func (e *Encoder) EncodeFrame(src *PCMFrame) (Frame, error) {
	n, err := e.Encoder.Encode(&e.buf, src)
	if errors.Is(err, amrenc.ErrClosed) {
		return Frame{}, ErrClosed
	} else if err != nil {
		return Frame{}, err
	}
	// The C encoder emits a storage frame: header byte (P FT Q P P), then the speech bits.
	if n < 1 || n > len(e.buf) {
		return Frame{}, fmt.Errorf("amrwb: encoder returned %d bytes", n)
	}
	f := Frame{
		Type:    FrameType(e.buf[0]>>3) & 0x0f,
		Quality: e.buf[0]&0x04 != 0,
		Data:    e.buf[1:n],
	}
	if !f.Type.Valid() || len(f.Data) != f.Type.Bytes() {
		return Frame{}, fmt.Errorf("amrwb: encoder returned frame type %d with %d bytes", f.Type, len(f.Data))
	}
	return f, nil
}

// Encode encodes one 20ms PCM frame and appends it to dst as a complete single-frame payload in the encoder's format.
func (e *Encoder) Encode(dst []byte, src *PCMFrame) ([]byte, error) {
	f, err := e.EncodeFrame(src)
	if err != nil {
		return dst, err
	}
	e.frames[0] = f
	p := Packet{CMR: e.cmr, Frames: e.frames[:]}
	return p.Append(dst, e.format)
}
