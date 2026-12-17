package amrwb

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The helpers below are a deliberately naive reference for RFC 4867, built from bit strings,
// so expectations don't depend on the implementation under test.

var formatNames = map[Format]string{Storage: "storage", RTPBandwidthEfficient: "be", RTPOctetAligned: "oa"}

var allFormats = []Format{Storage, RTPBandwidthEfficient, RTPOctetAligned}

// bits packs a string of '0'/'1' (other characters are ignored) MSB first, zero-padding the last byte.
func bits(s string) []byte {
	var out []byte
	n := 0
	for _, c := range s {
		if c != '0' && c != '1' {
			continue
		}
		if n%8 == 0 {
			out = append(out, 0)
		}
		if c == '1' {
			out[n/8] |= 0x80 >> (n % 8)
		}
		n++
	}
	return out
}

// bitString returns the first n bits of b as '0'/'1'.
func bitString(b []byte, n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		sb.WriteByte('0' + (b[i/8]>>(7-i%8))&1)
	}
	return sb.String()
}

func unhex(s string) []byte {
	b, err := hex.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		panic(err)
	}
	return b
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}

// refBE packs a bandwidth-efficient payload (RFC 4867 #4.3).
func refBE(cmr byte, frames []Frame) []byte {
	s := fmt.Sprintf("%04b", cmr)
	for i, f := range frames {
		s += fmt.Sprintf("%b%04b%b", b2i(i < len(frames)-1), f.Type, b2i(f.Quality))
	}
	for _, f := range frames {
		s += bitString(f.Data, f.Type.Bits())
	}
	return bits(s)
}

// refOA packs an octet-aligned payload without interleaving or CRC (RFC 4867 #4.4).
func refOA(cmr byte, frames []Frame) []byte {
	out := []byte{cmr << 4}
	for i, f := range frames {
		out = append(out, byte(b2i(i < len(frames)-1))<<7|byte(f.Type)<<3|byte(b2i(f.Quality))<<2)
	}
	for _, f := range frames {
		out = append(out, f.Data...)
	}
	return out
}

// refStorage packs storage frames without the file magic (RFC 4867 #5.3).
func refStorage(frames []Frame) []byte {
	var out []byte
	for _, f := range frames {
		out = append(out, byte(f.Type)<<3|byte(b2i(f.Quality))<<2)
		out = append(out, f.Data...)
	}
	return out
}

func refPack(format Format, p *Packet) []byte {
	switch format {
	case RTPBandwidthEfficient:
		return refBE(p.CMR, p.Frames)
	case RTPOctetAligned:
		return refOA(p.CMR, p.Frames)
	}
	return refStorage(p.Frames)
}

// fdata returns deterministic speech bits for a frame of type t, with unused trailing bits zero.
func fdata(t FrameType, seed int) []byte {
	b := make([]byte, t.Bytes())
	for i := range b {
		b[i] = byte(seed*37 + i*101 + 0x5a)
	}
	if n := t.Bits(); n%8 != 0 {
		b[n/8] &= ^byte(0xff >> (n % 8))
	}
	return b
}

func fr(t FrameType, q bool, seed int) Frame {
	return Frame{Type: t, Quality: q, Data: fdata(t, seed)}
}

func framesEqual(a, b []Frame) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type || a[i].Quality != b[i].Quality || !bytes.Equal(a[i].Data, b[i].Data) {
			return false
		}
	}
	return true
}

func describe(p *Packet) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "CMR=%d", p.CMR)
	for _, f := range p.Frames {
		fmt.Fprintf(&sb, " [FT=%d Q=%v %x]", f.Type, f.Quality, f.Data)
	}
	return sb.String()
}

func checkPacket(t *testing.T, got, want *Packet) {
	t.Helper()
	if got.CMR != want.CMR || !framesEqual(got.Frames, want.Frames) {
		t.Fatalf("packet mismatch\n got: %s\nwant: %s", describe(got), describe(want))
	}
}

