package services

import (
	"fmt"

	"github.com/shopspring/decimal"
)

const (
	quantityScale = int32(6)
	inrScale      = int32(4)
)

var (
	maxQuantityValue = decimal.RequireFromString("999999999999.999999")
	maxINRValue      = decimal.RequireFromString("99999999999999.9999")
)

func parseQuantity(value string) (decimal.Decimal, error) {
	quantity, err := decimal.NewFromString(value)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid quantity: %w", err)
	}

	return quantity, nil
}

func validateQuantity(quantity decimal.Decimal) error {
	if quantity.LessThanOrEqual(decimal.Zero) {
		return ErrInvalidQuantity
	}

	if quantity.Exponent() < -quantityScale {
		return ErrInvalidQuantityPrecision
	}

	if quantity.Abs().GreaterThan(maxQuantityValue) {
		return ErrQuantityOutOfRange
	}

	return nil
}

func roundQuantity(quantity decimal.Decimal) decimal.Decimal {
	return quantity.RoundBank(quantityScale)
}

func formatQuantity(quantity decimal.Decimal) string {
	return roundQuantity(quantity).StringFixed(quantityScale)
}

func validateINR(amount decimal.Decimal) error {
	if amount.LessThan(decimal.Zero) {
		return ErrInvalidINRAmount
	}

	if amount.Exponent() < -inrScale {
		return ErrINROutOfRange
	}

	if amount.Abs().GreaterThan(maxINRValue) {
		return ErrINROutOfRange
	}

	return nil
}

func roundINR(amount decimal.Decimal) decimal.Decimal {
	return amount.RoundBank(inrScale)
}

func formatINR(amount decimal.Decimal) string {
	return roundINR(amount).StringFixed(inrScale)
}
