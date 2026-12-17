package amrwb

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

const toneHz = 1000

// testSignal returns a 1 kHz tone, followed by low-level noise when silence > 0.
func testSignal(tone, silence int) []PCMFrame {
	rng := rand.New(rand.NewPCG(1, 2))
	out := make([]PCMFrame, tone+silence)
	for i := range out {
		for j := range out[i] {
			n := i*PCMFrameSize + j
			if i < tone {
				out[i][j] = int16(8000 * math.Sin(2*math.Pi*toneHz*float64(n)/16000))
			} else {
				out[i][j] = int16(rng.NormFloat64() * 20)
			}
		}
	}
	return out
}

func energy(x []int16) float64 {
	var e float64
	for _, v := range x {
		e += float64(v) * float64(v)
	}
	return e
}

// toneShare returns the fraction of the signal's energy at freq.
func toneShare(x []int16, freq float64) float64 {
	var re, im float64
	for i, v := range x {
		ph := 2 * math.Pi * freq * float64(i) / 16000
		re += float64(v) * math.Cos(ph)
		im += float64(v) * math.Sin(ph)
	}
	return (re*re + im*im) * 2 / float64(len(x)) / max(energy(x), 1)
}

// payloadSize is the size of a single-frame payload, from RFC 4867.
func payloadSize(format Format, ft FrameType) int {
	switch format {
	case RTPBandwidthEfficient:
		return (4 + 6 + ft.Bits() + 7) / 8
	case RTPOctetAligned:
		return 2 + ft.Bytes()
	}
	return 1 + ft.Bytes()
}

func TestEncodeDecode(t *testing.T) {
	const tone, silence = 50, 80
	for _, format := range allFormats {
		for mode := Mode6Kb; mode <= Mode24Kb; mode++ {
			for _, dtx := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/mode=%d/dtx=%v", formatNames[format], mode, dtx), func(t *testing.T) {
					testEncodeDecode(t, format, mode, dtx, testSignal(tone, silence), tone)
				})
			}
		}
	}
}

func testEncodeDecode(t *testing.T, format Format, mode Mode, dtx bool, in []PCMFrame, tone int) {
	enc := NewEncoder(format, mode)
	defer enc.Close()
	enc.SetDTX(dtx)
	// A second encoder in lockstep checks that EncodeFrame and Encode agree.
	encFrame := NewEncoder(format, mode)
	defer encFrame.Close()
	encFrame.SetDTX(dtx)
	dec := NewDecoder(format)
	defer dec.Close()

	var (
		out   []int16
		types []FrameType
		p     Packet
	)
	for i := range in {
		payload, err := enc.Encode(nil, &in[i])
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if err := p.Unmarshal(format, payload); err != nil {
			t.Fatalf("frame %d: %v (%x)", i, err, payload)
		}
		if len(p.Frames) != 1 || p.CMR != CMRNoRequest || p.Frames[0].Damaged {
			t.Fatalf("frame %d: %s", i, describe(&p))
		}
		ft := p.Frames[0].Type
		types = append(types, ft)
		if len(payload) != payloadSize(format, ft) {
			t.Fatalf("frame %d: FT=%d size %d, want %d", i, ft, len(payload), payloadSize(format, ft))
		}
		var f Frame
		if err := encFrame.EncodeFrame(&f, &in[i]); err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if want, err := (&Packet{CMR: CMRNoRequest, Frames: []Frame{f}}).Append(nil, format); err != nil || !slices.Equal(want, payload) {
			t.Fatalf("frame %d: EncodeFrame %x (%v) != Encode %x", i, want, err, payload)
		}
		n := len(out)
		if out, err = dec.DecodePacket(out, payload); err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if len(out)-n != PCMFrameSize {
			t.Fatalf("frame %d: %d samples", i, len(out)-n)
		}
	}

	speech := 0
	for i, ft := range types[:tone] {
		switch {
		case ft == FrameType(mode):
			speech++
		case !dtx || (ft != FrameSID && ft != FrameNoData):
			t.Fatalf("tone frame %d: FT=%d", i, ft)
		}
	}
	if speech < tone*9/10 {
		t.Errorf("only %d of %d tone frames are speech: %x", speech, tone, types)
	}
	if dtx {
		// After the VAD hangover, silence is SID updates and NO_DATA.
		tail := types[len(types)-20:]
		for _, ft := range tail {
			if ft != FrameSID && ft != FrameNoData {
				t.Fatalf("silence not in DTX: %x", types)
			}
		}
		if !slices.Contains(tail, FrameSID) || !slices.Contains(tail, FrameNoData) {
			t.Fatalf("silence lacks SID or NO_DATA: %x", types)
		}
	} else if speech != len(types[:tone]) || slices.ContainsFunc(types, func(ft FrameType) bool { return ft != FrameType(mode) }) {
		t.Fatalf("frame types without DTX: %x", types)
	}

	// Skip warm-up; the codec delay is well under 10 frames.
	var src []int16
	for _, f := range in[10:tone] {
		src = append(src, f[:]...)
	}
	got := out[10*PCMFrameSize : tone*PCMFrameSize]
	if r := energy(got) / energy(src); r < 0.25 || r > 4 {
		t.Errorf("tone energy ratio %.2f", r)
	}
	if s := toneShare(got, toneHz); s < 0.7 {
		t.Errorf("only %.2f of output energy at %d Hz", s, toneHz)
	}
	if len(in) > tone {
		tail := out[len(out)-20*PCMFrameSize:]
		if rms := math.Sqrt(energy(tail) / float64(len(tail))); rms > 200 {
			t.Errorf("silence decodes to rms %.0f", rms)
		}
	}
}

