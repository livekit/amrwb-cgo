package amrwb

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"strings"
	"testing"
)

// frameMode2RTP is a single-frame bandwidth-efficient 12.65 kbit/s payload kept from the original tests.
const frameMode2RTP = `f15411801dfff7817c56d9e3e33ddc01f6a0b2b45690b796b0113bb4d6b9913476`

// storageFrames are single storage frames for modes 0-8, kept from the original tests.
var storageFrames = [9]string{
	"048f49019e7b2fe510f9464403957b9f9530",
	"0c9d191954c295069c79400c4f42905b9accb99ad8dbfc80",
	"149bd21929859ab506983f48147f1641469e9bbaaf68abdb8b9cef9a8f35bed8d8",
	"1c9bd21f49840ab5069c3a48045f11ec0ae5278fbbaa0deeeef1bbadf89d8b2a49cf93d998",
	"249bd21c7bf51ab506983f48046f101124c471bf8eecfb8f0beffdd9acda4f81f9d0ad59d89ea998f8",
	"2c9bd418b1d6b8b5069c3b48145f1d8293df20c8ef15e847fec87abd2d6dde65172daccfb2337d59d4216fd1d1a8a8",
	"349bd43d698400a506983d401c5f1628514bec36e79a69889baeec3adccd87d96815608cd9127ddcdd7f9e189d8e8f8dfd2d70",
	"3c9bd21de3651ab506983a58144f175dec30ecfe36aff20f85a8c37c077e5adeeb7acd5c3b767c53cf5b08b1f4fbaf5ebc1de962f6d64cdaf78558",
	"449bd21c79948ab50698dfee3a58047f17dde435b9ef2f7fc5c9d7aa8199a3fc54a2f7cefae93b44740ba5db8a39e0dfaf569f7a5aa93fb94cef3b5f18",
}

// mixedTypes is the frame type sequence of testdata/mixed.awb (hex digit per frame), from an independent walk at generation time.
const mixedTypes = "00000111112222233333444445555566666777778888800000111112222233333444445555566666777778888800009ff9fffffff9ffff4444455555666667777788888000001111122222"

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// mixedStorage returns testdata/mixed.awb without the file magic.
func mixedStorage(t testing.TB) []byte {
	b := readFile(t, "mixed.awb")
	if !bytes.HasPrefix(b, []byte(Magic)) {
		t.Fatal("no magic")
	}
	return b[len(Magic):]
}

func readHexLines(t testing.TB, name string) [][]byte {
	t.Helper()
	var out [][]byte
	s := bufio.NewScanner(bytes.NewReader(readFile(t, name)))
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		if line := strings.TrimSpace(s.Text()); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, unhex(line))
		}
	}
	return out
}

