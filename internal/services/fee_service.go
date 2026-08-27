package services

import "github.com/shopspring/decimal"

type FeeBreakdown struct {
	Brokerage decimal.Decimal
	STT       decimal.Decimal
	GST       decimal.Decimal
	Total     decimal.Decimal
}

func CalculateFees(purchaseValue decimal.Decimal) FeeBreakdown {
	brokerageRate := decimal.RequireFromString("0.001")
	sttRate := decimal.RequireFromString("0.001")
	gstRate := decimal.RequireFromString("0.18")

	brokerage := purchaseValue.Mul(brokerageRate)
	stt := purchaseValue.Mul(sttRate)
	gst := brokerage.Mul(gstRate)

	total := brokerage.Add(stt).Add(gst)

	return FeeBreakdown{
		Brokerage: brokerage,
		STT:       stt,
		GST:       gst,
		Total:     total,
	}
}
