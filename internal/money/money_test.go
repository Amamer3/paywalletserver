package money

import "testing"

func TestToPesewas(t *testing.T) {
	got, err := ToPesewas("1.00")
	if err != nil || got != 100 {
		t.Fatalf("got %d %v", got, err)
	}
	got, err = ToPesewas("10.55")
	if err != nil || got != 1055 {
		t.Fatalf("got %d %v", got, err)
	}
}

func TestIsValidAmountPesewas(t *testing.T) {
	if !IsValidAmountPesewas(100) || !IsValidAmountPesewas(1_000_000) {
		t.Fatal("bounds should be valid")
	}
	if IsValidAmountPesewas(99) || IsValidAmountPesewas(1_000_001) {
		t.Fatal("out of range should be invalid")
	}
}