func TestEncoderCMR(t *testing.T) {
	var pcm PCMFrame
	for _, format := range []Format{RTPBandwidthEfficient, RTPOctetAligned} {
		for _, cmr := range []FrameType{0, 3, 8, CMRNoRequest} {
			t.Run(fmt.Sprintf("%s/CMR=%d", formatNames[format], cmr), func(t *testing.T) {
				e := NewEncoder(format, Mode12Kb)
				defer e.Close()
				if err := e.SetCMR(cmr); err != nil {
					t.Fatal(err)
				}
				payload, err := e.Encode(nil, &pcm)
				if err != nil {
					t.Fatal(err)
				}
				var p Packet
				if err := p.Unmarshal(format, payload); err != nil {
					t.Fatal(err)
				}
				if p.CMR != cmr {
					t.Fatalf("CMR=%d", p.CMR)
				}
			})
		}
	}
}

func TestEncodeAppends(t *testing.T) {
	var pcm PCMFrame
	for _, format := range allFormats {
		e := NewEncoder(format, Mode6Kb)
		dst := []byte{1, 2, 3}
		out, err := e.Encode(dst, &pcm)
		e.Close()
		if err != nil || len(out) != 3+payloadSize(format, 0) || !slices.Equal(out[:3], []byte{1, 2, 3}) {
			t.Fatalf("%s: %v %x", formatNames[format], err, out)
		}
	}
}