// packetCases are valid packets used for Append, Unmarshal and round trips in every format.
func packetCases() []struct {
	name string
	p    Packet
} {
	type tc = struct {
		name string
		p    Packet
	}
	var cases []tc
	for ft := FrameType(0); ft <= 15; ft++ {
		if !ft.Valid() {
			continue
		}
		for _, q := range []bool{true, false} {
			cases = append(cases, tc{fmt.Sprintf("single FT=%d Q=%v", ft, q), Packet{CMR: CMRNoRequest, Frames: []Frame{fr(ft, q, int(ft))}}})
		}
	}
	for cmr := byte(0); cmr <= 8; cmr++ {
		cases = append(cases, tc{fmt.Sprintf("CMR=%d", cmr), Packet{CMR: cmr, Frames: []Frame{fr(2, true, 1)}}})
	}
	cases = append(cases,
		// RFC 4867 #4.3.5.2: 6.60, SID, NO_DATA, 8.85 with CMR=1.
		tc{"rfc4867 4.3.5.2", Packet{CMR: 1, Frames: []Frame{fr(0, true, 1), fr(FrameSID, true, 2), fr(FrameNoData, true, 3), fr(1, true, 4)}}},
		tc{"mixed", Packet{CMR: 5, Frames: []Frame{
			fr(8, true, 1), fr(FrameSpeechLost, true, 0), fr(3, false, 2), fr(FrameSID, false, 3),
			fr(FrameNoData, false, 0), fr(0, true, 4), fr(7, true, 5),
		}}},
		tc{"all no data", Packet{CMR: CMRNoRequest, Frames: []Frame{fr(FrameNoData, true, 0), fr(FrameNoData, true, 0), fr(FrameNoData, true, 0)}}},
		tc{"all modes", Packet{CMR: CMRNoRequest, Frames: []Frame{
			fr(0, true, 0), fr(1, true, 1), fr(2, true, 2), fr(3, true, 3), fr(4, true, 4),
			fr(5, true, 5), fr(6, true, 6), fr(7, true, 7), fr(8, true, 8),
		}}},
	)
	return cases
}

// wantFor returns p as Unmarshal should report it for format: storage has no CMR.
func wantFor(format Format, p Packet) *Packet {
	if format == Storage {
		p.CMR = CMRNoRequest
	}
	return &p
}

func TestRefPackerRFCExample(t *testing.T) {
	// RFC 4867 #4.3.5.2: 4+4*6+132+40+177 = 377 bits, "seven zero bits are padded" to 48 octets.
	p := Packet{CMR: 1, Frames: []Frame{fr(0, true, 1), fr(FrameSID, true, 2), fr(FrameNoData, true, 3), fr(1, true, 4)}}
	b := refBE(p.CMR, p.Frames)
	if len(b) != 48 || b[47]&0x7f != 0 {
		t.Fatalf("reference packer: len=%d last=%08b", len(b), b[len(b)-1])
	}
	if got := bitString(b, 28); got != "0001"+"100001"+"110011"+"111111"+"000011" {
		t.Fatalf("reference packer header: %s", got)
	}
}

func TestUnmarshalValid(t *testing.T) {
	for _, format := range allFormats {
		for _, c := range packetCases() {
			t.Run(formatNames[format]+"/"+c.name, func(t *testing.T) {
				var p Packet
				if err := p.Unmarshal(format, refPack(format, &c.p)); err != nil {
					t.Fatal(err)
				}
				checkPacket(t, &p, wantFor(format, c.p))
			})
		}
	}
}