func readPCM(t testing.TB, name string) []int16 {
	b := readFile(t, name)
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

// oaToBE converts an octet-aligned payload (no interleaving/CRC) to bandwidth-efficient with plain bit copying.
func oaToBE(oa []byte) []byte {
	s := bitString(oa, 4)
	n := 1
	var types []FrameType
	for {
		toc := oa[n]
		n++
		s += bitString([]byte{toc}, 6)
		types = append(types, FrameType(toc>>3&0x0f))
		if toc&0x80 == 0 {
			break
		}
	}
	for _, ft := range types {
		s += bitString(oa[n:], ft.Bits())
		n += ft.Bytes()
	}
	return bits(s)
}

func snrDB(ref, got []int16) float64 {
	var sig, noise float64
	for i := range ref {
		d := float64(ref[i]) - float64(got[i])
		sig += float64(ref[i]) * float64(ref[i])
		noise += d * d
	}
	return 10 * math.Log10(sig/max(noise, 1))
}

func TestExternalStorage(t *testing.T) {
	var p Packet
	if err := p.Unmarshal(Storage, mixedStorage(t)); err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, f := range p.Frames {
		sb.WriteByte("0123456789abcdef"[f.Type])
		if !f.Quality {
			t.Error("Q=0 frame")
		}
	}
	if sb.String() != mixedTypes {
		t.Fatalf("frame types\n got: %s\nwant: %s", sb.String(), mixedTypes)
	}
	if got, err := p.Append(nil, Storage); err != nil || !bytes.Equal(got, mixedStorage(t)) {
		t.Fatalf("storage round trip differs: %v", err)
	}
}

func TestExternalStorageDecode(t *testing.T) {
	d := NewDecoder(Storage)
	defer d.Close()
	pcm, err := d.DecodePacket(nil, mixedStorage(t))
	if err != nil {
		t.Fatal(err)
	}
	// The opencore decoder in ffmpeg is the same fixed-point 3GPP reference, so the output is bit-exact.
	ref := readPCM(t, "mixed.opencore.s16")
	if len(pcm) != len(ref) {
		t.Fatalf("samples: %d, want %d", len(pcm), len(ref))
	}
	for i := range ref {
		if pcm[i] != ref[i] {
			t.Fatalf("first difference at sample %d (frame %d, FT=%c): %d != %d", i, i/PCMFrameSize, mixedTypes[i/PCMFrameSize], pcm[i], ref[i])
		}
	}
	// ffmpeg's native decoder is an independent floating-point implementation; it measured 15.3 dB against opencore.
	if snr := snrDB(readPCM(t, "mixed.ffmpeg.s16"), pcm); snr < 12 {
		t.Fatalf("SNR vs ffmpeg native decoder: %.1f dB", snr)
	}
}

func TestExternalOctetAligned(t *testing.T) {
	var all Packet
	if err := all.Unmarshal(Storage, mixedStorage(t)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		file   string
		frames int
	}{
		{"mixed.ffmpeg-oa.hex", 140}, // ffmpeg does not flush the last partial packet
		{"mixed.gst-oa.hex", 95},
	} {
		t.Run(c.file, func(t *testing.T) {
			var frames []Frame
			for i, payload := range readHexLines(t, c.file) {
				var oa, be Packet
				if err := oa.Unmarshal(RTPOctetAligned, payload); err != nil {
					t.Fatalf("packet %d: %v", i, err)
				}
				if oa.CMR != CMRNoRequest {
					t.Fatalf("packet %d: CMR=%d", i, oa.CMR)
				}
				if got, err := oa.Append(nil, RTPOctetAligned); err != nil || !bytes.Equal(got, payload) {
					t.Fatalf("packet %d: OA round trip differs: %v", i, err)
				}
				bePayload := oaToBE(payload)
				if err := be.Unmarshal(RTPBandwidthEfficient, bePayload); err != nil {
					t.Fatalf("packet %d as BE: %v", i, err)
				}
				checkPacket(t, &be, &oa)
				if got, err := oa.Append(nil, RTPBandwidthEfficient); err != nil || !bytes.Equal(got, bePayload) {
					t.Fatalf("packet %d: BE marshal differs: %v", i, err)
				}
				for _, f := range oa.Frames {
					frames = append(frames, Frame{Type: f.Type, Quality: f.Quality, Data: bytes.Clone(f.Data)})
				}
			}
			if len(frames) != c.frames || !framesEqual(frames, all.Frames[:c.frames]) {
				t.Fatalf("got %d frames, not matching the first %d storage frames", len(frames), c.frames)
			}
		})
	}
}

func TestExternalRTPDecode(t *testing.T) {
	// The same frames in either RTP format decode to the same PCM as the storage file.
	ref := readPCM(t, "mixed.opencore.s16")
	payloads := readHexLines(t, "mixed.ffmpeg-oa.hex")
	for _, format := range []Format{RTPOctetAligned, RTPBandwidthEfficient} {
		t.Run(formatNames[format], func(t *testing.T) {
			d := NewDecoder(format)
			defer d.Close()
			var pcm []int16
			for i, payload := range payloads {
				if format == RTPBandwidthEfficient {
					payload = oaToBE(payload)
				}
				var err error
				if pcm, err = d.DecodePacket(pcm, payload); err != nil {
					t.Fatalf("packet %d: %v", i, err)
				}
			}
			if len(pcm) != 140*PCMFrameSize {
				t.Fatalf("samples: %d, want %d", len(pcm), 140*PCMFrameSize)
			}
			for i := range pcm {
				if pcm[i] != ref[i] {
					t.Fatalf("first difference at sample %d (frame %d)", i, i/PCMFrameSize)
				}
			}
		})
	}
}

func TestStorageFramesToBE(t *testing.T) {
	// The original single-frame vectors: storage and BE carry the same bits.
	for mode, s := range storageFrames {
		st := unhex(s)
		var p, be Packet
		if err := p.Unmarshal(Storage, st); err != nil {
			t.Fatalf("mode %d: %v", mode, err)
		}
		if len(p.Frames) != 1 || p.Frames[0].Type != FrameType(mode) || !bytes.Equal(p.Frames[0].Data, st[1:]) {
			t.Fatalf("mode %d: %s", mode, describe(&p))
		}
		if err := be.Unmarshal(RTPBandwidthEfficient, refBE(CMRNoRequest, p.Frames)); err != nil {
			t.Fatalf("mode %d: %v", mode, err)
		}
		checkPacket(t, &be, &p)
	}
}