func TestDecodeFrame(t *testing.T) {
	speech := []Frame{}
	for mode, s := range storageFrames {
		b := unhex(s)
		speech = append(speech, Frame{Type: FrameType(mode), Data: b[1:]})
	}
	valid := []struct {
		name string
		f    Frame
	}{
		{"damaged speech", Frame{Type: 8, Damaged: true, Data: speech[8].Data}},
		{"speech lost", Frame{Type: FrameSpeechLost}},
		{"no data", Frame{Type: FrameNoData}},
		{"sid", fr(FrameSID, true, 1)},
		{"damaged sid", fr(FrameSID, false, 1)},
	}
	d := NewDecoder(Storage)
	defer d.Close()
	var pcm PCMFrame
	for _, f := range speech {
		if err := d.DecodeFrame(&pcm, &f); err != nil {
			t.Fatalf("FT=%d: %v", f.Type, err)
		}
	}
	for _, c := range valid {
		if err := d.DecodeFrame(&pcm, &c.f); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// Frames the caller built wrongly: must be refused, never read out of bounds.
	invalid := []struct {
		name string
		f    Frame
	}{
		{"reserved type", Frame{Type: 12, Data: make([]byte, 60)}},
		{"type 16", Frame{Type: 16}},
		{"short data", Frame{Type: 8, Data: speech[8].Data[:5]}},
		{"long data", Frame{Type: 0, Data: make([]byte, 100)}},
	}
	for _, c := range invalid {
		if err := d.DecodeFrame(&pcm, &c.f); err == nil {
			t.Errorf("%s: no error", c.name)
		}
	}
}

func TestDecodePacketInvalid(t *testing.T) {
	// Invalid payloads return an error and don't append partial output.
	for _, format := range allFormats {
		d := NewDecoder(format)
		dst := []int16{7}
		out, err := d.DecodePacket(dst, []byte{0x54, 0x00})
		d.Close()
		if !errors.Is(err, ErrInvalidPacket) {
			t.Errorf("%s: err=%v", formatNames[format], err)
		}
		if len(out) != 1 {
			t.Errorf("%s: %d samples on error", formatNames[format], len(out))
		}
	}
}

func TestClosed(t *testing.T) {
	var pcm PCMFrame
	for _, format := range allFormats {
		t.Run(formatNames[format], func(t *testing.T) {
			e := NewEncoder(format, Mode24Kb)
			e.Close()
			e.Close()
			if _, err := e.Encode(nil, &pcm); !errors.Is(err, ErrClosed) {
				t.Errorf("Encode: %v", err)
			}
			if err := e.EncodeFrame(&Frame{}, &pcm); !errors.Is(err, ErrClosed) {
				t.Errorf("EncodeFrame: %v", err)
			}

			valid := refPack(format, &Packet{CMR: CMRNoRequest, Frames: []Frame{fr(2, true, 1)}})
			d := NewDecoder(format)
			d.Close()
			d.Close()
			if _, err := d.Decode(&pcm, valid); !errors.Is(err, ErrClosed) {
				t.Errorf("Decode: %v", err)
			}
			if _, err := d.DecodePacket(nil, valid); !errors.Is(err, ErrClosed) {
				t.Errorf("DecodePacket: %v", err)
			}
			if err := d.DecodeFrame(&pcm, &Frame{Type: FrameNoData}); !errors.Is(err, ErrClosed) {
				t.Errorf("DecodeFrame: %v", err)
			}
			if err := d.DecodeMissing(&pcm); !errors.Is(err, ErrClosed) {
				t.Errorf("DecodeMissing: %v", err)
			}
		})
	}
}

func TestEncoderInvalidMode(t *testing.T) {
	e := NewEncoder(RTPBandwidthEfficient, Mode24Kb)
	defer e.Close()
	if err := e.SetMode(Mode(9)); !errors.Is(err, ErrInvalidMode) {
		t.Errorf("SetMode(9): %v", err)
	}
	for _, cmr := range []FrameType{FrameSID, 10, 14, 16} {
		if err := e.SetCMR(cmr); !errors.Is(err, ErrInvalidMode) {
			t.Errorf("SetCMR(%d): %v", cmr, err)
		}
	}
	// A rejected mode leaves the previous one in effect.
	var pcm PCMFrame
	var f Frame
	if err := e.EncodeFrame(&f, &pcm); err != nil || f.Type != FrameType(Mode24Kb) {
		t.Fatalf("FT=%d err=%v", f.Type, err)
	}
}

// TestEncodeFrameOwnership checks that a frame's Data belongs to the caller: later encodes don't change it.
func TestEncodeFrameOwnership(t *testing.T) {
	e := NewEncoder(Storage, Mode24Kb)
	defer e.Close()
	var in PCMFrame
	for i := range in {
		in[i] = int16(8000 * math.Sin(2*math.Pi*1000*float64(i)/16000))
	}
	var a, b Frame
	if err := e.EncodeFrame(&a, &in); err != nil {
		t.Fatal(err)
	}
	saved := slices.Clone(a.Data)
	for range 3 {
		if err := e.EncodeFrame(&b, &in); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(a.Data, saved) {
		t.Fatal("first frame's Data changed by later encodes")
	}
	// Reusing a frame reuses its Data.
	prev := &b.Data[0]
	if err := e.EncodeFrame(&b, &in); err != nil || &b.Data[0] != prev {
		t.Fatalf("Data not reused (err=%v)", err)
	}
}

// TestDecodeMissing checks that DecodeMissing decodes like a NO_DATA frame, e.g. in a DTX gap.
func TestDecodeMissing(t *testing.T) {
	e := NewEncoder(Storage, Mode12Kb)
	defer e.Close()
	e.SetDTX(true)
	d1, d2 := NewDecoder(Storage), NewDecoder(Storage)
	defer d1.Close()
	defer d2.Close()
	var silence PCMFrame
	for i := range silence {
		silence[i] = int16(i%7 - 3)
	}
	var f Frame
	missing := 0
	for range 80 {
		if err := e.EncodeFrame(&f, &silence); err != nil {
			t.Fatal(err)
		}
		var a, b PCMFrame
		if f.Type == FrameNoData {
			missing++
			if err := d1.DecodeMissing(&a); err != nil {
				t.Fatal(err)
			}
		} else if err := d1.DecodeFrame(&a, &f); err != nil {
			t.Fatal(err)
		}
		if err := d2.DecodeFrame(&b, &f); err != nil {
			t.Fatal(err)
		}
		if a != b {
			t.Fatalf("FT=%d: DecodeMissing differs from decoding the NO_DATA frame", f.Type)
		}
	}
	if missing == 0 {
		t.Fatal("DTX produced no NO_DATA frames")
	}
	t.Logf("%d NO_DATA frames", missing)
}

// legacyDecode is the media-sdk amrwb.Decoder.WriteSample loop.
func legacyDecode(t *testing.T, d *Decoder, in []byte) ([]int16, error) {
	t.Helper()
	var (
		out   []int16
		frame PCMFrame
	)
	for len(in) > 0 {
		n, err := d.Decode(&frame, in)
		if err != nil {
			return out, err
		}
		if n <= 0 || n > len(in) {
			t.Fatalf("Decode consumed %d of %d bytes", n, len(in))
		}
		in = in[n:]
		out = append(out, frame[:]...)
	}
	return out, nil
}

func TestLegacyDecode(t *testing.T) {
	cases := []struct {
		name   string
		format Format
		in     []byte
		frames int // 0: invalid
	}{
		{"be mode 2", RTPBandwidthEfficient, unhex(frameMode2RTP), 1},
		{"be no data", RTPBandwidthEfficient, unhex("f7c0"), 1},
		{"be 1 byte", RTPBandwidthEfficient, unhex("f4"), 0},
		{"be truncated", RTPBandwidthEfficient, unhex("f44000"), 0},
		{"be more frames", RTPBandwidthEfficient, unhex("fc4000"), 0},
		{"be aggregated excess", RTPBandwidthEfficient, append([]byte{0xfc}, make([]byte, 121)...), 0},
		{"oa no data", RTPOctetAligned, unhex("f07c"), 1},
		{"oa cmr only", RTPOctetAligned, unhex("f0"), 0},
		{"storage no data", Storage, unhex("7c"), 1},
		{"storage truncated", Storage, unhex(storageFrames[8])[:20], 0},
	}
	for mode, s := range storageFrames {
		f := Frame{Type: FrameType(mode), Data: unhex(s)[1:]}
		cases = append(cases,
			struct {
				name   string
				format Format
				in     []byte
				frames int
			}{fmt.Sprintf("be mode %d", mode), RTPBandwidthEfficient, refBE(CMRNoRequest, []Frame{f}), 1},
			struct {
				name   string
				format Format
				in     []byte
				frames int
			}{fmt.Sprintf("oa mode %d", mode), RTPOctetAligned, refOA(CMRNoRequest, []Frame{f}), 1},
			struct {
				name   string
				format Format
				in     []byte
				frames int
			}{fmt.Sprintf("storage mode %d", mode), Storage, unhex(s), 1},
		)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := NewDecoder(c.format)
			defer d.Close()
			out, err := legacyDecode(t, d, c.in)
			if c.frames == 0 {
				if err == nil {
					t.Fatalf("no error, %d samples", len(out))
				}
				return
			}
			if err != nil || len(out) != c.frames*PCMFrameSize {
				t.Fatalf("err=%v samples=%d", err, len(out))
			}
		})
	}
}

