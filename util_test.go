package goluacjson

import (
	"testing"

	rt "github.com/arnodel/golua/runtime"
)

func TestMaxNumericIndexEmptyTable(t *testing.T) {
	if got := maxNumericIndex(rt.NewTable()); got != 0 {
		t.Fatalf("maxNumericIndex(empty) = %d, want 0", got)
	}
}

func TestValueKeyDistinguishesIntegerKeys(t *testing.T) {
	if left, right := valueKey(rt.IntValue(1)), valueKey(rt.IntValue(2)); left == right {
		t.Fatalf("valueKey should distinguish integer keys, got %q for both", left)
	}
}

func TestCompareNumbersHandlesIntegers(t *testing.T) {
	if !compareNumbers(rt.IntValue(42), rt.IntValue(42)) {
		t.Fatalf("compareNumbers should treat identical integers as equal")
	}
	if compareNumbers(rt.IntValue(42), rt.IntValue(7)) {
		t.Fatalf("compareNumbers should distinguish different integers")
	}
}
