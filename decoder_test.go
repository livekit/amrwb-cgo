package amrwb

import (
	"encoding/hex"
	"testing"
)

func TestDecodeRTPBandwidthEfficient(t *testing.T) {
	valid, err := hex.DecodeString(frameMode2RTP)
	if err != nil {
		t.Fatal(err)
	}
	aggregated := make([]byte, 122)
	aggregated[0] = 0xfc // CMR=15, F=1, FT=8
	for _, c := range []struct {
		name  string
		data  []byte
		valid bool
	}{
		{"mode 2", valid, true},
		{"no data", []byte{0xf7, 0xc0}, true},
		{"1 byte", []byte{0xf4}, false},
		{"truncated", []byte{0xf4, 0x40, 0x00}, false},
		{"more frames", []byte{0xf4 | 0x08, 0x40, 0x00}, false},
		{"aggregated", aggregated, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := NewDecoder(RTPBandwidthEfficient)
			defer d.Close()
			var dst PCMFrame
			n, err := d.Decode(&dst, c.data)
			if !c.valid {
				if err != ErrInvalidBlock {
					t.Fatalf("expected ErrInvalidBlock, got n=%d err=%v", n, err)
				}
				return
			}
			if err != nil || n != len(c.data) {
				t.Fatalf("unexpected result: n=%d err=%v", n, err)
			}
		})
	}
}
