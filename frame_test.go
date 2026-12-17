package amrwb

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

func TestBitIO(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for iter := 0; iter < 2000; iter++ {
		prefix := rng.IntN(13)
		n := rng.IntN(480)
		src := make([]byte, (n+7)/8)
		for i := range src {
			src[i] = byte(rng.Uint32())
		}
		pv := rng.Uint32() & (1<<prefix - 1)
		w := newBitWriter([]byte{0xAA})
		w.write(pv, prefix)
		w.writeBits(src, n)
		out := w.bytes()
		if want := 1 + (prefix+n+7)/8; len(out) != want {
			t.Fatalf("len=%d want %d", len(out), want)
		}
		r := bitReader{b: out}
		if v, ok := r.read(8); !ok || v != 0xAA {
			t.Fatal("initial byte lost")
		}
		if v, ok := r.read(prefix); !ok || v != pv {
			t.Fatalf("prefix %d: %x != %x", prefix, v, pv)
		}
		got := make([]byte, (n+7)/8)
		if !r.readBits(got, n) {
			t.Fatal("readBits failed")
		}
		if n%8 != 0 {
			src[n/8] &= ^byte(0xff >> (n % 8))
		}
		if !bytes.Equal(got, src) {
			t.Fatalf("prefix=%d n=%d mismatch", prefix, n)
		}
		if r.remaining() >= 8 {
			t.Fatalf("remaining %d", r.remaining())
		}
		for r.remaining() > 0 {
			if v, _ := r.read(1); v != 0 {
				t.Fatal("padding not zero")
			}
		}
		if _, ok := r.read(1); ok {
			t.Fatal("read past end")
		}
	}
}
