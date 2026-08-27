package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"stocky-backend-assignment/internal/services"
)

type PortfolioHandler struct {
	portfolioService *services.PortfolioService
	logger           *logrus.Logger
}

func NewPortfolioHandler(
	portfolioService *services.PortfolioService,
	logger *logrus.Logger,
) *PortfolioHandler {
	return &PortfolioHandler{
		portfolioService: portfolioService,
		logger:           logger,
	}
}

func nowInIST() time.Time {
	ist := time.FixedZone("IST", 5*60*60+30*60)
	return time.Now().In(ist)
}

func (h *PortfolioHandler) GetTodayStocks(c *gin.Context) {
	userID := c.Param("userId")

	rewards, err := h.portfolioService.GetTodayRewards(c.Request.Context(), userID, nowInIST())
	if err != nil {
		h.handlePortfolioError(c, err, "failed to get today's stock rewards")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id": userID,
		"stocks":  rewards,
	})
}

func (h *PortfolioHandler) GetHistoricalINR(c *gin.Context) {
	userID := c.Param("userId")

	history, err := h.portfolioService.GetHistoricalINR(c.Request.Context(), userID, nowInIST())
	if err != nil {
		h.handlePortfolioError(c, err, "failed to get historical INR valuation")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id": userID,
		"history": history,
	})
}

func (h *PortfolioHandler) GetPortfolio(c *gin.Context) {
	userID := c.Param("userId")

	portfolio, err := h.portfolioService.GetPortfolio(c.Request.Context(), userID, nowInIST())
	if err != nil {
		h.handlePortfolioError(c, err, "failed to get portfolio")
		return
	}

	c.JSON(http.StatusOK, portfolio)
}

func (h *PortfolioHandler) GetStats(c *gin.Context) {
	userID := c.Param("userId")

	stats, err := h.portfolioService.GetStats(c.Request.Context(), userID, nowInIST())
	if err != nil {
		h.handlePortfolioError(c, err, "failed to get stats")
		return
	}

	c.JSON(http.StatusOK, stats)
}

func (h *PortfolioHandler) handlePortfolioError(
	c *gin.Context,
	err error,
	defaultMessage string,
) {
	switch {
	case errors.Is(err, services.ErrInvalidUserID):
		respondError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrUserDoesNotExist):
		respondError(c, http.StatusNotFound, err.Error())
	default:
		h.logger.WithError(err).Error(defaultMessage)
		respondError(c, http.StatusInternalServerError, defaultMessage)
	}
}
