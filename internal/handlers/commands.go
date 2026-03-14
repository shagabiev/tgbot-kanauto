package handlers

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/kanauto/tgbot/internal/models"
	"github.com/kanauto/tgbot/internal/services"
	"github.com/kanauto/tgbot/pkg/logger"
)

type UserState string

const (
	StateNone              UserState = "none"
	StateWaitingForRequest UserState = "waiting_for_request"

	CmdMyRequests      = "📋 Мои заявки"
	CmdCurrentRequests = "📌 Текущие заявки"
	CmdActive          = "⏳ Активные заявки"
	CmdCreateRequest   = "➕ Создать заявку"
	CmdHelp            = "❓ Справка"
)

type BotContext struct {
	Bot            *tgbotapi.BotAPI
	UserService    *services.UserService
	RequestService *services.RequestService
	Logger         *logger.Logger
	UserStates     map[int64]UserState
	stateMutex     sync.RWMutex
}

func (ctx *BotContext) GetUserState(userID int64) UserState {
	ctx.stateMutex.RLock()
	defer ctx.stateMutex.RUnlock()
	if state, exists := ctx.UserStates[userID]; exists {
		return state
	}
	return StateNone
}

func (ctx *BotContext) SetUserState(userID int64, state UserState) {
	ctx.stateMutex.Lock()
	defer ctx.stateMutex.Unlock()
	ctx.UserStates[userID] = state
}

func (ctx *BotContext) ClearUserState(userID int64) {
	ctx.stateMutex.Lock()
	defer ctx.stateMutex.Unlock()
	delete(ctx.UserStates, userID)
}

func RouteMessage(ctx *BotContext, msg *tgbotapi.Message) error {
	ctx.Logger.Debug("RouteMessage: user=%d text=%q is_command=%v", msg.From.ID, msg.Text, msg.IsCommand())

	if msg.IsCommand() {
		return routeCommand(ctx, msg)
	}

	// Check if user is registered
	user, err := ctx.UserService.GetUser(msg.From.ID)
	if err != nil {
		ctx.Logger.Error("Failed to get user: %v", err)
		return nil
	}

	if user == nil {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Пожалуйста, используйте /start для регистрации")
		ctx.Bot.Send(reply)
		return nil
	}

	// Handle menu button presses
	msgText := strings.TrimSpace(msg.Text)
	switch msgText {
	case CmdMyRequests:
		return handleMyRequests(ctx, msg)
	case CmdCurrentRequests:
		return handleCurrentRequests(ctx, msg)
	case CmdActive:
		return handleActive(ctx, msg)
	case CmdCreateRequest:
		return handleNewCommand(ctx, msg)
	case CmdHelp:
		return handleHelp(ctx, msg)
	}

	// Check user state for request creation
	userState := ctx.GetUserState(msg.From.ID)
	if userState == StateWaitingForRequest {
		return handleRequestCreation(ctx, msg, user)
	}

	return nil
}

func routeCommand(ctx *BotContext, msg *tgbotapi.Message) error {
	command := msg.Command()

	switch command {
	case "start":
		return handleStart(ctx, msg)
	case "help":
		return handleHelp(ctx, msg)
	case "my_requests":
		return handleMyRequests(ctx, msg)
	case "active":
		return handleActive(ctx, msg)
	case "new":
		return handleNewCommand(ctx, msg)
	default:
		reply := tgbotapi.NewMessage(msg.Chat.ID, "Используйте /help для списка команд")
		ctx.Bot.Send(reply)
	}

	return nil
}

func handleStart(ctx *BotContext, msg *tgbotapi.Message) error {
	user, err := ctx.UserService.GetUser(msg.From.ID)
	if err != nil {
		ctx.Logger.Error("Failed to get user: %v", err)
		return nil
	}

	if user != nil {
		// Already registered - show main menu with welcome
		keyboard := getMainMenu(user)
		reply := tgbotapi.NewMessage(msg.Chat.ID, fmt.Sprintf("✅ Добро пожаловать, %s!", user.Username))
		reply.ReplyMarkup = keyboard
		ctx.Bot.Send(reply)
		return nil
	}

	// Show department selection
	return showDepartmentSelection(ctx, msg.Chat.ID)
}

