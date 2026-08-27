package services

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func TestDecimalPolicyValidationAndRounding(t *testing.T) {
	if err := validateQuantity(decimal.RequireFromString("0.000001")); err != nil {
		t.Fatalf("expected small fractional quantity to be valid, got %v", err)
	}

	if err := validateQuantity(decimal.RequireFromString("1.1234567")); !errors.Is(err, ErrInvalidQuantityPrecision) {
		t.Fatalf("expected precision error, got %v", err)
	}

	fees := CalculateFees(decimal.RequireFromString("1234.5678"))
	if formatINR(fees.Total) != "2.6914" {
		t.Fatalf("expected rounded fee total 2.6914, got %s", formatINR(fees.Total))
	}

	if got := formatINR(decimal.RequireFromString("10.00005")); got != "10.0000" {
		t.Fatalf("expected bankers rounding to 10.0000, got %s", got)
	}
}
