package amrwb

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Interop tests against other AMR-WB implementations, chiefly the 3GPP TS 26.173 fixed-point reference.
// opencore is a port of that reference, so where both decode the same bits the output must be bit-exact.
// Provenance of every file is in testdata/README.md; testdata/external is filled by testdata/external/fetch.sh.

// pcmBytes returns s16le bytes, the format of the reference PCM files.
func pcmBytes(pcm []int16) []byte {
	b := make([]byte, 2*len(pcm))
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
	}
	return b
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// decodeStorage decodes storage frames, with or without the file magic, as one stream.
func decodeStorage(t *testing.T, b []byte) []int16 {
	t.Helper()
	d := NewDecoder(Storage)
	defer d.Close()
	pcm, err := d.DecodePacket(nil, bytes.TrimPrefix(b, []byte(Magic)))
	if err != nil {
		t.Fatal(err)
	}
	return pcm
}

// checkPCM requires pcm to equal the s16le reference ref.
func checkPCM(t *testing.T, pcm []int16, ref []byte) {
	t.Helper()
	got := pcmBytes(pcm)
	if len(got) != len(ref) {
		t.Fatalf("samples: %d, want %d", len(got)/2, len(ref)/2)
	}
	for i := 0; i < len(ref); i += 2 {
		if got[i] != ref[i] || got[i+1] != ref[i+1] {
			want := int16(binary.LittleEndian.Uint16(ref[i:]))
			t.Fatalf("first difference at sample %d (frame %d): %d, want %d", i/2, i/2/PCMFrameSize, pcm[i/2], want)
		}
	}
}

// extFile reads a file fetched by testdata/external/fetch.sh, skipping the test if it is absent.
func extFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata/external", name))
	if os.IsNotExist(err) {
		t.Skipf("%s not fetched; run testdata/external/fetch.sh", name)
	} else if err != nil {
		t.Fatal(err)
	}
	return b
}

// frameTypes returns the frame types of p as one hex digit per frame.
func frameTypes(p *Packet) string {
	var sb strings.Builder
	for _, f := range p.Frames {
		sb.WriteByte("0123456789abcdef"[f.Type])
	}
	return sb.String()
}

// tgppMode is the mode schedule given to both encoders for the mixed.*.awb re-encodings: 8 down to 0, 5 frames each.
func tgppMode(frame int) Mode {
	return Mode(8 - frame/5%9)
}

func TestInterop3GPPEncoder(t *testing.T) {
	// The 3GPP reference encoder (DTX on, modes 8..0) on mixed.opencore.s16. Its bitstream is independent of vo-amrwbenc.
	b := readFile(t, "mixed.3gpp-enc.awb")
	var p Packet
	if err := p.Unmarshal(Storage, bytes.TrimPrefix(b, []byte(Magic))); err != nil {
		t.Fatal(err)
	}
	const want = "8888877777666665555544444333332222211111000008888877777666665555544444339ff9fffffff9fffffff9fffffff9fffffff9ff4444433333222221111100000888887777766666"
	if got := frameTypes(&p); got != want {
		t.Fatalf("frame types\n got: %s\nwant: %s", got, want)
	}
	if got, err := p.Append([]byte(Magic), Storage); err != nil || !bytes.Equal(got, b) {
		t.Fatalf("storage round trip differs: %v", err)
	}
	checkPCM(t, decodeStorage(t, b), readFile(t, "mixed.3gpp-enc.3gpp.s16"))
}

