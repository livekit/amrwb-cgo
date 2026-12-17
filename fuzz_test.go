package amrwb

import (
	"bytes"
	"testing"
)

// fuzzSeeds returns payloads in format: hand-built packets, the vendored captures and encoder output.
func fuzzSeeds(f *testing.F, format Format) [][]byte {
	var seeds [][]byte
	for _, c := range packetCases() {
		seeds = append(seeds, refPack(format, &c.p))
	}
	switch format {
	case Storage:
		st := mixedStorage(f)
		seeds = append(seeds, st[:200], st[1000:1300])
		for _, s := range storageFrames {
			seeds = append(seeds, unhex(s))
		}
	case RTPBandwidthEfficient:
		seeds = append(seeds, unhex(frameMode2RTP))
		for _, oa := range readHexLines(f, "mixed.ffmpeg-oa.hex") {
			seeds = append(seeds, oaToBE(oa))
		}
	case RTPOctetAligned:
		seeds = append(seeds, readHexLines(f, "mixed.ffmpeg-oa.hex")...)
		seeds = append(seeds, readHexLines(f, "mixed.gst-oa.hex")[:10]...)
	}
	in := testSignal(5, 30)
	for _, dtx := range []bool{false, true} {
		e := NewEncoder(format, Mode24Kb)
		e.SetDTX(dtx)
		for i := range in {
			if b, err := e.Encode(nil, &in[i]); err == nil {
				seeds = append(seeds, b)
			}
		}
		e.Close()
	}
	return seeds
}

func fuzzUnmarshal(f *testing.F, format Format) {
	for _, s := range fuzzSeeds(f, format) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		var p Packet
		if err := p.Unmarshal(format, b); err != nil {
			return
		}
		b1, err := p.Append(nil, format)
		if err != nil {
			t.Fatalf("Append of an accepted payload: %v (%s)", err, describe(&p))
		}
		if len(b1) != len(b) {
			t.Fatalf("re-marshaled size %d != %d", len(b1), len(b))
		}
		var p1 Packet
		if err := p1.Unmarshal(format, b1); err != nil {
			t.Fatalf("Unmarshal of re-marshaled payload: %v", err)
		}
		checkPacket(t, &p1, &p)
		if b2, err := p1.Append(nil, format); err != nil || !bytes.Equal(b2, b1) {
			t.Fatalf("not stable: %x -> %x (%v)", b1, b2, err)
		}
	})
}

func fuzzDecodePacket(f *testing.F, format Format) {
	for _, s := range fuzzSeeds(f, format) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		d := NewDecoder(format)
		defer d.Close()
		out, err := d.DecodePacket(nil, b)
		var p Packet
		perr := p.Unmarshal(format, b)
		if (err == nil) != (perr == nil) {
			t.Fatalf("DecodePacket err=%v, Unmarshal err=%v", err, perr)
		}
		if err == nil && len(out) != PCMFrameSize*len(p.Frames) {
			t.Fatalf("%d samples for %d frames", len(out), len(p.Frames))
		}
		// The legacy API must survive the same input.
		var pcm PCMFrame
		for in := b; len(in) > 0; {
			n, err := d.Decode(&pcm, in)
			if err != nil {
				break
			}
			if n <= 0 || n > len(in) {
				t.Fatalf("Decode consumed %d of %d bytes", n, len(in))
			}
			in = in[n:]
		}
	})
}

func FuzzUnmarshalStorage(f *testing.F)               { fuzzUnmarshal(f, Storage) }
func FuzzUnmarshalBandwidthEfficient(f *testing.F)    { fuzzUnmarshal(f, RTPBandwidthEfficient) }
func FuzzUnmarshalOctetAligned(f *testing.F)          { fuzzUnmarshal(f, RTPOctetAligned) }
func FuzzDecodePacketStorage(f *testing.F)            { fuzzDecodePacket(f, Storage) }
func FuzzDecodePacketBandwidthEfficient(f *testing.F) { fuzzDecodePacket(f, RTPBandwidthEfficient) }
func FuzzDecodePacketOctetAligned(f *testing.F)       { fuzzDecodePacket(f, RTPOctetAligned) }
