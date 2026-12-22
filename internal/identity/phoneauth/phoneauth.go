// Package phoneauth implements phone-number OTP sign-in with bounded SMS delivery.
package phoneauth

import (
	"errors"
	"regexp"
	"strings"
)

var (
	ErrInvalidPhone     = errors.New("phoneauth: invalid phone")
	ErrInvalidCode      = errors.New("phoneauth: invalid or expired code")
	ErrResendTooSoon    = errors.New("phoneauth: resend too soon")
	ErrPhoneSendLimit   = errors.New("phoneauth: phone send limit reached")
	ErrNetworkSendLimit = errors.New("phoneauth: network send limit reached")
	ErrSMSUnavailable   = errors.New("phoneauth: SMS delivery is not configured")
	ErrSMSDelivery      = errors.New("phoneauth: SMS delivery failed")
)

var mainlandPhone = regexp.MustCompile(`^1[3-9]\d{9}$`)

// NormalizePhone accepts the original supported mainland-China forms and returns
// the stable identity stored in user_identities.
func NormalizePhone(input string) (string, error) {
	phone := strings.TrimSpace(input)
	phone = strings.NewReplacer(" ", "", "(", "", ")", "", "-", "").Replace(phone)
	phone = strings.TrimPrefix(phone, "+86")
	phone = strings.TrimPrefix(phone, "0086")
	if !mainlandPhone.MatchString(phone) {
		return "", ErrInvalidPhone
	}
	return phone, nil
}
