#!/bin/sh
# Downloads third-party AMR-WB test data that may not be vendored (see ../README.md).
# Tests that need these files skip when they are absent. Needs curl, unzip and sha256sum.
set -eu
cd "$(dirname "$0")"

get() { # url file sha256
	mkdir -p "$(dirname "$2")"
	if ! echo "$3  $2" | sha256sum -c --status 2>/dev/null; then
		curl -fsSL -o "$2" "$1"
		echo "$3  $2" | sha256sum -c
	fi
}

# 3GPP TS 26.173 (AMR-WB fixed-point C code), Rel-19 package; holds the conformance vectors and MIME sort tables.
get https://www.3gpp.org/ftp/Specs/archive/26_series/26.173/26173-j00.zip 3gpp/26173-j00.zip \
	738251c4fba4aee33f7af856752d3081a3f54b20d1b977c2e04096ce0bb9ce4c
unzip -oq 3gpp/26173-j00.zip 26173-i00_ANSI-C_source_code.zip -d 3gpp
unzip -ojq 3gpp/26173-i00_ANSI-C_source_code.zip 'testv/tst_m*' c-code/mime_io.tab -d 3gpp
rm 3gpp/26173-i00_ANSI-C_source_code.zip

# AOSP AmrwbDecoderTest resources (frameworks/av/media/module/codecs/amrwb/dec/test/README.md).
get https://dl.google.com/android-unittest/media/frameworks/av/media/module/codecs/amrwb/dec/test/AmrwbDecoderTest-2.0.zip \
	aosp/AmrwbDecoderTest-2.0.zip 95f7715a3d6b8118335292096e583ac35b8f08e69d54ddacf5885d3c71e2bce3
unzip -ojq aosp/AmrwbDecoderTest-2.0.zip -d aosp

# ffmpeg FATE suite, amrwb/ (3GP files).
while read -r sum name; do
	get "https://fate-suite.ffmpeg.org/amrwb/$name" "fate/$name" "$sum"
done <<'LIST'
f6bfc6d26c2ea3738e2a3213374a916b3ae1e66fb3612b5d4589a9b42df57826 deus-23k85.awb
c7900726fea05cf439a913d13d1f185885758796b8ed90ab5d629e040d0a5d9d seed-12k65.awb
263d66604bc7fb81451ce22688d5503bb47ec5729e6eb14546d9bf5f937570f8 seed-14k25.awb
e24ea4534c4654fd3302620c592a1408e8f48877d352823b0ee52e0b4940c6bb seed-15k85.awb
de98f20055969d8302418347c9b5e2e7d0179a15aef8774176c4bd984461fc3c seed-18k25.awb
36ddfeb4eec6e6e54f97e6707f1a7e309835f206d34a3fc58b5d1d296f0c4e26 seed-19k85.awb
9161cb45bbd3d682ea0d8c8fd0cb4f90c57ed5ee17d882dcc03d8b856b645015 seed-23k05.awb
259a46a93139ea8e80d18acd53798dd4d1bd4c7cb66965e93a853862343a1381 seed-23k85.awb
5cd9696ce3b0df137c5c53f02392c3a9ee2ef0a614908d12f93c33fefa21b92f seed-6k60.awb
7a6709e789e5f5f955134aacab8808b1dd761a6b872e1d867016958fd65151ea seed-8k85.awb
LIST

# Wireshark issue attachments: #17608 (one real IMS bandwidth-efficient packet) and #21620 (synthetic BE streams).
get https://gitlab.com/-/project/7898047/uploads/acaafe4de94fd238ffea3df5298beb37/amr-bw-efficient.pcap \
	wireshark/amr-bw-efficient.pcap b4f659ab054d2514658d8a78e08b6bb0ba82ac771cbf02ebc956eff49efb6ee5
get https://gitlab.com/-/project/7898047/uploads/5808d4cdc90effb3ea21567089096a1f/amr-synthetic-sample.pcapng \
	wireshark/amr-synthetic-sample.pcapng 70a3ff13480e418febde96d13e32c1d638628dc2625195b9e1ffc12ba4b600a1
