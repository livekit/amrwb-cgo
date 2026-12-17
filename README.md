# AMR-WB encoder and decoder for Go

This package provides CGo bindings for AMR-WB encoder and decoder.
All C source is bundled into the package, so no external dependencies are required.

## C sources

Both codecs are vendored from AOSP, `platform/frameworks/av` at `main`, commit `e2f098935447ca4945946de5cb69db843fe3f003` (fetched 2026-12-16).
AOSP is the maintained upstream of both code bases and carries security and overflow fixes that the standalone releases lack.
To update, copy the files again from those paths, then reapply the local changes listed below. Each change is marked with a `LiveKit:` comment.

Decoder (`dec/`): from `media/module/codecs/amrwb/dec/src`, the PacketVideo decoder that [opencore-amr](https://sourceforge.net/projects/opencore-amr/) also ships.
- `wrapper.c`, `dec_if.h`, `if_rom.h`, `oscl_*.h`, `pvamrwbdecoder_api.h`, `pvgsmamrdecoderinterface.h`: from opencore-amr 0.1.6, which provides the `D_IF_*` API. `wrapper.c` passes the Q bit through instead of hard-coding `quality = 1`, and uses AOSP's `RX_State_wb` type.
- `mime_io.c`: unpacking of the trailing 1-5 bits of each frame. Taken from opencore-amr 0.1.4+; AOSP still drops these bits.
- `agc2_amr_wb.c`, `pred_lt4.c`: saturate as the 3GPP reference (TS 26.173) does. Neither AOSP nor opencore-amr has these fixes. Without them, loud or clipped input produces full-scale clicks.

Encoder (`enc/`): from `media/module/codecs/amrwb/enc`, which is [vo-amrwbenc](https://github.com/mstorsjo/vo-amrwbenc).
- `typedefs.h`, `wrapper.c`, `enc_if.h`, `cmnMemory.*`, `vo*.h`: from vo-amrwbenc 0.1.3. Its `typedefs.h` renames globals with a `voAWB_` prefix, so the encoder can be linked next to the decoder.
- `log/log.h`: a no-op stub for Android's liblog, which AOSP's bounds checks call.
- `cgo.go` adds `-Wno-attributes`, because GCC doesn't know clang's `no_sanitize("integer")`.

The tests check the decoder bit-exact against the 3GPP reference decoder, including all 3GPP conformance vectors; `testdata/external/fetch.sh` downloads them.
The encoder is not bit-exact with the 3GPP reference encoder, but everything it produces decodes identically in both decoders.

## Payload formats

`Packet.Unmarshal` and `Packet.Append` implement RFC 4867 payloads for the storage format (#5),
and for the bandwidth-efficient (#4.3) and octet-aligned (#4.4) RTP formats.
They handle multiple frames per payload, mixed frame types (speech, SID, SPEECH_LOST, NO_DATA), the Q bit and CMR.
Interleaving, CRC, robust sorting and multi-channel payloads are not supported. They must be negotiated in SDP, so do not offer them.

# License

Apache License 2.0 (see license headers).
All vendored C carries Apache-2.0 headers: PacketVideo (decoder), VisualOn (encoder), Martin Storsjo (opencore-amr and vo-amrwbenc wrappers) and the Android Open Source Project.
The decoder's 3GPP-derived portions state that 3GPP granted permission to distribute them under these terms.

Apache-2.0's patent grant covers only the contributors' own patents.
AMR-WB (3GPP TS 26.171-26.204, ITU-T G.722.2) was covered by third-party standard-essential patents, licensed through the VoiceAge AMR-WB patent pool (VoiceAge, Ericsson, Nokia, Orange).
AOSP ships this code with an explicit notice that it grants no patent rights.
VoiceAge's patent portfolio lists 2024 as the last expiry year of its own AMR-WB patent families.