func TestLegacyDecodeStream(t *testing.T) {
	ref := readPCM(t, "mixed.opencore.s16")
	t.Run("storage file", func(t *testing.T) {
		d := NewDecoder(Storage)
		defer d.Close()
		out, err := legacyDecode(t, d, mixedStorage(t))
		if err != nil || !slices.Equal(out, ref) {
			t.Fatalf("err=%v samples=%d equal=%v", err, len(out), slices.Equal(out, ref))
		}
	})
	t.Run("oa single-frame packets", func(t *testing.T) {
		d := NewDecoder(RTPOctetAligned)
		defer d.Close()
		var out []int16
		for i, payload := range readHexLines(t, "mixed.gst-oa.hex") {
			pcm, err := legacyDecode(t, d, payload)
			if err != nil {
				t.Fatalf("packet %d: %v", i, err)
			}
			out = append(out, pcm...)
		}
		if !slices.Equal(out, ref[:len(out)]) || len(out) != 95*PCMFrameSize {
			t.Fatalf("samples=%d, differs from reference", len(out))
		}
	})
	// Multi-frame RTP: legacy Decode may refuse it, but must never misdecode. Whatever it
	// returns must be a correct prefix of the frames, and all of them if there is no error.
	first := readHexLines(t, "mixed.ffmpeg-oa.hex")[0]
	for _, c := range []struct {
		format Format
		in     []byte
	}{{RTPOctetAligned, first}, {RTPBandwidthEfficient, oaToBE(first)}} {
		t.Run("multi-frame "+formatNames[c.format], func(t *testing.T) {
			var p Packet
			if err := p.Unmarshal(c.format, c.in); err != nil {
				t.Fatal(err)
			}
			want := ref[:len(p.Frames)*PCMFrameSize]
			d := NewDecoder(c.format)
			defer d.Close()
			out, err := legacyDecode(t, d, c.in)
			if len(out) > len(want) || !slices.Equal(out, want[:len(out)]) || (err == nil && len(out) != len(want)) {
				t.Fatalf("err=%v: %d samples, misdecoded (want %d frames)", err, len(out), len(p.Frames))
			}
			t.Logf("err=%v, %d of %d frames", err, len(out)/PCMFrameSize, len(p.Frames))
		})
	}
}

// TestDecodeQualityBit checks that Q reaches the C decoder: a damaged frame is concealed, not decoded as given.
func TestDecodeQualityBit(t *testing.T) {
	e := NewEncoder(Storage, Mode12Kb)
	defer e.Close()
	var in PCMFrame
	for i := range in {
		in[i] = int16(8000 * math.Sin(2*math.Pi*1000*float64(i)/16000))
	}
	var frame Frame
	for range 5 {
		if err := e.EncodeFrame(&frame, &in); err != nil {
			t.Fatal(err)
		}
	}
	decode := func(q bool) PCMFrame {
		d := NewDecoder(Storage)
		defer d.Close()
		f := frame
		f.Damaged = !q
		var out PCMFrame
		if err := d.DecodeFrame(&out, &f); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if decode(true) == decode(false) {
		t.Fatal("Q=0 frame decoded identically to Q=1")
	}
}