func TestUnmarshalVectors(t *testing.T) {
	// A real single-frame 12.65 kbit/s bandwidth-efficient payload: CMR=15, F=0, FT=2, Q=1.
	mode2 := unhex(frameMode2RTP)
	mode2Data := bits(bitString(mode2, 10+253)[10:])
	// Payloads differing only in bits the receiver MUST ignore.
	oaPadded := refOA(CMRNoRequest, []Frame{fr(0, true, 7)})
	oaPadded[0] |= 0x0f                    // R bits
	oaPadded[1] |= 0x03                    // TOC P bits
	oaPadded[len(oaPadded)-1] |= 0xff >> 4 // 132 bits leave 4 padding bits in the last octet
	stPadded := refStorage([]Frame{fr(0, true, 7), fr(1, false, 8)})
	stPadded[0] |= 0x83
	stPadded[1+FrameType(0).Bytes()] |= 0x83
	cases := []struct {
		name   string
		format Format
		in     []byte
		want   *Packet
	}{
		{"be mode 2 capture", RTPBandwidthEfficient, mode2, &Packet{CMR: 15, Frames: []Frame{{Type: 2, Quality: true, Data: mode2Data}}}},
		{"be no data", RTPBandwidthEfficient, unhex("f7c0"), &Packet{CMR: 15, Frames: []Frame{{Type: FrameNoData, Quality: true}}}},
		{"be no data padding ignored", RTPBandwidthEfficient, unhex("f7ff"), &Packet{CMR: 15, Frames: []Frame{{Type: FrameNoData, Quality: true}}}},
		{"be speech lost Q=0", RTPBandwidthEfficient, bits("0011 0 1110 0"), &Packet{CMR: 3, Frames: []Frame{{Type: FrameSpeechLost}}}},
		{"oa no data", RTPOctetAligned, unhex("f07c"), &Packet{CMR: 15, Frames: []Frame{{Type: FrameNoData, Quality: true}}}},
		{"oa ignored R, P and padding bits", RTPOctetAligned, oaPadded, &Packet{CMR: 15, Frames: []Frame{fr(0, true, 7)}}},
		{"storage ignored P bits", Storage, stPadded, &Packet{CMR: 15, Frames: []Frame{fr(0, true, 7), fr(1, false, 8)}}},
		{"storage no data and lost", Storage, unhex("7c 74 78"), &Packet{CMR: 15, Frames: []Frame{{Type: FrameNoData, Quality: true}, {Type: FrameSpeechLost, Quality: true}, {Type: FrameNoData}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var p Packet
			if err := p.Unmarshal(c.format, c.in); err != nil {
				t.Fatal(err)
			}
			checkPacket(t, &p, c.want)
		})
	}
}

func TestUnmarshalReservedCMR(t *testing.T) {
	// RFC 4867 #4.3.1: a CMR that is neither a speech mode nor 15 MUST be ignored, not rejected.
	// Whether it is reported as-is or as CMRNoRequest is left to the implementation.
	frames := []Frame{fr(1, true, 1)}
	for cmr := byte(9); cmr <= 14; cmr++ {
		for _, format := range []Format{RTPBandwidthEfficient, RTPOctetAligned} {
			t.Run(fmt.Sprintf("%s/CMR=%d", formatNames[format], cmr), func(t *testing.T) {
				var p Packet
				if err := p.Unmarshal(format, refPack(format, &Packet{CMR: cmr, Frames: frames})); err != nil {
					t.Fatal(err)
				}
				if p.CMR != cmr && p.CMR != CMRNoRequest {
					t.Fatalf("CMR=%d", p.CMR)
				}
				if !framesEqual(p.Frames, frames) {
					t.Fatalf("frames: %s", describe(&p))
				}
			})
		}
	}
}

func TestUnmarshalInvalid(t *testing.T) {
	type tc struct {
		name   string
		format Format
		in     []byte
	}
	mode2 := unhex(frameMode2RTP)
	speech := []Frame{fr(8, true, 1), fr(0, true, 2)}
	cases := []tc{
		{"be empty", RTPBandwidthEfficient, nil},
		{"oa empty", RTPOctetAligned, nil},
		{"be cmr only", RTPBandwidthEfficient, unhex("f0")},
		{"oa cmr only", RTPOctetAligned, unhex("f0")},
		{"be truncated", RTPBandwidthEfficient, mode2[:len(mode2)-1]},
		{"be truncated toc", RTPBandwidthEfficient, unhex("f4")},
		{"be data missing", RTPBandwidthEfficient, unhex("f44000")},
		{"be F=1 never ends", RTPBandwidthEfficient, bytes.Repeat([]byte{0xff}, 100)},
		{"oa F=1 never ends", RTPOctetAligned, append([]byte{0xf0}, bytes.Repeat([]byte{0xfc}, 100)...)},
		{"be F=1 then truncated", RTPBandwidthEfficient, bits("1111 1 0010 1")},
		{"oa F=1 then truncated", RTPOctetAligned, unhex("f094")},
		{"be multi truncated", RTPBandwidthEfficient, func() []byte { b := refBE(15, speech); return b[:len(b)-1] }()},
		{"oa multi truncated", RTPOctetAligned, func() []byte { b := refOA(15, speech); return b[:len(b)-1] }()},
		{"storage truncated", Storage, func() []byte { b := refStorage(speech); return b[:len(b)-1] }()},
		{"storage header only", Storage, unhex("44")},
		// RFC 4867 #4.5.1: a length mismatch SHOULD discard the packet. Old decoder_test "aggregated" case.
		{"be aggregated excess", RTPBandwidthEfficient, append([]byte{0xfc}, make([]byte, 121)...)},
		{"be trailing octet", RTPBandwidthEfficient, append(refBE(15, speech), 0)},
		{"oa trailing octet", RTPOctetAligned, append(refOA(15, speech), 0)},
	}
	// RFC 4867 #4.3.2: FT 10-13 are reserved and the whole packet SHOULD be discarded.
	// Storage has no such statement, but a reserved type has no defined length, so the rest can't be parsed.
	for ft := FrameType(10); ft <= 13; ft++ {
		frames := []Frame{fr(1, true, 1), {Type: ft, Quality: true}}
		cases = append(cases,
			tc{fmt.Sprintf("be reserved FT=%d", ft), RTPBandwidthEfficient, refBE(15, frames)},
			tc{fmt.Sprintf("oa reserved FT=%d", ft), RTPOctetAligned, refOA(15, frames)},
			tc{fmt.Sprintf("storage reserved FT=%d", ft), Storage, refStorage(frames)},
		)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var p Packet
			err := p.Unmarshal(c.format, c.in)
			if !errors.Is(err, ErrInvalidPacket) {
				t.Fatalf("want ErrInvalidPacket, got %v: %s", err, describe(&p))
			}
		})
	}
}