func getMainMenu(user *models.User) *tgbotapi.ReplyKeyboardMarkup {
	baseButtons := [][]tgbotapi.KeyboardButton{
		{{Text: CmdMyRequests}},
		{{Text: CmdActive}},
	}

	// Add "Create request" button for OP and PSO
	if user.Position == models.PosMOP || user.Position == models.PosMPSO {
		baseButtons = append([][]tgbotapi.KeyboardButton{
			{{Text: CmdCreateRequest}},
		}, baseButtons...)
	}

	// Add "Current requests" button for TO
	if user.Department == models.DeptTO {
		baseButtons = append([][]tgbotapi.KeyboardButton{
			{{Text: CmdCurrentRequests}},
		}, baseButtons...)
	}

	// Add help button
	baseButtons = append(baseButtons, []tgbotapi.KeyboardButton{{Text: CmdHelp}})

	keyboard := tgbotapi.NewReplyKeyboard(baseButtons...)
	keyboard.ResizeKeyboard = true
	keyboard.OneTimeKeyboard = false
	return &keyboard
}

func showDepartmentSelection(ctx *BotContext, chatID int64) error {
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("ОП", "dept_OP"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("ПСО", "dept_PSO"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("ТО", "dept_TO"),
		),
	)

	msg := tgbotapi.NewMessage(chatID, "Выберите ваш отдел:")
	msg.ReplyMarkup = keyboard
	ctx.Bot.Send(msg)

	return nil
}

func handleHelp(ctx *BotContext, msg *tgbotapi.Message) error {
	user, err := ctx.UserService.GetUser(msg.From.ID)
	if err != nil || user == nil {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Please use /start to register first")
		ctx.Bot.Send(reply)
		return nil
	}

	help := "📋 Команды:\n\n"
	help += "/my_requests - Мои заявки\n"
	help += "/active - Активные заявки\n"

	if user.Position == models.PosMOP || user.Position == models.PosMPSO {
		help += "/new - Создать заявку\n"
	}

	if user.Department == models.DeptTO {
		help += "\nНажимайте 'Взять в работу' для выполнения заявок\n"
		help += "\n📌 Текущие заявки — только в работе\n"
	}

	reply := tgbotapi.NewMessage(msg.Chat.ID, help)
	reply.ReplyMarkup = getMainMenu(user)
	ctx.Bot.Send(reply)

	return nil
}

func handleMyRequests(ctx *BotContext, msg *tgbotapi.Message) error {
	user, err := ctx.UserService.GetUser(msg.From.ID)
	if err != nil || user == nil {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Пожалуйста, используйте /start для регистрации")
		ctx.Bot.Send(reply)
		return nil
	}

	var requests []models.Request
	if user.Department == models.DeptTO {
		requests, err = ctx.RequestService.GetExecutorRequests(user.ID)
	} else {
		requests, err = ctx.RequestService.GetUserRequests(user.ID)
	}
	if err != nil {
		ctx.Logger.Error("Failed to get user requests: %v", err)
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Ошибка получения заявок")
		ctx.Bot.Send(reply)
		return nil
	}

	if len(requests) == 0 {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "Заявок не найдено")
		reply.ReplyMarkup = getMainMenu(user)
		ctx.Bot.Send(reply)
		return nil
	}

	for _, req := range requests {
		detail, err := ctx.RequestService.GetRequestDetail(req.ID)
		if err != nil || detail == nil {
			continue
		}
		msgSend := formatRequestMessageWithDetails(msg.Chat.ID, detail, user)
		ctx.Bot.Send(msgSend)
	}

	// Send menu
	menuMsg := tgbotapi.NewMessage(msg.Chat.ID, "Выберите действие:")
	menuMsg.ReplyMarkup = getMainMenu(user)
	ctx.Bot.Send(menuMsg)

	return nil
}

func handleCurrentRequests(ctx *BotContext, msg *tgbotapi.Message) error {
	user, err := ctx.UserService.GetUser(msg.From.ID)
	if err != nil || user == nil {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Пожалуйста, используйте /start для регистрации")
		ctx.Bot.Send(reply)
		return nil
	}

	if user.Department != models.DeptTO {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Только ТО может просматривать текущие заявки")
		ctx.Bot.Send(reply)
		return nil
	}

	requests, err := ctx.RequestService.GetExecutorRequests(user.ID)
	if err != nil {
		ctx.Logger.Error("Failed to get current requests: %v", err)
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Ошибка получения заявок")
		ctx.Bot.Send(reply)
		return nil
	}

	count := 0
	for _, req := range requests {
		if req.Status != models.StatusInProgress {
			continue
		}
		count++
		detail, err := ctx.RequestService.GetRequestDetail(req.ID)
		if err != nil || detail == nil {
			continue
		}
		msgSend := formatRequestMessageWithDetails(msg.Chat.ID, detail, user)
		ctx.Bot.Send(msgSend)
	}

	if count == 0 {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "Текущие заявки отсутствуют")
		reply.ReplyMarkup = getMainMenu(user)
		ctx.Bot.Send(reply)
		return nil
	}

	menuMsg := tgbotapi.NewMessage(msg.Chat.ID, "Выберите действие:")
	menuMsg.ReplyMarkup = getMainMenu(user)
	ctx.Bot.Send(menuMsg)

	return nil
}

