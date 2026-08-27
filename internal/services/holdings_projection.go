package services

import (
	"fmt"
	"sort"
	"time"

	"github.com/shopspring/decimal"

	"stocky-backend-assignment/internal/models"
)

type valuationOutcome struct {
	total             *string
	status            string
	unavailableReason *string
	holdings          []models.PortfolioHolding
}

type projectionItem struct {
	kind       string
	occurredAt time.Time
	event      *models.HoldingEvent
	action     *models.CorporateAction
}

func projectHoldingsAsOf(
	events []models.HoldingEvent,
	actions []models.CorporateAction,
	asOf time.Time,
) (map[string]decimal.Decimal, error) {
	items := make([]projectionItem, 0, len(events)+len(actions))

	for idx := range events {
		if events[idx].OccurredAt.After(asOf) {
			continue
		}

		items = append(items, projectionItem{
			kind:       "event",
			occurredAt: events[idx].OccurredAt,
			event:      &events[idx],
		})
	}

	for idx := range actions {
		if actions[idx].EffectiveAt.After(asOf) {
			continue
		}

		items = append(items, projectionItem{
			kind:       "action",
			occurredAt: actions[idx].EffectiveAt,
			action:     &actions[idx],
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].occurredAt.Equal(items[j].occurredAt) {
			return items[i].kind < items[j].kind
		}

		return items[i].occurredAt.Before(items[j].occurredAt)
	})

	holdings := make(map[string]decimal.Decimal)

	for _, item := range items {
		if item.kind == "action" {
			applyCorporateAction(holdings, *item.action)
			continue
		}

		delta, err := decimal.NewFromString(item.event.QuantityDelta)
		if err != nil {
			return nil, fmt.Errorf("invalid holding event quantity: %w", err)
		}

		next := holdings[item.event.StockSymbol].Add(delta)
		if next.IsNegative() {
			return nil, fmt.Errorf("holding for %s would become negative", item.event.StockSymbol)
		}

		if next.IsZero() {
			delete(holdings, item.event.StockSymbol)
			continue
		}

		holdings[item.event.StockSymbol] = next
	}

	return holdings, nil
}

func applyCorporateAction(
	holdings map[string]decimal.Decimal,
	action models.CorporateAction,
) {
	currentQuantity, exists := holdings[action.StockSymbol]
	if !exists || currentQuantity.IsZero() {
		return
	}

	numerator := decimal.RequireFromString(action.RatioNumerator)
	denominator := decimal.RequireFromString(action.RatioDenominator)
	updatedQuantity := currentQuantity.Mul(numerator).Div(denominator)

	switch action.ActionType {
	case "SPLIT":
		if updatedQuantity.IsZero() {
			delete(holdings, action.StockSymbol)
			return
		}

		holdings[action.StockSymbol] = updatedQuantity
	case "MERGER":
		delete(holdings, action.StockSymbol)
		if action.TargetSymbol == nil || updatedQuantity.IsZero() {
			return
		}

		holdings[*action.TargetSymbol] = holdings[*action.TargetSymbol].Add(updatedQuantity)
	case "DELISTING":
		holdings[action.StockSymbol] = updatedQuantity
	}
}

func transformQuantityThroughActions(
	stockSymbol string,
	quantity decimal.Decimal,
	start time.Time,
	end time.Time,
	actions []models.CorporateAction,
) (string, decimal.Decimal, error) {
	currentSymbol := stockSymbol
	currentQuantity := quantity

	for _, action := range actions {
		if !action.EffectiveAt.After(start) || action.EffectiveAt.After(end) {
			continue
		}

		if action.StockSymbol != currentSymbol {
			continue
		}

		numerator, err := decimal.NewFromString(action.RatioNumerator)
		if err != nil {
			return "", decimal.Zero, fmt.Errorf("invalid ratio numerator: %w", err)
		}

		denominator, err := decimal.NewFromString(action.RatioDenominator)
		if err != nil {
			return "", decimal.Zero, fmt.Errorf("invalid ratio denominator: %w", err)
		}

		currentQuantity = currentQuantity.Mul(numerator).Div(denominator)

		if action.ActionType == "MERGER" && action.TargetSymbol != nil {
			currentSymbol = *action.TargetSymbol
		}
	}

	return currentSymbol, currentQuantity, nil
}