func TestUnmarshalStorageEmpty(t *testing.T) {
	// An empty sequence of storage frames: either zero frames or an error is reasonable.
	var p Packet
	if err := p.Unmarshal(Storage, nil); err == nil && len(p.Frames) != 0 {
		t.Fatalf("frames from empty input: %s", describe(&p))
	}
}

func TestUnmarshalReuse(t *testing.T) {
	// The second, smaller payload must not leave stale frames or data behind.
	big := Packet{CMR: 2, Frames: []Frame{fr(8, true, 1), fr(8, true, 2), fr(8, true, 3)}}
	small := Packet{CMR: 4, Frames: []Frame{fr(0, false, 9)}}
	for _, format := range allFormats {
		t.Run(formatNames[format], func(t *testing.T) {
			var p Packet
			if err := p.Unmarshal(format, refPack(format, &big)); err != nil {
				t.Fatal(err)
			}
			if err := p.Unmarshal(format, refPack(format, &small)); err != nil {
				t.Fatal(err)
			}
			checkPacket(t, &p, wantFor(format, small))
			if err := p.Unmarshal(format, refPack(format, &big)); err != nil {
				t.Fatal(err)
			}
			checkPacket(t, &p, wantFor(format, big))
		})
	}
}

func TestAppend(t *testing.T) {
	for _, format := range allFormats {
		for _, c := range packetCases() {
			t.Run(formatNames[format]+"/"+c.name, func(t *testing.T) {
				prefix := []byte{0xde, 0xad}
				got, err := c.p.Append(prefix, format)
				if err != nil {
					t.Fatal(err)
				}
				want := append([]byte{0xde, 0xad}, refPack(format, &c.p)...)
				if !bytes.Equal(got, want) {
					t.Fatalf("\n got: %x\nwant: %x", got, want)
				}
			})
		}
	}
}