func TestInterop3GPPDecodesOurEncoder(t *testing.T) {
	// Our encoder, live, on the same input and schedule as TestInterop3GPPEncoder.
	// mixed.reenc.3gpp.s16 is the 3GPP decoder's output for that bitstream.
	in := readPCM(t, "mixed.opencore.s16")
	e := NewEncoder(Storage, Mode24Kb)
	defer e.Close()
	e.SetDTX(true)
	out := []byte(Magic)
	for i := 0; i*PCMFrameSize < len(in); i++ {
		e.SetMode(tgppMode(i))
		var err error
		if out, err = e.Encode(out, (*PCMFrame)(in[i*PCMFrameSize:])); err != nil {
			t.Fatal(err)
		}
	}
	// A changed encoder needs a new 3GPP reference decode; the README has the commands.
	if want := readFile(t, "mixed.reenc.awb"); !bytes.Equal(out, want) {
		t.Fatal("encoder output differs from mixed.reenc.awb; regenerate it and mixed.reenc.3gpp.s16")
	}
	checkPCM(t, decodeStorage(t, out), readFile(t, "mixed.reenc.3gpp.s16"))
}

func TestInterop3GPPSaturation(t *testing.T) {
	// Short streams from our encoder on clipped or near-silent input, decoded by the 3GPP decoder.
	// They hit spots where opencore skips the reference's saturation; see testdata/README.md.
	for _, name := range []string{
		"sat-round",      // agc2: amr_wb_round wraps for 0x7fff8000..0x7ffffffe
		"sat-clip-6k60",  // Pred_lt4 wraps instead of saturating; agc2 shifts by a negative amount
		"sat-clip-23k85", // Pred_lt4 wraps instead of saturating
	} {
		t.Run(name, func(t *testing.T) {
			checkPCM(t, decodeStorage(t, readFile(t, name+".awb")), readFile(t, name+".3gpp.s16"))
		})
	}
}

// codToStorage converts a 3GPP TS 26.173 default-format bitstream (.cod) to storage frames, as the reference
// coder's -mime writer does: speech and SID bits are reordered with the sort tables from mime_io.tab.
func codToStorage(t *testing.T, cod, tab []byte) []byte {
	t.Helper()
	sorts := map[string][]int{}
	re := regexp.MustCompile(`static Word16 sort_(\w+)\[\d+\]\s*=\s*\{([^}]*)\}`)
	for _, m := range re.FindAllSubmatch(tab, -1) {
		for _, f := range strings.FieldsFunc(string(m[2]), func(r rune) bool { return r == ',' || r <= ' ' }) {
			n, err := strconv.Atoi(f)
			if err != nil {
				t.Fatal(err)
			}
			sorts[string(m[1])] = append(sorts[string(m[1])], n)
		}
	}
	tables := []string{"660", "885", "1265", "1425", "1585", "1825", "1985", "2305", "2385", "SID"}
	const sidBits = 35 // SID parameters; STI and the mode follow
	var out []byte
	for len(cod) >= 6 {
		// TX type (0x6b21), frame type (speech, SID_FIRST, SID_UPDATE, NO_DATA), mode, then one word per bit.
		ft, mode := binary.LittleEndian.Uint16(cod[2:]), int(binary.LittleEndian.Uint16(cod[4:]))
		table := mode
		if ft != 0 {
			table = int(FrameSID)
		}
		n := sidBits
		if table < len(tables)-1 {
			n = FrameType(table).Bits()
		}
		if len(sorts[tables[table]]) != n || len(cod) < 6+2*n {
			t.Fatalf("bad .cod frame or sort table: type %d mode %d", ft, mode)
		}
		words := cod[6 : 6+2*n]
		cod = cod[6+2*n:]
		if ft == 3 {
			out = append(out, byte(FrameNoData)<<3|4)
			continue
		}
		var s strings.Builder
		for _, k := range sorts[tables[table]] {
			// Bit 1 is the word 127; SID_FIRST carries no parameters.
			s.WriteByte('0' + byte(b2i(ft != 1 && binary.LittleEndian.Uint16(words[2*k:]) == 127)))
		}
		if table == int(FrameSID) {
			s.WriteString(bitString([]byte{byte(b2i(ft == 2))<<7 | byte(mode)<<3}, 5))
		}
		out = append(out, byte(table)<<3|4)
		out = append(out, bits(s.String())...)
	}
	return out
}

