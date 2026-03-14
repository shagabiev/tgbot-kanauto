package handlers

import (
	"fmt"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/kanauto/tgbot/internal/models"
)

type registrationState struct {
	Department models.Department
	Position   models.Position
}

var registrationStates = make(map[int64]*registrationState)

func RouteCallback(ctx *BotContext, query *tgbotapi.CallbackQuery) error {
	callbackData := query.Data
	userID := query.From.ID

	ctx.Logger.Debug("Callback from user %d: %s", userID, callbackData)

	// Acknowledge callback
	ctx.Bot.Request(tgbotapi.NewCallback(query.ID, ""))

	if strings.HasPrefix(callbackData, "dept_") {
		return handleDepartmentSelection(ctx, query, callbackData[5:])
	}

	if strings.HasPrefix(callbackData, "pos_") {
		return handlePositionSelection(ctx, query, callbackData[4:])
	}

	if strings.HasPrefix(callbackData, "take_") {
		return handleTakeRequest(ctx, query, callbackData[5:])
	}

	if strings.HasPrefix(callbackData, "complete_") {
		return handleCompleteRequest(ctx, query, callbackData[9:])
	}

	if strings.HasPrefix(callbackData, "cancel_") {
		return handleCancelRequest(ctx, query, callbackData[7:])
	}

	return nil
}

func handleDepartmentSelection(ctx *BotContext, query *tgbotapi.CallbackQuery, deptStr string) error {
	userID := query.From.ID
	dept := models.Department(deptStr)

	// Validate department
	if dept != models.DeptOP && dept != models.DeptPSO && dept != models.DeptTO {
		return nil
	}

	// Store department
	if registrationStates[userID] == nil {
		registrationStates[userID] = &registrationState{}
	}
	registrationStates[userID].Department = dept

	// Show position selection
	return showPositionSelection(ctx, query.Message.Chat.ID, dept)
}

func showPositionSelection(ctx *BotContext, chatID int64, dept models.Department) error {
	var positions [][]tgbotapi.InlineKeyboardButton
	var positionMap map[models.Position]string

	if dept == models.DeptOP {
		positions = [][]tgbotapi.InlineKeyboardButton{
			{tgbotapi.NewInlineKeyboardButtonData("МОП - Менеджер", "pos_MOP")},
			{tgbotapi.NewInlineKeyboardButtonData("РОП - Руководитель", "pos_ROP")},
		}
		positionMap = map[models.Position]string{
			models.PosMOP: "МОП",
			models.PosROП: "РОП",
		}
	} else if dept == models.DeptPSO {
		positions = [][]tgbotapi.InlineKeyboardButton{
			{tgbotapi.NewInlineKeyboardButtonData("МПСО - Менеджер", "pos_MPSO")},
			{tgbotapi.NewInlineKeyboardButtonData("РПСО - Руководитель", "pos_RPSO")},
		}
		positionMap = map[models.Position]string{
			models.PosMPSO: "МПСО",
			models.PosRPSO: "РПСО",
		}
	} else if dept == models.DeptTO {
		positions = [][]tgbotapi.InlineKeyboardButton{
			{tgbotapi.NewInlineKeyboardButtonData("Сотрудник ТО", "pos_TO")},
			{tgbotapi.NewInlineKeyboardButtonData("РТО - Руководитель", "pos_RTO")},
		}
		positionMap = map[models.Position]string{
			models.PosTO:  "Сотрудник",
			models.PosRTO: "РТО",
		}
	}

	_ = positionMap // Use map for future validation

	keyboard := tgbotapi.NewInlineKeyboardMarkup(positions...)
	msg := tgbotapi.NewMessage(chatID, "Выберите вашу должность:")
	msg.ReplyMarkup = keyboard
	ctx.Bot.Send(msg)

	return nil
}

func handlePositionSelection(ctx *BotContext, query *tgbotapi.CallbackQuery, posStr string) error {
	userID := query.From.ID
	chatID := query.Message.Chat.ID
	pos := models.Position(posStr)

	state, exists := registrationStates[userID]
	if !exists || state.Department == "" {
		reply := tgbotapi.NewMessage(chatID, "❌ Пожалуйста, начните с /start")
		ctx.Bot.Send(reply)
		return nil
	}

	// Finish registration
	_, err := ctx.UserService.Register(userID, query.From.UserName, state.Department, pos)
	if err != nil {
		ctx.Logger.Error("Registration failed: %v", err)
		reply := tgbotapi.NewMessage(chatID, "❌ Ошибка регистрации: "+err.Error())
		ctx.Bot.Send(reply)

		delete(registrationStates, userID)
		return nil
	}

	delete(registrationStates, userID)

	text := "✅ Регистрация успешна!\n\n"
	text += fmt.Sprintf("Отдел: %s\n", state.Department)
	text += fmt.Sprintf("Должность: %s\n", pos)

	reply := tgbotapi.NewMessage(chatID, text)
	ctx.Bot.Send(reply)

	// Show help
	handleHelp(ctx, &tgbotapi.Message{
		Chat: &tgbotapi.Chat{ID: chatID},
		From: &tgbotapi.User{ID: userID},
	})

	return nil
}