func TestAppendInvalid(t *testing.T) {
	cases := []struct {
		name   string
		frames []Frame
	}{
		{"short data", []Frame{{Type: 8, Quality: true, Data: fdata(8, 1)[:10]}}},
		{"long data", []Frame{{Type: 0, Quality: true, Data: append(fdata(0, 1), 0)}}},
		{"data for no data", []Frame{{Type: FrameNoData, Quality: true, Data: []byte{0}}}},
		{"nil data for speech", []Frame{{Type: 2, Quality: true}}},
		{"type 16", []Frame{{Type: 16, Quality: true}}},
		{"second frame short", []Frame{fr(1, true, 1), {Type: FrameSID, Quality: true, Data: []byte{1, 2}}}},
	}
	for ft := FrameType(10); ft <= 13; ft++ {
		cases = append(cases, struct {
			name   string
			frames []Frame
		}{fmt.Sprintf("reserved FT=%d", ft), []Frame{{Type: ft, Quality: true}}})
	}
	for _, format := range allFormats {
		for _, c := range cases {
			t.Run(formatNames[format]+"/"+c.name, func(t *testing.T) {
				p := Packet{CMR: CMRNoRequest, Frames: c.frames}
				out, err := p.Append(nil, format)
				if !errors.Is(err, ErrInvalidPacket) {
					t.Fatalf("want ErrInvalidPacket, got %v (%x)", err, out)
				}
			})
		}
	}
}

func TestAppendDirtyTrailingBits(t *testing.T) {
	// Data with nonzero unused trailing bits breaks the Frame invariant. Append may reject it,
	// but must not let those bits leak into the next field (in BE, the next frame's bits).
	clean := []Frame{fr(0, true, 1), fr(1, true, 2)}
	dirty := []Frame{fr(0, true, 1), fr(1, true, 2)}
	for i := range dirty {
		dirty[i].Data = bytes.Clone(dirty[i].Data)
		dirty[i].Data[len(dirty[i].Data)-1] |= 0xff >> (dirty[i].Type.Bits() % 8)
	}
	for _, format := range allFormats {
		t.Run(formatNames[format], func(t *testing.T) {
			p := Packet{CMR: CMRNoRequest, Frames: dirty}
			got, err := p.Append(nil, format)
			if err != nil {
				return
			}
			var back Packet
			if err := back.Unmarshal(format, got); err != nil {
				t.Fatal(err)
			}
			checkPacket(t, &back, &Packet{CMR: CMRNoRequest, Frames: clean})
		})
	}
}

func TestRoundTripPacket(t *testing.T) {
	for _, format := range allFormats {
		for _, c := range packetCases() {
			t.Run(formatNames[format]+"/"+c.name, func(t *testing.T) {
				b, err := c.p.Append(nil, format)
				if err != nil {
					t.Fatal(err)
				}
				var p Packet
				if err := p.Unmarshal(format, b); err != nil {
					t.Fatal(err)
				}
				checkPacket(t, &p, wantFor(format, c.p))
			})
		}
	}
}

func TestRoundTripBytes(t *testing.T) {
	// Canonical payloads (zero padding) come back byte for byte, whichever format the packet is moved to.
	for _, c := range packetCases() {
		for _, from := range allFormats {
			for _, to := range allFormats {
				t.Run(fmt.Sprintf("%s/%s->%s", c.name, formatNames[from], formatNames[to]), func(t *testing.T) {
					var p Packet
					if err := p.Unmarshal(from, refPack(from, &c.p)); err != nil {
						t.Fatal(err)
					}
					got, err := p.Append(nil, to)
					if err != nil {
						t.Fatal(err)
					}
					if want := refPack(to, wantFor(from, c.p)); !bytes.Equal(got, want) {
						t.Fatalf("\n got: %x\nwant: %x", got, want)
					}
				})
			}
		}
	}
}
