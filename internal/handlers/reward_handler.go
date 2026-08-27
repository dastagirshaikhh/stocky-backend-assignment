package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"stocky-backend-assignment/internal/models"
	"stocky-backend-assignment/internal/services"
)

type RewardHandler struct {
	rewardService *services.RewardService
	logger        *logrus.Logger
}

func NewRewardHandler(
	rewardService *services.RewardService,
	logger *logrus.Logger,
) *RewardHandler {
	return &RewardHandler{
		rewardService: rewardService,
		logger:        logger,
	}
}

func (h *RewardHandler) CreateReward(c *gin.Context) {
	var request models.CreateRewardRequest

	if err := c.ShouldBindJSON(&request); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	reward, err := h.rewardService.CreateReward(c.Request.Context(), request)
	if err != nil {
		h.handleRewardError(c, err, "failed to create reward")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "reward created successfully",
		"reward":  reward,
	})
}

func (h *RewardHandler) CreateRewardAdjustment(c *gin.Context) {
	var request models.CreateRewardAdjustmentRequest

	if err := c.ShouldBindJSON(&request); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	adjustment, err := h.rewardService.CreateRewardAdjustment(c.Request.Context(), request)
	if err != nil {
		h.handleRewardError(c, err, "failed to create reward adjustment")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":    "reward adjustment created successfully",
		"adjustment": adjustment,
	})
}

func (h *RewardHandler) handleRewardError(
	c *gin.Context,
	err error,
	defaultMessage string,
) {
	switch {
	case errors.Is(err, services.ErrInvalidUserID),
		errors.Is(err, services.ErrInvalidRewardID),
		errors.Is(err, services.ErrInvalidStockSymbol),
		errors.Is(err, services.ErrInvalidQuantity),
		errors.Is(err, services.ErrInvalidQuantityPrecision),
		errors.Is(err, services.ErrQuantityOutOfRange),
		errors.Is(err, services.ErrInvalidRewardTime),
		errors.Is(err, services.ErrInvalidAdjustmentTime),
		errors.Is(err, services.ErrInvalidIdempotencyKey),
		errors.Is(err, services.ErrInvalidAdjustmentReason):
		respondError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrUserDoesNotExist),
		errors.Is(err, services.ErrStockDoesNotExist),
		errors.Is(err, services.ErrRewardDoesNotExist):
		respondError(c, http.StatusNotFound, err.Error())
	case errors.Is(err, services.ErrAdjustmentExceedsReward),
		errors.Is(err, services.ErrIdempotencyConflict):
		respondError(c, http.StatusConflict, err.Error())
	default:
		h.logger.WithError(err).Error(defaultMessage)
		respondError(c, http.StatusInternalServerError, defaultMessage)
	}
}

func respondError(c *gin.Context, statusCode int, message string) {
	c.JSON(statusCode, gin.H{
		"error": message,
	})
}
