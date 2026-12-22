package handler

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/engage/bot"
	"github.com/strelov1/freehire/internal/engage/feishunotify"
	"github.com/strelov1/freehire/internal/engage/telegramnotify"
	"github.com/strelov1/freehire/internal/platform/db"
)

type feishuSender interface {
	SendText(ctx context.Context, chatID, text string) error
}

type feishuLinkStore interface {
	UpsertFeishuLink(ctx context.Context, arg db.UpsertFeishuLinkParams) error
	GetFeishuLink(ctx context.Context, userID int64) (db.FeishuLink, error)
	GetUserIDByFeishuChat(ctx context.Context, chatID string) (int64, error)
	DeleteFeishuLink(ctx context.Context, userID int64) error
	GetJobBySlug(ctx context.Context, publicSlug string) (db.Job, error)
}

type feishuHandlers struct {
	sender            feishuSender
	commands          *bot.Service
	links             feishuLinkStore
	linkTokens        *telegramnotify.LinkTokens
	verificationToken string
}

func newFeishuHandlers(links feishuLinkStore, jwtSecret, appID, appSecret, verificationToken, origin string, searcher bot.Searcher) *feishuHandlers {
	h := &feishuHandlers{links: links, verificationToken: verificationToken}
	if jwtSecret != "" {
		h.linkTokens = telegramnotify.NewLinkTokensWithPurpose(jwtSecret, "feishu-link", 10*time.Minute)
	}
	if appID != "" && appSecret != "" {
		h.sender = feishunotify.NewClient(appID, appSecret)
		h.commands = bot.New(searcher, origin).WithJobReader(links)
	}
	return h
}

func (h *feishuHandlers) enabled() bool {
	return h.sender != nil && h.commands != nil && h.links != nil && h.linkTokens != nil && h.verificationToken != ""
}

func (h *feishuHandlers) register(api fiber.Router, mw middleware) {
	api.Post("/bot/feishu", h.FeishuWebhook)
	api.Post("/me/feishu/link", mw.cookie, h.LinkFeishu)
	api.Get("/me/feishu", mw.cookie, h.FeishuLinkStatus)
	api.Delete("/me/feishu", mw.cookie, h.UnlinkFeishu)
}

// LinkFeishu issues a short-lived token the user pastes into the bot with /start.
func (h *feishuHandlers) LinkFeishu(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	if !h.enabled() {
		return fiber.NewError(fiber.StatusServiceUnavailable, "feishu notifications are not configured")
	}
	return c.JSON(fiber.Map{"data": fiber.Map{
		"token":        h.linkTokens.Issue(userID),
		"instructions": "Send /start <token> to the Feishu bot. The token expires in 10 minutes.",
	}})
}

// FeishuLinkStatus reports the caller's own linked chat.
func (h *feishuHandlers) FeishuLinkStatus(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	out := fiber.Map{"enabled": h.enabled(), "linked": false}
	link, err := h.links.GetFeishuLink(c.Context(), userID)
	switch {
	case err == nil:
		out["linked"] = true
		out["chat_id"] = link.ChatID
	case errors.Is(err, pgx.ErrNoRows):
	default:
		return err
	}
	return c.JSON(fiber.Map{"data": out})
}

// UnlinkFeishu removes only the caller's own link.
func (h *feishuHandlers) UnlinkFeishu(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	if err := h.links.DeleteFeishuLink(c.Context(), userID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

type feishuEvent struct {
	Token     string `json:"token"`
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Header    struct {
		Token     string `json:"token"`
		EventType string `json:"event_type"`
	} `json:"header"`
	Event struct {
		Message struct {
			ChatID      string `json:"chat_id"`
			MessageType string `json:"message_type"`
			Content     string `json:"content"`
		} `json:"message"`
	} `json:"event"`
}

// FeishuWebhook handles URL verification and public commands. Account mutations run
// only after resolving the chat to its linked candidate identity.
func (h *feishuHandlers) FeishuWebhook(c *fiber.Ctx) error {
	if !h.enabled() {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	var event feishuEvent
	if err := c.BodyParser(&event); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid event")
	}
	token := event.Header.Token
	if token == "" {
		token = event.Token
	}
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(h.verificationToken)) != 1 {
		return fiber.NewError(fiber.StatusForbidden, "forbidden")
	}
	if event.Type == "url_verification" {
		return c.JSON(fiber.Map{"challenge": event.Challenge})
	}
	if event.Header.EventType != "im.message.receive_v1" || event.Event.Message.MessageType != "text" {
		return c.SendStatus(fiber.StatusOK)
	}
	var content struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(event.Event.Message.Content), &content); err != nil {
		return c.SendStatus(fiber.StatusOK)
	}
	if h.handleStart(c, content.Text, event.Event.Message.ChatID) {
		return c.SendStatus(fiber.StatusOK)
	}
	reply := h.handleCommand(c, content.Text, event.Event.Message.ChatID)
	if err := h.sender.SendText(c.Context(), event.Event.Message.ChatID, reply); err != nil {
		log.Printf("feishu: send reply: %v", err)
	}
	return c.SendStatus(fiber.StatusOK)
}

func (h *feishuHandlers) handleCommand(c *fiber.Ctx, text, chatID string) string {
	userID, err := h.links.GetUserIDByFeishuChat(c.Context(), chatID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("feishu: resolve linked chat: %v", err)
		return "Account lookup failed. Try again later."
	}
	return h.commands.HandleLinked(c.Context(), text, userID)
}

func (h *feishuHandlers) handleStart(c *fiber.Ctx, text, chatID string) bool {
	if !strings.HasPrefix(text, "/start ") {
		return false
	}
	token := strings.TrimSpace(strings.TrimPrefix(text, "/start "))
	if token == "" {
		return false
	}
	userID, err := h.linkTokens.Parse(token)
	if err != nil {
		h.sender.SendText(c.Context(), chatID, "This link is invalid or expired. Request a new one on the site.")
		return true
	}
	if err := h.links.UpsertFeishuLink(c.Context(), db.UpsertFeishuLinkParams{UserID: userID, ChatID: chatID}); err != nil {
		log.Printf("feishu: link user=%d: %v", userID, err)
		h.sender.SendText(c.Context(), chatID, "Could not link this chat. Request a new link on the site.")
		return true
	}
	h.sender.SendText(c.Context(), chatID, "Linked! Public job search is available with search <keywords>.")
	return true
}
