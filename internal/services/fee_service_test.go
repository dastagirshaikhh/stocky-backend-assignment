package services

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestCalculateFees(t *testing.T) {
	purchaseValue := decimal.NewFromInt(10000)

	fees := CalculateFees(purchaseValue)

	expectedBrokerage := decimal.NewFromInt(10)
	expectedSTT := decimal.NewFromInt(10)
	expectedGST := decimal.NewFromFloat(1.8)
	expectedTotal := decimal.NewFromFloat(21.8)

	if !fees.Brokerage.Equal(expectedBrokerage) {
		t.Fatalf(
			"expected brokerage %s, got %s",
			expectedBrokerage,
			fees.Brokerage,
		)
	}

	if !fees.STT.Equal(expectedSTT) {
		t.Fatalf(
			"expected STT %s, got %s",
			expectedSTT,
			fees.STT,
		)
	}

	if !fees.GST.Equal(expectedGST) {
		t.Fatalf(
			"expected GST %s, got %s",
			expectedGST,
			fees.GST,
		)
	}

	if !fees.Total.Equal(expectedTotal) {
		t.Fatalf(
			"expected total fees %s, got %s",
			expectedTotal,
			fees.Total,
		)
	}
}
