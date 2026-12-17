// Package amrwb implements AMR-WB audio codec encoding and decoding.
package amrwb

const (
	Magic        = "#!AMR-WB\n" // File magic for AMR-WB, as described in RFC 4867 #5.1.
	PCMFrameSize = 320          // PCM frame size at 16kHz
	FrameSizeMax = 61           // max encoded AMR-WB block size
)

// Format represent the variation of the encoding/decoding format for AMR-WB.
type Format int

const (
	// Storage format for AMR-WB. See RFC 4867 #5
	Storage = Format(iota)
	// RTPBandwidthEfficient is a bandwidth-efficient AMR-WB format for RTP payloads. See RFC 4867 #4.3
	RTPBandwidthEfficient
	// RTPOctetAligned is an octet-aligned AMR-WB format for RTP payloads (without interleaving). See RFC 4867 #4.4
	RTPOctetAligned
)

type PCMFrame = [PCMFrameSize]int16

// BlockSize returns size of the first AMR-WB block in file data, as described in RFC 4867 #5.3.
// This function is not suitable for use in parsing of AMR-WB RTP payload, as it uses a different format.
func BlockSize(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	ft := FrameType((data[0] >> 3) & 0x0f)
	if !ft.Valid() {
		return -1
	}
	n := 1 + ft.Bytes()
	if n > len(data) {
		return -1
	}
	return n
}

// Blocks counts the number of AMR-WB blocks in file data, as described in RFC 4867 #5.3.
// See BlockSize for details.
func Blocks(data []byte) (sz, cnt int) {
	for len(data) > 0 {
		n := BlockSize(data)
		if n <= 0 {
			break
		}
		sz += n
		cnt++
		data = data[n:]
	}
	return
}
