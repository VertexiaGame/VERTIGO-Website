package service

import (
	"context"
	"errors"
	"math"

	"vertexia-frontend/backend/models"
)

const (
	TicketsPerVertex  = 10
	MaxVertexExchange = math.MaxInt32 / TicketsPerVertex
)

var (
	ErrCurrencyAmount      = errors.New("Enter a positive whole amount")
	ErrCurrencyDirection   = errors.New("Choose a currency to exchange")
	ErrTicketMultiple      = errors.New("Enter a multiple of 10 Tickets")
	ErrVertexExchangeLimit = errors.New("Enter a smaller amount of Vertices")
)

func (s *UserService) CurrencyLeaders(ctx context.Context) ([]models.CurrencyLeader, error) {
	return s.userRepo.CurrencyLeaders(ctx, TicketsPerVertex)
}

func (s *UserService) IncludedInEconomyReset(ctx context.Context, userID int) (bool, error) {
	return s.userRepo.IncludedInEconomyReset(ctx, userID)
}

func (s *UserService) HasUnwatchedEconomyResetIntro(ctx context.Context, userID int) (bool, error) {
	return s.userRepo.HasUnwatchedEconomyResetIntro(ctx, userID)
}

func (s *UserService) CompleteEconomyResetIntro(ctx context.Context, userID int) error {
	return s.userRepo.CompleteEconomyResetIntro(ctx, userID)
}

func (s *UserService) EconomyResetSummary(ctx context.Context, userID int) (models.EconomyResetSummary, error) {
	totals, err := s.userRepo.EconomyResetTotals(ctx, TicketsPerVertex)
	if err != nil {
		return models.EconomyResetSummary{}, err
	}
	vertices, tickets, specials, err := s.userRepo.EconomyResetWallet(ctx, userID)
	if err != nil {
		return models.EconomyResetSummary{}, err
	}

	summary := models.EconomyResetSummary{
		Vertices: totals.Vertices, Tickets: totals.Tickets, Specials: totals.Specials,
		OwnedSpecials: specials,
	}
	rate := float64(totals.TicketsPerVertex)
	combined := float64(totals.Vertices)*rate + float64(totals.Tickets)
	if combined > 0 {
		summary.CurrencyShare = (float64(vertices)*rate + float64(tickets)) / combined
	}
	return summary, nil
}

func (s *UserService) ExchangeCurrency(ctx context.Context, userID int, from string, amount int64) (int64, error) {
	if amount <= 0 || amount > math.MaxInt32 {
		return 0, ErrCurrencyAmount
	}
	switch from {
	case "vertices":
		if amount > MaxVertexExchange {
			return 0, ErrVertexExchangeLimit
		}
		tickets := amount * TicketsPerVertex
		return tickets, s.userRepo.ExchangeCurrency(ctx, userID, -amount, tickets)
	case "tickets":
		if amount%TicketsPerVertex != 0 {
			return 0, ErrTicketMultiple
		}
		vertices := amount / TicketsPerVertex
		return vertices, s.userRepo.ExchangeCurrency(ctx, userID, vertices, -amount)
	default:
		return 0, ErrCurrencyDirection
	}
}
