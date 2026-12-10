package auth

import "testing"

func TestEncryptDecryptSecret(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	plain := "JBSWY3DPEHPK3PXP"
	enc, err := EncryptSecret(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecryptSecret(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if got != plain {
		t.Fatalf("got %q", got)
	}
}
