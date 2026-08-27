package main

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"stocky-backend-assignment/internal/config"
	"stocky-backend-assignment/internal/database"
	"stocky-backend-assignment/internal/handlers"
	"stocky-backend-assignment/internal/repository"
	"stocky-backend-assignment/internal/services"
)

func main() {
	logger := logrus.New()
	logger.SetFormatter(&logrus.JSONFormatter{})

	cfg := config.Load()
	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		logger.WithError(err).Fatal("failed to connect to database")
	}
	defer db.Close()

	priceStaleAfter := time.Duration(cfg.PriceStaleAfterMinutes) * time.Minute

	rewardRepository := repository.NewRewardRepository(db)
	ledgerRepository := repository.NewLedgerRepository()
	portfolioRepository := repository.NewPortfolioRepository(db)
	priceRepository := repository.NewPriceRepository(db)

	priceService := services.NewPriceService()
	rewardService := services.NewRewardService(db, rewardRepository, ledgerRepository, priceService)
	portfolioService := services.NewPortfolioService(portfolioRepository, priceRepository, priceStaleAfter)
	priceUpdater := services.NewPriceUpdater(priceService, priceRepository, logger, priceStaleAfter)

	updaterDone := make(chan struct{})
	go func() {
		defer close(updaterDone)
		priceUpdater.Start(rootCtx)
	}()

	rewardHandler := handlers.NewRewardHandler(rewardService, logger)
	portfolioHandler := handlers.NewPortfolioHandler(portfolioService, logger)

	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":   "ok",
			"database": "connected",
		})
	})

	router.POST("/reward", rewardHandler.CreateReward)
	router.POST("/reward-adjustment", rewardHandler.CreateRewardAdjustment)
	router.GET("/today-stocks/:userId", portfolioHandler.GetTodayStocks)
	router.GET("/historical-inr/:userId", portfolioHandler.GetHistoricalINR)
	router.GET("/portfolio/:userId", portfolioHandler.GetPortfolio)
	router.GET("/stats/:userId", portfolioHandler.GetStats)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.WithFields(logrus.Fields{
			"port":                      cfg.Port,
			"price_stale_after_minutes": cfg.PriceStaleAfterMinutes,
		}).Info("starting Stocky API")

		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.WithError(err).Fatal("failed to start server")
		}
	}()

	<-rootCtx.Done()
	logger.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.WithError(err).Error("failed to shut down HTTP server cleanly")
	}

	stop()
	<-updaterDone
	logger.Info("application stopped")
}
