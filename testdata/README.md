# Test data

All files were generated locally for this repository on 2026-12-16 and are covered by its Apache-2.0 license.
No third-party data is vendored. The generators and exact commands are in the project notes (`cgo-testdata.md`).

Files named `*.3gpp*` were produced by the 3GPP TS 26.173 reference C code (`26173-j00.zip`, code labelled 15.1.0),
built locally from the 3GPP archive; the build reproduces all of 3GPP's own conformance vectors bit-exactly.
3GPP's code and vectors are not redistributed here: these files are the reference tools' output for *our own* input
(our PCM or our bitstreams), so they are our data.

| File | What | Produced by | SHA-256 |
|---|---|---|---|
| `mixed.awb` | 150-frame AMR-WB storage file (RFC 4867 #5): all modes 0-8 (5 frames each, cycling), plus SID and NO_DATA from DTX. Signal: harmonic tone with vibrato, near-silence, sweep. | vo-amrwbenc (this repo's `enc`), DTX on | `3ffe380618340eca4417998919bc4a32792bf93dea6c314dbe1b38f6f12c8c15` |
| `mixed.opencore.s16` | Reference decode of `mixed.awb`, s16le 16 kHz mono. Bit-exact reference: opencore is the 3GPP fixed-point decoder. | ffmpeg 9.1 `-c:a libopencore_amrwb` (opencore-amr 0.1.6) | `edf8e0576af05fc300b38d2076b98cbd918007ba7bd96b50eaff63d7e7262509` |
| `mixed.ffmpeg.s16` | Decode of `mixed.awb` by ffmpeg's own floating-point decoder, an independent implementation. 15.3 dB SNR against opencore. | ffmpeg 9.1 `-c:a amrwb` | `67f8d4483d95756df46cbeb620e647381e5f5cf87981162beec955f87c2fa0fb` |
| `mixed.ffmpeg-oa.hex` | Octet-aligned RTP payloads (hex, one per line) of `mixed.awb`: 4 packets of 35 frames (140 frames). ffmpeg does not send the last 10 frames. | ffmpeg 9.1 RTP muxer, `-c copy -f rtp` | `71c82b7f542c0002cc09f0d1dcd2908bf35b7984767b7a1290ee4fdd6e3b75d4` |
| `mixed.gst-oa.hex` | Octet-aligned single-frame RTP payloads of the first 95 frames of `mixed.awb`. The pipeline stops at the first NO_DATA frame. | GStreamer 1.28.9 `amrparse ! rtpamrpay` | `983fe2e01ab4f7a9be37d12c5c0db3f7d45eb56d7276066fb6ae9257264e075f` |
| `mixed.3gpp-enc.awb` | 150-frame storage file from the **3GPP reference encoder** (independent of vo-amrwbenc): input `mixed.opencore.s16`, DTX on, modes 8 down to 0 (5 frames each, cycling) via `-modefile`. Has speech in all modes, SID and NO_DATA. | 3GPP `coder -dtx -mime -modefile` | `9ca74fa3126712af555d57b41bdb1ba9d8688b380fe796b625e1534c9f39aff2` |
| `mixed.3gpp-enc.3gpp.s16` | 3GPP reference decode of `mixed.3gpp-enc.awb`. | 3GPP `decoder -mime` | `87f8fa5a290ac9a8c6735c7cc22a9907d90416411a2cf51168d4d66621b18220` |
| `mixed.reenc.awb` | Our encoder on the same input and schedule as `mixed.3gpp-enc.awb`. Not bit-exact with the 3GPP encoder from frame 110 on (see notes). | vo-amrwbenc as vendored from AOSP (`enc`), DTX on | `9451876b59896ca832df974ac2fddbde8ff2892273152239cfe46bdc8f18f45c` |
| `mixed.reenc.3gpp.s16` | 3GPP reference decode of `mixed.reenc.awb`. | 3GPP `decoder -mime` | `5e499244b2e8be611baf4ba086a6becf2d2632e4763e2b397fcca45e48dac063` |
| `sat-round.awb` | 30 frames, 8.85k, our encoder; hits opencore's non-saturating `amr_wb_round` in `agc2` at frame 15. | vo-amrwbenc (`enc`), seeded generator | `3ec001a2c0b65cf857f37e439528a262d331f8ca7c48cbc2c33b210d8f6253b0` |
| `sat-round.3gpp.s16` | 3GPP reference decode of `sat-round.awb`. | 3GPP `decoder -mime` | `84f68a70a6a1dc9b290eb81a327386282aab1d96f4048aa8fb496bf29f41dbc4` |
| `sat-clip-6k60.awb` | 30 frames, 6.60k, our encoder on clipped input; hits opencore's non-saturating `Pred_lt4` and the negative shift in `agc2`. | vo-amrwbenc (`enc`), seeded generator | `405acec74fa0e5dc6fc29bb8d6ec0469462f033a4dccdf621a0058687f2073ad` |
| `sat-clip-6k60.3gpp.s16` | 3GPP reference decode of `sat-clip-6k60.awb`. | 3GPP `decoder -mime` | `9e9c1076cb2e6551e2b1587e7cc375f6fc9be574785b85597232d2588916321c` |
| `sat-clip-23k85.awb` | 20 frames, 23.85k, our encoder on clipped input; hits opencore's non-saturating `Pred_lt4`. | vo-amrwbenc (`enc`), seeded generator | `9692fb93387a437edd0ee282f4f64bc961b88e6a99ff87302256b24beb5ca6b7` |
| `sat-clip-23k85.3gpp.s16` | 3GPP reference decode of `sat-clip-23k85.awb`. | 3GPP `decoder -mime` | `a00c65ac85883e933160a3dbfba94cdee8cc737b9dc2675e1dc156cf697fdfd6` |

The 3GPP decoder's output for `mixed.awb` is byte-identical to `mixed.opencore.s16`, so that file doubles as the
3GPP reference decode of our encoder's `mixed.awb`.

## External data (not vendored)

`external/fetch.sh` downloads these into `external/` (gitignored), pinned by SHA-256. Tests that need them skip when absent.

| Path | Source | License | Use |
|---|---|---|---|
| `3gpp/26173-j00.zip` (`738251c4fba4aee33f7af856752d3081a3f54b20d1b977c2e04096ce0bb9ce4c`), extracted `tst_m*.cod`, `tst_m*.out`, `mime_io.tab` | https://www.3gpp.org/ftp/Specs/archive/26_series/26.173/ | 3GPP/ETSI copyright, no redistribution grant | Decoder conformance vectors, bit-exact. |
| `aosp/AmrwbDecoderTest-2.0.zip` (`95f7715a3d6b8118335292096e583ac35b8f08e69d54ddacf5885d3c71e2bce3`) | https://dl.google.com/android-unittest/media/frameworks/av/media/module/codecs/amrwb/dec/test/ | none stated in the zip (AOSP test resource; audio is Big Buck Bunny, CC-BY 3.0 Blender Foundation) | Five real-audio streams; checked against pinned 3GPP decode hashes. |
| `fate/*.awb` (10 files, hashes in `fetch.sh`) | https://fate-suite.ffmpeg.org/amrwb/ | none stated | 3GP files, one mode each; checked against pinned 3GPP decode hashes. |
| `wireshark/amr-bw-efficient.pcap` (`b4f659ab054d2514658d8a78e08b6bb0ba82ac771cbf02ebc956eff49efb6ee5`) | Wireshark issue #17608 attachment | none stated | One bandwidth-efficient packet from a real IMS call. |
| `wireshark/amr-synthetic-sample.pcapng` (`70a3ff13480e418febde96d13e32c1d638628dc2625195b9e1ffc12ba4b600a1`) | Wireshark issue #21620 attachment | none stated | Synthetic BE streams, 1 and 3 frames per packet, with SID/NO_DATA. |

`fuzz/` holds fuzz corpus entries, if any; Go writes failing inputs there.