func handleTakeRequest(ctx *BotContext, query *tgbotapi.CallbackQuery, requestIDStr string) error {
	userID := query.From.ID
	chatID := query.Message.Chat.ID

	requestID, err := strconv.ParseInt(requestIDStr, 10, 64)
	if err != nil {
		return nil
	}

	user, err := ctx.UserService.GetUser(userID)
	if err != nil || user == nil {
		reply := tgbotapi.NewMessage(chatID, "❌ Пользователь не найден")
		ctx.Bot.Send(reply)
		return nil
	}

	// Only TO can take requests
	if user.Department != models.DeptTO {
		reply := tgbotapi.NewMessage(chatID, "❌ Только ТО может брать заявки в работу")
		ctx.Bot.Send(reply)
		return nil
	}

	// Try to assign executor
	req, err := ctx.RequestService.TakeInProgress(requestID, user.ID)
	if err != nil {
		ctx.Logger.Debug("Failed to take request: %v", err)
		reply := tgbotapi.NewMessage(chatID, "❌ Заявка уже взята другим сотрудником")
		ctx.Bot.Send(reply)
		return nil
	}

	reply := tgbotapi.NewMessage(chatID, "✅ Заявка взята в работу!")
	ctx.Bot.Send(reply)

	// Notify author about the executor
	detail, err := ctx.RequestService.GetRequestDetail(requestID)
	if err == nil && detail != nil && detail.ExecutorUsername != nil {
		author, err := ctx.UserService.GetUserByID(req.AuthorID)
		if err == nil && author != nil {
			notification := fmt.Sprintf("⏳ Заявка #%d взята в работу\n\nВыполняет: %s (%s)", requestID, *detail.ExecutorUsername, *detail.ExecutorPosition)
			notifMsg := tgbotapi.NewMessage(author.TelegramID, notification)
			ctx.Bot.Send(notifMsg)
		}
	}

	ctx.Logger.Info("Request %d taken by %d", requestID, user.ID)

	return nil
}

func handleCompleteRequest(ctx *BotContext, query *tgbotapi.CallbackQuery, requestIDStr string) error {
	userID := query.From.ID
	chatID := query.Message.Chat.ID

	requestID, err := strconv.ParseInt(requestIDStr, 10, 64)
	if err != nil {
		return nil
	}

	user, err := ctx.UserService.GetUser(userID)
	if err != nil || user == nil {
		reply := tgbotapi.NewMessage(chatID, "❌ Пользователь не найден")
		ctx.Bot.Send(reply)
		return nil
	}

	req, err := ctx.RequestService.GetRequestDetail(requestID)
	if err != nil || req == nil {
		reply := tgbotapi.NewMessage(chatID, "❌ Заявка не найдена")
		ctx.Bot.Send(reply)
		return nil
	}

	ctx.Logger.Debug("Complete request check - userID: %d, req.ExecutorID: %v, req.Status: %s", user.ID, req.ExecutorID, req.Status)

	if req.ExecutorID == nil || *req.ExecutorID != user.ID || req.Status != "in_progress" {
		ctx.Logger.Debug("Cannot complete: ExecutorID match: %v, Status check: %v", req.ExecutorID != nil && *req.ExecutorID == user.ID, req.Status == "in_progress")
		reply := tgbotapi.NewMessage(chatID, "❌ Вы не можете завершить эту заявку")
		ctx.Bot.Send(reply)
		return nil
	}

	_, err = ctx.RequestService.CompleteRequest(requestID, nil)
	if err != nil {
		ctx.Logger.Error("Failed to complete request: %v", err)
		reply := tgbotapi.NewMessage(chatID, "❌ Ошибка завершения заявки")
		ctx.Bot.Send(reply)
		return nil
	}

	reply := tgbotapi.NewMessage(chatID, "✅ Заявка завершена!")
	ctx.Bot.Send(reply)

	// Notify author that request was completed
	author, err := ctx.UserService.GetUserByID(req.AuthorID)
	if err == nil && author != nil {
		executorName := user.Username
		if req.ExecutorUsername != nil {
			executorName = *req.ExecutorUsername
		}
		notification := fmt.Sprintf("✅ Заявка #%d завершена\n\nВыполнил: %s", requestID, executorName)
		notifMsg := tgbotapi.NewMessage(author.TelegramID, notification)
		ctx.Bot.Send(notifMsg)
	}

	return nil
}

func handleCancelRequest(ctx *BotContext, query *tgbotapi.CallbackQuery, requestIDStr string) error {
	userID := query.From.ID
	chatID := query.Message.Chat.ID

	requestID, err := strconv.ParseInt(requestIDStr, 10, 64)
	if err != nil {
		return nil
	}

	canCancel, err := ctx.RequestService.CanUserCancelRequest(userID, requestID)
	if err != nil || !canCancel {
		reply := tgbotapi.NewMessage(chatID, "❌ Вы не можете отменить эту заявку")
		ctx.Bot.Send(reply)
		return nil
	}

	err = ctx.RequestService.CancelRequest(requestID)
	if err != nil {
		ctx.Logger.Error("Failed to cancel request: %v", err)
		reply := tgbotapi.NewMessage(chatID, "❌ Ошибка отмены заявки")
		ctx.Bot.Send(reply)
		return nil
	}

	reply := tgbotapi.NewMessage(chatID, "✅ Заявка отменена!")
	ctx.Bot.Send(reply)

	return nil
}
