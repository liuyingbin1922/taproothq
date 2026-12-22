package handler

import (
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/identity/phoneauth"
)

// PhoneAuthStatus reports whether this deployment can deliver SMS codes.
func (h *authHandlers) PhoneAuthStatus(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"data": fiber.Map{"enabled": h.phoneAuth.Enabled()}})
}

// SendPhoneCode issues and delivers a code behind the same-origin gate and the
// service's phone/network limits. Raw codes and phone numbers are never logged.
func (h *authHandlers) SendPhoneCode(c *fiber.Ctx) error {
	var in struct {
		Phone string `json:"phone"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.phoneAuth.SendCode(c.Context(), in.Phone, c.IP()); err != nil {
		return phoneAuthError(err)
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"sent": true, "resend_after_seconds": 60}})
}

// VerifyPhoneCode spends the code and starts the same session used by password/OAuth login.
func (h *authHandlers) VerifyPhoneCode(c *fiber.Ctx) error {
	var in struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	userID, err := h.phoneAuth.VerifyCode(c.Context(), in.Phone, in.Code)
	if err != nil {
		return phoneAuthError(err)
	}
	if err := h.setSession(c, userID); err != nil {
		return err
	}
	user, err := h.accounts.UserByID(c.Context(), userID)
	if err != nil {
		return accountsError(err)
	}
	return c.JSON(fiber.Map{"data": h.toUserResponseWithTier(c.Context(), user)})
}

func phoneAuthError(err error) error {
	switch {
	case errors.Is(err, phoneauth.ErrInvalidPhone):
		return fiber.NewError(fiber.StatusBadRequest, "enter a valid mainland China phone number")
	case errors.Is(err, phoneauth.ErrInvalidCode):
		return fiber.NewError(fiber.StatusUnauthorized, "invalid or expired code")
	case errors.Is(err, phoneauth.ErrResendTooSoon):
		return fiber.NewError(fiber.StatusTooManyRequests, "wait 60 seconds before requesting another code")
	case errors.Is(err, phoneauth.ErrPhoneSendLimit):
		return fiber.NewError(fiber.StatusTooManyRequests, "too many codes for this phone; try again in 24 hours")
	case errors.Is(err, phoneauth.ErrNetworkSendLimit):
		return fiber.NewError(fiber.StatusTooManyRequests, "too many verification requests from this network")
	case errors.Is(err, phoneauth.ErrSMSUnavailable):
		return fiber.NewError(fiber.StatusServiceUnavailable, "phone sign-in is not configured")
	case errors.Is(err, phoneauth.ErrSMSDelivery):
		log.Printf("phone auth: SMS delivery failed: %v", err)
		return fiber.NewError(fiber.StatusBadGateway, "could not send the code; try again")
	default:
		return err
	}
}