func TestInterop3GPPConformance(t *testing.T) {
	// The 3GPP decoder conformance vectors: real speech at every mode, and DTX (tst_md).
	tab := extFile(t, "3gpp/mime_io.tab")
	for _, v := range []string{"m0", "m1", "m2", "m3", "m4", "m5", "m6", "m7", "m8", "md"} {
		t.Run(v, func(t *testing.T) {
			st := codToStorage(t, extFile(t, "3gpp/tst_"+v+".cod"), tab)
			var p Packet
			if err := p.Unmarshal(Storage, st); err != nil {
				t.Fatal(err)
			}
			if got, err := p.Append(nil, Storage); err != nil || !bytes.Equal(got, st) {
				t.Fatalf("storage round trip differs: %v", err)
			}
			checkPCM(t, decodeStorage(t, st), extFile(t, "3gpp/tst_"+v+".out"))
		})
	}
}

func TestInteropAOSP(t *testing.T) {
	// AOSP's AmrwbDecoderTest streams (Big Buck Bunny audio, unknown encoder). want is the sha256 of the
	// 3GPP decoder's output. AOSP's _ref.pcm files come from the PacketVideo decoder, which drops the last
	// partial byte of every frame (the bug fixed in dec/mime_io.c); zeroing those bits reproduces them exactly.
	for _, c := range []struct{ name, want string }{
		{"bbb_16000hz_1ch_9kbps_amrwb_30sec", "380bb4b5786b2ecda6fcae17b0ca9adb2f7342c8032b4b08330d8cdb352770b9"},
		{"bbb_16kHz_1ch_16bps_1sec", "ebe570822e934fd0f4aef9045977170e98a4a2087cfbf6489a6517871829b68d"},
		{"bbb_16kHz_1ch_23.85bps_3sec", "ba18144196ef26eb03cb84c5ea8abc1770b9f8a447e994f194010b92babd4d1b"},
		{"bbb_16kHz_1ch_6.6bps_3sec", "cbf505f1dac7a1420015f68799291234495c480595588012981369e464598800"},
		{"bbb_amrwb_1ch_14kbps_16000hz", "fbd6ec5e3da33c6d9d15234da691f12d91455e815c804bf7d5f2e23c0fdbe96b"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := extFile(t, "aosp/"+c.name+".amrwb")
			if got := sha256Hex(pcmBytes(decodeStorage(t, b))); got != c.want {
				t.Errorf("decode sha256 %s, want the 3GPP decoder's %s", got, c.want)
			}
			var p Packet
			if err := p.Unmarshal(Storage, b); err != nil {
				t.Fatal(err)
			}
			for _, f := range p.Frames {
				if n := f.Type.Bits(); n%8 != 0 {
					f.Data[n/8] = 0
				}
			}
			truncated, err := p.Append(nil, Storage)
			if err != nil {
				t.Fatal(err)
			}
			ref := extFile(t, "aosp/"+c.name+"_ref.pcm")
			checkPCM(t, decodeStorage(t, truncated), ref[44:]) // skip the WAV header
		})
	}
}

// mdat returns the payload of the top-level mdat box of an ISO BMFF (3GP) file.
func mdat(t *testing.T, b []byte) []byte {
	t.Helper()
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 || n > len(b) {
			break
		}
		if string(b[4:8]) == "mdat" {
			return b[8:n]
		}
		b = b[n:]
	}
	t.Fatal("no mdat box")
	return nil
}

