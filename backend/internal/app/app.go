// Package app собирает приложение: репозитории → сервисы → обработчики → маршруты.
package app

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/config"
	"github.com/tkachevamaria/petmatch/backend/internal/handlers"
	"github.com/tkachevamaria/petmatch/backend/internal/openapi"
	"github.com/tkachevamaria/petmatch/backend/internal/repository"
	"github.com/tkachevamaria/petmatch/backend/internal/seed"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
	"github.com/tkachevamaria/petmatch/backend/internal/storage"
)

// New создаёт HTTP-обработчик всего API.
func New(cfg config.Config, db *sql.DB) (http.Handler, error) {
	// --- хранилище фото: S3, если заданы ключи, иначе локальный диск ---
	var photoStorage service.PhotoStorage
	if cfg.UseS3() {
		photoStorage = storage.NewS3(cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3Bucket)
		log.Println("photo storage: Yandex Object Storage, bucket", cfg.S3Bucket)
	} else {
		local, err := storage.NewLocal(cfg.UploadDir)
		if err != nil {
			return nil, err
		}
		photoStorage = local
		log.Println("photo storage: local dir", cfg.UploadDir)
	}

	// --- репозитории ---
	accountRepo := repository.NewAccountRepository(db)
	petRepo := repository.NewPetRepository(db)
	swipeRepo := repository.NewSwipeRepository(db)
	msgRepo := repository.NewMessageRepository(db)
	prefRepo := repository.NewPreferencesRepository(db)
	recommendationRepo := repository.NewRecommendationRepository(db)

	// --- сервисы (бизнес-логика) ---
	tokens := service.NewTokenManager(cfg.AuthSecret, time.Duration(cfg.TokenTTLHrs)*time.Hour)
	authSvc := service.NewAuthService(accountRepo, tokens)
	accountSvc := service.NewAccountService(accountRepo, photoStorage)
	petSvc := service.NewPetService(petRepo)
	photoSvc := service.NewPhotoService(petRepo, photoStorage, petSvc)
	swipeSvc := service.NewSwipeService(swipeRepo)
	msgSvc := service.NewMessageService(msgRepo)
	prefSvc := service.NewPreferencesService(prefRepo)
	recommendationSvc := service.NewRecommendationService(recommendationRepo)

	if cfg.SeedDemo {
		if err := seed.Run(accountRepo, petRepo, authSvc, petSvc); err != nil {
			return nil, fmt.Errorf("seed demo data: %w", err)
		}
	}

	// --- HTTP-слой ---
	authH := handlers.NewAuthHandler(authSvc, accountRepo.DemoOwnerEmail)
	accountH := handlers.NewAccountHandler(accountSvc)
	petH := handlers.NewPetHandler(petSvc, photoSvc, petRepo)
	adoptionRepo := repository.NewAdoptionRepository(db)
	swipeH := handlers.NewSwipeHandler(swipeSvc, adoptionRepo)
	msgH := handlers.NewMessageHandler(msgSvc)
	prefH := handlers.NewPreferencesHandler(prefSvc)
	recommendationH := handlers.NewRecommendationHandler(recommendationSvc)

	r := gin.New()
	r.Use(gin.Logger(), gin.CustomRecovery(func(c *gin.Context, _ any) {
		c.AbortWithStatusJSON(http.StatusInternalServerError, handlers.ErrorBody{
			Error: "Внутренняя ошибка сервера, попробуйте позже", Code: "internal",
		})
	}))
	r.Use(cors.New(cors.Config{
		AllowOrigins: cfg.CORSOrigins,
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization"},
		MaxAge:       12 * time.Hour,
	}))
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, handlers.ErrorBody{Error: "Маршрут не найден", Code: "not_found"})
	})

	// Служебные эндпоинты.
	r.GET("/health", func(c *gin.Context) {
		if err := db.Ping(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db_unavailable"})
			return
		}
		result := gin.H{"status": "ok", "demo": cfg.SeedDemo, "version": "5.1"}
		if cfg.SeedDemo {
			result["demo_owners"] = seed.OwnerNames
		}
		c.JSON(http.StatusOK, result)
	})
	r.GET("/openapi.yaml", func(c *gin.Context) { c.Data(http.StatusOK, "application/yaml; charset=utf-8", openapi.Spec) })
	r.GET("/docs", func(c *gin.Context) { c.Data(http.StatusOK, "text/html; charset=utf-8", openapi.SwaggerUI) })
	r.StaticFS("/uploads", http.Dir(cfg.UploadDir))

	// Публичные маршруты.
	r.POST("/auth/register", authH.Register)
	r.POST("/auth/login", authH.Login)
	if cfg.SeedDemo {
		r.POST("/auth/demo", authH.Demo)
	}

	// Маршруты, требующие токен.
	api := r.Group("/", handlers.AuthRequired(tokens))
	api.GET("/me", accountH.GetMe)
	api.GET("/me/details", accountH.Details)
	api.PUT("/me/details", accountH.UpdateDetails)
	api.POST("/me/avatar", accountH.Avatar)
	api.GET("/users/:id/photos", accountH.Gallery)
	api.POST("/me/photos", accountH.UploadGallery)
	api.DELETE("/me/photos/:id", accountH.RemoveGallery)
	api.PUT("/me", accountH.UpdateMe)
	api.GET("/users/:id", accountH.GetUser)
	api.GET("/users/:id/pets", petH.ByOwner)

	api.POST("/pets", petH.Create)
	api.GET("/pets/feed", petH.Feed)
	api.GET("/pets/:id", petH.Get)
	api.PUT("/pets/:id", petH.Update)
	api.PUT("/pets/:id/mode", petH.Mode)
	api.POST("/pets/:id/photos", petH.UploadPhoto)
	api.GET("/my-pets", petH.Mine)

	api.POST("/swipes", swipeH.Swipe)
	api.POST("/owner-swipes", swipeH.OwnerSwipe)
	api.GET("/matches", swipeH.Matches)
	api.GET("/matches/:id/messages", msgH.List)
	api.POST("/messages", msgH.Send)

	agent := service.NewAssistant(recommendationRepo, accountSvc, assistant.Config{Key: cfg.OpenAIAPIKey, BaseURL: cfg.OpenAIBaseURL, Model: cfg.OpenAIModel, Provider: cfg.AIProvider, MLURL: cfg.MLBaseURL})
	api.GET("/ai/session", handlers.AssistantSession(agent))
	api.DELETE("/ai/session", handlers.AssistantSession(agent))
	api.POST("/ai/chat", handlers.AskAssistant(agent))
	api.GET("/preferences", prefH.Get)
	api.POST("/preferences", prefH.Set)

	api.GET("/recommendations", recommendationH.List)
	feed := handlers.NewFeed(service.NewFeed(recommendationRepo, petSvc), recommendationRepo)
	api.GET("/recommendations/next", feed.Next)
	api.POST("/recommendations/event", feed.Event)
	api.GET("/favorites", feed.Favorites)
	api.PUT("/favorites/:id", feed.Bookmark)
	api.DELETE("/favorites/:id", feed.Bookmark)

	adoptionH := handlers.NewAdoptionHandler(adoptionRepo)
	api.POST("/adoption-requests", adoptionH.Create)
	api.GET("/adoption-requests", adoptionH.List)
	api.PUT("/adoption-requests/:id/status", adoptionH.Change)
	api.POST("/adoption-requests/:id/chat", adoptionH.OpenChat)
	api.GET("/shelter/analytics", handlers.Analytics(repository.NewAnalytics(db)))
	return r, nil
}
