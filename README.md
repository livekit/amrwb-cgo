# AMR-WB encoder and decoder for Go

This package provides CGo bindings for AMR-WB encoder and decoder.
All C source is bundled into the package, so no external dependencies are required.

Decoder is based on [opencore-amr](https://sourceforge.net/projects/opencore-amr/)
and encoder is based on [vo-amrwbenc](https://github.com/mstorsjo/vo-amrwbenc).

The decoder includes a fix in `dec/mime_io.c` for the trailing 1-5 bits of every frame, which the bundled copy dropped.
That also made SID_UPDATE frames read as SID_FIRST.
Upstream opencore-amr 0.1.6 already has the fix; output matches it bit-exactly.

## Payload formats

`Packet.Unmarshal` and `Packet.Append` implement RFC 4867 payloads for the storage format (#5),
and for the bandwidth-efficient (#4.3) and octet-aligned (#4.4) RTP formats.
They handle multiple frames per payload, mixed frame types (speech, SID, SPEECH_LOST, NO_DATA), the Q bit and CMR.
Interleaving, CRC, robust sorting and multi-channel payloads are not supported. They must be negotiated in SDP, so do not offer them.

# License

Apache License 2.0 (see license headers)