func TestInteropFATE(t *testing.T) {
	// ffmpeg FATE samples: 3GP files whose mdat is plain storage frames, one mode each (encoder unknown).
	// want is the sha256 of the 3GPP decoder's output.
	for _, c := range []struct{ name, want string }{
		{"deus-23k85", "6d589d73a2d415314537a5d1019ac57292c70c03486a0686cfc19ed8e856b2f3"},
		{"seed-6k60", "29bf2b4241c6114aa2c96166b18506124c542401e06acfc1702c62e345aef78e"},
		{"seed-8k85", "268416316a023f7576c41294ae6043d9aa06993e3039e66c57e360ab7d6bbfe1"}, // fails: amr_wb_round in agc2
		{"seed-12k65", "bb45564a868ca4efbb84b0c7cc389d3f0ac496686cce89c612084f9aa5ffcd59"},
		{"seed-14k25", "e3415d44a1bc064d009fa876b6bdb9b32f0edde7b7e07a063259430ae9a656c5"},
		{"seed-15k85", "20942ba059f50f1b952f7622f6e6c2649e81d7ac40c781ab45fa0cd1f08937bd"},
		{"seed-18k25", "5de912aaa719a7aa78b05f7bab7b7bb24b3a1a00f3f5fad0190795568220b2c5"},
		{"seed-19k85", "67b151a1fe55108e0e471335f9cc26d1a6805f729395ca8e66aa090444d67365"},
		{"seed-23k05", "bfc2254150cc1659e54ba4bb63164dbb9fec92a134361cd9d20899d05a002e6b"},
		{"seed-23k85", "fc33832111ca4979f7015da9426dd014b3c8732cb094f3a9b5c1c7750d77b378"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := sha256Hex(pcmBytes(decodeStorage(t, mdat(t, extFile(t, "fate/"+c.name+".awb"))))); got != c.want {
				t.Errorf("decode sha256 %s, want the 3GPP decoder's %s", got, c.want)
			}
		})
	}
}

// rtpPayloads returns the RTP payloads of IPv4/UDP packets from srcPort in a pcap or pcapng capture
// with Ethernet (optionally VLAN-tagged) or raw IP link types.
func rtpPayloads(t *testing.T, capture []byte, srcPort uint16) [][]byte {
	t.Helper()
	var frames [][]byte
	var linkTypes []uint16
	le := binary.LittleEndian
	switch le.Uint32(capture) {
	case 0xa1b2c3d4: // pcap, little-endian
		linkTypes = []uint16{uint16(le.Uint32(capture[20:]))}
		for b := capture[24:]; len(b) >= 16; {
			n := int(le.Uint32(b[8:]))
			frames = append(frames, b[16:16+n])
			b = b[16+n:]
		}
	case 0x0a0d0d0a: // pcapng, assumed little-endian
		for b := capture; len(b) >= 12; {
			typ, n := le.Uint32(b), int(le.Uint32(b[4:]))
			switch typ {
			case 1: // interface description
				linkTypes = append(linkTypes, le.Uint16(b[8:]))
			case 6: // enhanced packet
				frames = append(frames, b[28:28+int(le.Uint32(b[20:]))])
			}
			b = b[n:]
		}
	default:
		t.Fatal("not a pcap or pcapng file")
	}
	if len(linkTypes) != 1 {
		t.Fatalf("%d interfaces", len(linkTypes))
	}
	var out [][]byte
	for _, f := range frames {
		switch linkTypes[0] {
		case 1: // Ethernet
			off := 12
			for binary.BigEndian.Uint16(f[off:]) == 0x8100 {
				off += 4
			}
			if binary.BigEndian.Uint16(f[off:]) != 0x0800 {
				continue
			}
			f = f[off+2:]
		case 101, 228: // raw IP, raw IPv4
		default:
			t.Fatalf("link type %d", linkTypes[0])
		}
		if f[0]>>4 != 4 || f[9] != 17 {
			continue
		}
		udp := f[int(f[0]&0xf)*4:]
		if binary.BigEndian.Uint16(udp) != srcPort {
			continue
		}
		rtp := udp[8:binary.BigEndian.Uint16(udp[4:])]
		hdr := 12 + 4*int(rtp[0]&0xf)
		if rtp[0]&0x10 != 0 {
			hdr += 4 + 4*int(binary.BigEndian.Uint16(rtp[hdr+2:]))
		}
		out = append(out, rtp[hdr:])
	}
	return out
}

