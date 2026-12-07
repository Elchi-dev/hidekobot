package secret

import (
	"bytes"
	"testing"
)

func TestSealOpen(t *testing.T) {
	b, err := New(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := b.Seal("bot access", []byte("token-123"))
	got, err := b.Open("bot access", s)
	if err != nil || string(got) != "token-123" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := b.Open("channel access", s); err == nil {
		t.Fatal("opened with the wrong purpose")
	}
	s[len(s)-1] ^= 1
	if _, err := b.Open("bot access", s); err == nil {
		t.Fatal("opened a tampered value")
	}
	if bytes.Equal(b.Seal("x", []byte("a")), b.Seal("x", []byte("a"))) {
		t.Fatal("nonces repeat")
	}
}

func TestKeyLength(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Fatal("accepted a short key")
	}
}
