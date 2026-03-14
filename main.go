package main

import (
	"log"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
	"github.com/kanauto/tgbot/config"
	"github.com/kanauto/tgbot/internal/handlers"
	"github.com/kanauto/tgbot/internal/repositories"
	"github.com/kanauto/tgbot/internal/services"
	"github.com/kanauto/tgbot/pkg/logger"
)

func main() {
	// Load environment
	_ = godotenv.Load()

	cfg := config.LoadConfig()

	if cfg.BotToken == "" {
		log.Fatal("BOT_TOKEN environment variable is required")
	}

	// Initialize logger
	log := logger.New(cfg.LogLevel)

	// Initialize database
	db, err := repositories.NewDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Failed to connect to database: %v", err)
	}
	defer db.Close()

	log.Info("Connected to database")

	// Initialize repositories
	userRepo := repositories.NewUserRepository(db)
	requestRepo := repositories.NewRequestRepository(db)

	// Initialize services
	userService := services.NewUserService(userRepo)
	requestService := services.NewRequestService(requestRepo)

	// Initialize bot
	bot, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		log.Fatal("Failed to initialize bot: %v", err)
	}

	bot.Debug = cfg.LogLevel == "debug"
	log.Info("Bot authorized as %s", bot.Self.UserName)

	// Create bot context
	botCtx := &handlers.BotContext{
		Bot:            bot,
		UserService:    userService,
		RequestService: requestService,
		Logger:         log,
		UserStates:     make(map[int64]handlers.UserState),
	}

	// Start polling
	startBotPolling(botCtx, log)
}

func startBotPolling(botCtx *handlers.BotContext, log *logger.Logger) {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := botCtx.Bot.GetUpdatesChan(u)

	log.Info("Bot started polling")

	for update := range updates {
		// Handle messages
		if update.Message != nil {
			go func(msg *tgbotapi.Message) {
				if err := handlers.RouteMessage(botCtx, msg); err != nil {
					log.Error("Error handling message: %v", err)
				}
			}(update.Message)
		}

		// Handle callbacks
		if update.CallbackQuery != nil {
			go func(query *tgbotapi.CallbackQuery) {
				if err := handlers.RouteCallback(botCtx, query); err != nil {
					log.Error("Error handling callback: %v", err)
				}
			}(update.CallbackQuery)
		}
	}
}
