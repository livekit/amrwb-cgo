# Test data

All files were generated locally for this repository on 2026-12-16 and are covered by its Apache-2.0 license.
No third-party data is vendored. The generator and exact commands are in the project notes (`cgo-testdata.md`).

| File | What | Produced by | SHA-256 |
|---|---|---|---|
| `mixed.awb` | 150-frame AMR-WB storage file (RFC 4867 #5): all modes 0-8 (5 frames each, cycling), plus SID and NO_DATA from DTX. Signal: harmonic tone with vibrato, near-silence, sweep. | vo-amrwbenc (this repo's `enc`), DTX on | `3ffe380618340eca4417998919bc4a32792bf93dea6c314dbe1b38f6f12c8c15` |
| `mixed.opencore.s16` | Reference decode of `mixed.awb`, s16le 16 kHz mono. Bit-exact reference: opencore is the 3GPP fixed-point decoder. | ffmpeg 9.1 `-c:a libopencore_amrwb` (opencore-amr 0.1.6) | `edf8e0576af05fc300b38d2076b98cbd918007ba7bd96b50eaff63d7e7262509` |
| `mixed.ffmpeg.s16` | Decode of `mixed.awb` by ffmpeg's own floating-point decoder, an independent implementation. 15.3 dB SNR against opencore. | ffmpeg 9.1 `-c:a amrwb` | `67f8d4483d95756df46cbeb620e647381e5f5cf87981162beec955f87c2fa0fb` |
| `mixed.ffmpeg-oa.hex` | Octet-aligned RTP payloads (hex, one per line) of `mixed.awb`: 4 packets of 35 frames (140 frames). ffmpeg does not send the last 10 frames. | ffmpeg 9.1 RTP muxer, `-c copy -f rtp` | `71c82b7f542c0002cc09f0d1dcd2908bf35b7984767b7a1290ee4fdd6e3b75d4` |
| `mixed.gst-oa.hex` | Octet-aligned single-frame RTP payloads of the first 95 frames of `mixed.awb`. The pipeline stops at the first NO_DATA frame. | GStreamer 1.28.9 `amrparse ! rtpamrpay` | `983fe2e01ab4f7a9be37d12c5c0db3f7d45eb56d7276066fb6ae9257264e075f` |

`fuzz/` holds fuzz corpus entries, if any; Go writes failing inputs there.