func handleNewCommand(ctx *BotContext, msg *tgbotapi.Message) error {
	user, err := ctx.UserService.GetUser(msg.From.ID)
	if err != nil || user == nil {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Please use /start to register first")
		if _, sendErr := ctx.Bot.Send(reply); sendErr != nil {
			ctx.Logger.Error("Failed to send new-command denial message: %v", sendErr)
		}
		return nil
	}

	ctx.Logger.Info("User %d (%s) pressed CreateRequest", msg.From.ID, msg.From.UserName)

	if user.Department != models.DeptOP && user.Department != models.DeptPSO {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Only OP and PSO can create requests")
		if _, sendErr := ctx.Bot.Send(reply); sendErr != nil {
			ctx.Logger.Error("Failed to send permission denial: %v", sendErr)
		}
		return nil
	}

	ctx.SetUserState(msg.From.ID, StateWaitingForRequest)
	reply := tgbotapi.NewMessage(msg.Chat.ID, "📝 Отправьте текст заявки:")
	// Remove menu while waiting for request text
	reply.ReplyMarkup = tgbotapi.NewRemoveKeyboard(true)
	if _, sendErr := ctx.Bot.Send(reply); sendErr != nil {
		ctx.Logger.Error("Failed to send request prompt: %v", sendErr)
	}

	return nil
}

func handleRequestCreation(ctx *BotContext, msg *tgbotapi.Message, user *models.User) error {
	defer ctx.ClearUserState(msg.From.ID)

	req, err := ctx.RequestService.CreateRequest(user.ID, user.Department, msg.Text, nil)
	if err != nil {
		ctx.Logger.Error("Failed to create request: %v", err)
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Ошибка создания заявки")
		ctx.Bot.Send(reply)
		return nil
	}

	// Confirm to author
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("❌ Отменить", "cancel_"+strconv.FormatInt(req.ID, 10)),
		),
	)
	text := fmt.Sprintf("📝 Заявка #%d создана\n\nВы можете отменить до принятия.", req.ID)
	reply := tgbotapi.NewMessage(msg.Chat.ID, text)
	reply.ReplyMarkup = keyboard
	ctx.Bot.Send(reply)

	// Send menu
	menuMsg := tgbotapi.NewMessage(msg.Chat.ID, "Выберите действие:")
	menuMsg.ReplyMarkup = getMainMenu(user)
	ctx.Bot.Send(menuMsg)

	// Broadcast to all TO employees
	return broadcastToTO(ctx, req)
}

func broadcastToTO(ctx *BotContext, req *models.Request) error {
	toUsers, err := ctx.UserService.GetDepartmentUsers(models.DeptTO)
	if err != nil {
		ctx.Logger.Error("Failed to get TO users: %v", err)
		return err
	}

	detail, err := ctx.RequestService.GetRequestDetail(req.ID)
	if err != nil {
		detail = nil // Fall back to basic text if details not available
	}

	var text string
	if detail != nil {
		text = formatRequestTextWithDetails(detail)
	} else {
		text = formatRequestText(req)
	}

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("✅ Взять в работу", "take_"+strconv.FormatInt(req.ID, 10)),
		),
	)

	for _, toUser := range toUsers {
		msg := tgbotapi.NewMessage(toUser.TelegramID, text)
		msg.ReplyMarkup = keyboard
		msg.ParseMode = "HTML"
		ctx.Bot.Send(msg)
	}

	return nil
}