func TestInteropWiresharkBE(t *testing.T) {
	// Bandwidth-efficient payloads packed by other stacks, from Wireshark issue attachments.
	t.Run("ims-17608", func(t *testing.T) {
		// One packet from a real IMS call (SDP: AMR-WB/16000, mode-set=0,1,2,8, no octet-align).
		payloads := rtpPayloads(t, extFile(t, "wireshark/amr-bw-efficient.pcap"), 14580)
		if len(payloads) != 1 {
			t.Fatalf("%d RTP packets, want 1", len(payloads))
		}
		var p Packet
		if err := p.Unmarshal(RTPBandwidthEfficient, payloads[0]); err != nil {
			t.Fatal(err)
		}
		if p.CMR != CMRNoRequest || frameTypes(&p) != "8" || !p.Frames[0].Quality {
			t.Fatalf("got %s", describe(&p))
		}
		if got, err := p.Append(nil, RTPBandwidthEfficient); err != nil || !bytes.Equal(got, payloads[0]) {
			t.Fatalf("BE round trip differs: %v", err)
		}
		d := NewDecoder(RTPBandwidthEfficient)
		defer d.Close()
		pcm, err := d.DecodePacket(nil, payloads[0])
		if err != nil {
			t.Fatal(err)
		}
		if got, want := sha256Hex(pcmBytes(pcm)), "1e167546f9c502450989168f927f6037cf60c922de9ee6426d5d046387c062e0"; got != want {
			t.Errorf("decode sha256 %s, want the 3GPP decoder's %s", got, want)
		}
	})
	t.Run("synthetic-21620", func(t *testing.T) {
		// The same 200 frames (modes 0, 2, 8, SID, NO_DATA) sent one per packet (port 4004) and
		// three per packet (port 4006, the last packet two).
		capture := extFile(t, "wireshark/amr-synthetic-sample.pcapng")
		var streams [2][]Frame
		for i, c := range []struct {
			port    uint16
			packets int
		}{{4004, 200}, {4006, 67}} {
			payloads := rtpPayloads(t, capture, c.port)
			if len(payloads) != c.packets {
				t.Fatalf("port %d: %d packets, want %d", c.port, len(payloads), c.packets)
			}
			for j, b := range payloads {
				var p Packet
				if err := p.Unmarshal(RTPBandwidthEfficient, b); err != nil {
					t.Fatalf("port %d packet %d: %v", c.port, j, err)
				}
				if got, err := p.Append(nil, RTPBandwidthEfficient); err != nil || !bytes.Equal(got, b) {
					t.Fatalf("port %d packet %d: BE round trip differs: %v", c.port, j, err)
				}
				for _, f := range p.Frames {
					streams[i] = append(streams[i], Frame{Type: f.Type, Quality: f.Quality, Data: bytes.Clone(f.Data)})
				}
			}
		}
		if len(streams[0]) != 200 || !framesEqual(streams[0], streams[1]) {
			t.Fatalf("streams differ: %d and %d frames", len(streams[0]), len(streams[1]))
		}
		p := Packet{Frames: streams[0]}
		if got := frameTypes(&p); !strings.Contains(got, "9ff") || !strings.Contains(got, "0") || !strings.Contains(got, "8") {
			t.Fatalf("frame types %s", got)
		}
		st, err := p.Append(nil, Storage)
		if err != nil {
			t.Fatal(err)
		}
		// Fails: the 6.60 tone is near full scale and opencore's deemphasis wraps instead of saturating.
		if got, want := sha256Hex(pcmBytes(decodeStorage(t, st))), "756c773a156a4ff2552726ea425db47c99281c82ab5730b759eae5e3c2145a02"; got != want {
			t.Errorf("decode sha256 %s, want the 3GPP decoder's %s", got, want)
		}
	})
}
