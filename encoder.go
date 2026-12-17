package amrwb

import (
	"errors"
	"fmt"

	amrenc "github.com/livekit/amrwb-cgo/enc"
)

var (
	// ErrClosed is returned when encoding or decoding after Close.
	ErrClosed = errors.New("amrwb: closed")
	// ErrInvalidMode is returned for a mode or CMR outside the allowed values.
	ErrInvalidMode = errors.New("amrwb: invalid mode")
)

// Mode specifies the bit rate the codec supports.
type Mode = amrenc.Mode

const (
	Mode6Kb  = amrenc.Mode6Kb  // 6.60kbps
	Mode8Kb  = amrenc.Mode8Kb  // 8.85kbps
	Mode12Kb = amrenc.Mode12Kb // 12.65kbps
	Mode14Kb = amrenc.Mode14Kb // 14.25kbps
	Mode16Kb = amrenc.Mode16Kb // 15.85kbps
	Mode18Kb = amrenc.Mode18Kb // 18.25kbps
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
		enc:    amrenc.New(mode),
		format: format,
		cmr:    CMRNoRequest,
	}
}

// Encoder for AMR-WB audio codec.
type Encoder struct {
	enc    *amrenc.Encoder
	buf    [FrameSizeMax]byte
	frames [1]Frame
	format Format
	cmr    FrameType
}

// Close the encoder and free its resources. It is safe to call Close more than once.
func (e *Encoder) Close() {
	e.enc.Close()
}

// SetMode sets the encoding mode for the next frames.
func (e *Encoder) SetMode(mode Mode) error {
	if mode > Mode24Kb {
		return fmt.Errorf("%w: %d", ErrInvalidMode, mode)
	}
	e.enc.SetMode(mode)
	return nil
}

// SetDTX enables or disables discontinuous transmission. With DTX, silence is encoded as SID and NO_DATA frames.
func (e *Encoder) SetDTX(enabled bool) {
	e.enc.SetDTX(enabled)
}

// SetCMR sets the codec mode request sent in RTP payloads: a speech mode (0-8), or CMRNoRequest (the default).
func (e *Encoder) SetCMR(cmr FrameType) error {
	if !cmr.IsSpeech() && cmr != CMRNoRequest {
		return fmt.Errorf("%w: CMR %d", ErrInvalidMode, cmr)
	}
	e.cmr = cmr
	return nil
}

// EncodeFrame encodes one 20ms PCM frame into dst. dst.Data is reused if it has the capacity, so the caller owns it.
// With DTX enabled, the frame may be SID or NO_DATA.
// Format does not apply: EncodeFrame produces a frame, not a payload.
func (e *Encoder) EncodeFrame(dst *Frame, src *PCMFrame) error {
	n, err := e.enc.Encode(&e.buf, src)
	if errors.Is(err, amrenc.ErrClosed) {
		return ErrClosed
	} else if err != nil {
		return err
	}
	// The C encoder emits a storage frame: header byte (P FT Q P P), then the speech bits.
	if n < 1 || n > len(e.buf) {
		return fmt.Errorf("amrwb: encoder returned %d bytes", n)
	}
	t := FrameType(e.buf[0]>>3) & 0x0f
	if !t.Valid() || n-1 != t.Bytes() {
		return fmt.Errorf("amrwb: encoder returned frame type %d with %d bytes", t, n-1)
	}
	dst.Type = t
	dst.Damaged = e.buf[0]&0x04 == 0
	dst.Data = append(dst.Data[:0], e.buf[1:n]...)
	return nil
}

// Encode encodes one 20ms PCM frame and appends it to dst as a complete single-frame payload in the encoder's format.
func (e *Encoder) Encode(dst []byte, src *PCMFrame) ([]byte, error) {
	if err := e.EncodeFrame(&e.frames[0], src); err != nil {
		return dst, err
	}
	p := Packet{CMR: e.cmr, Frames: e.frames[:]}
	return p.Append(dst, e.format)
}