func handleActive(ctx *BotContext, msg *tgbotapi.Message) error {
	user, err := ctx.UserService.GetUser(msg.From.ID)
	if err != nil || user == nil {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Пожалуйста, используйте /start для регистрации")
		ctx.Bot.Send(reply)
		return nil
	}

	var requests []models.Request
	var filterErr error

	if user.Department == models.DeptTO {
		// ТО sees all active requests
		requests, filterErr = ctx.RequestService.GetActiveRequests()
	} else if user.Position == models.PosROП || user.Position == models.PosRPSO || user.Position == models.PosRTO {
		// Руководители see their department requests
		requests, filterErr = ctx.RequestService.GetDepartmentRequests(user.Department)
	} else {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Нет разрешения")
		ctx.Bot.Send(reply)
		return nil
	}

	if filterErr != nil {
		ctx.Logger.Error("Failed to get active requests: %v", filterErr)
		reply := tgbotapi.NewMessage(msg.Chat.ID, "❌ Ошибка получения заявок")
		ctx.Bot.Send(reply)
		return nil
	}

	if len(requests) == 0 {
		reply := tgbotapi.NewMessage(msg.Chat.ID, "Активных заявок нет")
		reply.ReplyMarkup = getMainMenu(user)
		ctx.Bot.Send(reply)
		return nil
	}

	for _, req := range requests {
		detail, err := ctx.RequestService.GetRequestDetail(req.ID)
		if err != nil || detail == nil {
			continue
		}
		msgSend := formatRequestMessageWithDetails(msg.Chat.ID, detail, user)
		ctx.Bot.Send(msgSend)
	}

	// Send menu
	menuMsg := tgbotapi.NewMessage(msg.Chat.ID, "Выберите действие:")
	menuMsg.ReplyMarkup = getMainMenu(user)
	ctx.Bot.Send(menuMsg)

	return nil
}

func formatRequestMessage(chatID int64, req *models.Request, user *models.User) tgbotapi.MessageConfig {
	text := formatRequestText(req)
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "HTML"

	if user.Department == models.DeptOP || user.Department == models.DeptPSO {
		// Author can cancel if created
		if req.AuthorID == user.ID && req.Status == models.StatusCreated {
			keyboard := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonData("❌ Отменить", "cancel_"+strconv.FormatInt(req.ID, 10)),
				),
			)
			msg.ReplyMarkup = keyboard
		}
	}

	if user.Department == models.DeptTO {
		if req.Status == models.StatusCreated {
			keyboard := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonData("✅ Взять в работу", "take_"+strconv.FormatInt(req.ID, 10)),
				),
			)
			msg.ReplyMarkup = keyboard
		}

		if req.Status == models.StatusInProgress && req.ExecutorID != nil && *req.ExecutorID == user.ID {
			keyboard := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonData("🎯 Завершить", "complete_"+strconv.FormatInt(req.ID, 10)),
				),
			)
			msg.ReplyMarkup = keyboard
		}
	}

	return msg
}

func formatRequestMessageWithDetails(chatID int64, req *models.RequestDetail, user *models.User) tgbotapi.MessageConfig {
	text := formatRequestTextWithDetails(req)
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "HTML"

	if user.Department == models.DeptOP || user.Department == models.DeptPSO {
		// Author can cancel if created
		if req.AuthorID == user.ID && req.Status == models.StatusCreated {
			keyboard := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonData("❌ Отменить", "cancel_"+strconv.FormatInt(req.ID, 10)),
				),
			)
			msg.ReplyMarkup = keyboard
		}
	}

	if user.Department == models.DeptTO {
		if req.Status == models.StatusCreated {
			keyboard := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonData("✅ Взять в работу", "take_"+strconv.FormatInt(req.ID, 10)),
				),
			)
			msg.ReplyMarkup = keyboard
		}

		if req.Status == models.StatusInProgress && req.ExecutorID != nil && *req.ExecutorID == user.ID {
			keyboard := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonData("🎯 Завершить", "complete_"+strconv.FormatInt(req.ID, 10)),
				),
			)
			msg.ReplyMarkup = keyboard
		}
	}

	return msg
}

func formatRequestText(req *models.Request) string {
	statusEmoji := map[models.RequestStatus]string{
		models.StatusCreated:    "🆕",
		models.StatusInProgress: "⏳",
		models.StatusDone:       "✅",
		models.StatusCanceled:   "❌",
	}[req.Status]

	text := "<b>📋 Заявка #" + strconv.FormatInt(req.ID, 10) + "</b>\n"
	text += "Статус: " + statusEmoji + "\n\n"
	text += req.Text

	return text
}
func formatRequestTextWithDetails(req *models.RequestDetail) string {
	statusEmoji := map[models.RequestStatus]string{
		models.StatusCreated:    "🆕",
		models.StatusInProgress: "⏳",
		models.StatusDone:       "✅",
		models.StatusCanceled:   "❌",
	}[req.Status]

	text := "<b>📋 Заявка #" + strconv.FormatInt(req.ID, 10) + "</b>\n"
	text += "Статус: " + statusEmoji + "\n"
	text += fmt.Sprintf("Создал: %s (%s)\n", req.AuthorUsername, req.AuthorPosition)

	if req.ExecutorID != nil && req.ExecutorUsername != nil {
		text += fmt.Sprintf("Выполняет: %s (%s)\n", *req.ExecutorUsername, *req.ExecutorPosition)
	}

	text += "\n" + req.Text

	return text
}
