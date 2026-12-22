package phoneauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/identity/accounts"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/pgconv"
)

const (
	codeTTL         = 5 * time.Minute
	resendInterval  = 60 * time.Second
	phoneWindow     = 24 * time.Hour
	maxPhoneSends   = 4
	maxNetworkSends = 20
	maxCodeAttempts = 5
)

// Service issues, delivers and consumes phone OTPs. Queries are atomic so limits
// hold across concurrent requests and multiple application instances.
type Service struct {
	queries  *db.Queries
	accounts *accounts.Service
	sender   Sender
	secret   string
	origin   string
	now      func() time.Time
	newCode  func() (string, error)
}

func New(queries *db.Queries, accountsService *accounts.Service, sender Sender, secret, origin string) *Service {
	return &Service{queries: queries, accounts: accountsService, sender: sender, secret: secret, origin: origin, now: time.Now, newCode: randomCode}
}

func (s *Service) Enabled() bool {
	return s != nil && s.sender != nil && s.secret != "" && s.accounts != nil
}

func (s *Service) SendCode(ctx context.Context, input, networkID string) error {
	if !s.Enabled() {
		return ErrSMSUnavailable
	}
	phone, err := NormalizePhone(input)
	if err != nil {
		return err
	}
	if networkID == "" {
		networkID = "unknown"
	}
	key := sha256.Sum256([]byte("sms:" + networkID))
	now := s.now()
	rows, err := s.queries.ConsumeSMSNetworkLimit(ctx, db.ConsumeSMSNetworkLimitParams{
		Key: hex.EncodeToString(key[:]), Now: pgconv.Instant(now), MaxCount: maxNetworkSends,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNetworkSendLimit
	}
	code, err := s.newCode()
	if err != nil {
		return err
	}
	content, err := verificationMessage(code, s.origin)
	if err != nil {
		return err
	}
	hash, err := s.codeHash(phone, code)
	if err != nil {
		return err
	}
	_, err = s.queries.IssuePhoneCode(ctx, db.IssuePhoneCodeParams{
		Phone: phone, CodeHash: hex.EncodeToString(hash), ExpiresAt: pgconv.Instant(now.Add(codeTTL)), Now: pgconv.Instant(now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		state, readErr := s.queries.GetPhoneCodeSendState(ctx, phone)
		if readErr != nil {
			return readErr
		}
		if now.Sub(state.LastSentAt.Time) < resendInterval {
			return ErrResendTooSoon
		}
		if now.Sub(state.WindowStartedAt.Time) < phoneWindow && state.SendCount >= maxPhoneSends {
			return ErrPhoneSendLimit
		}
		return ErrPhoneSendLimit
	}
	if err != nil {
		return err
	}
	if err := s.sender.Send(ctx, phone, content); err != nil {
		return errors.Join(ErrSMSDelivery, err)
	}
	return nil
}

func (s *Service) VerifyCode(ctx context.Context, input, inputCode string) (int64, error) {
	if !s.Enabled() {
		return 0, ErrSMSUnavailable
	}
	phone, err := NormalizePhone(input)
	if err != nil {
		return 0, err
	}
	if !regexp.MustCompile(`^\d{6}$`).MatchString(inputCode) {
		return 0, ErrInvalidCode
	}
	row, err := s.queries.ReadPhoneCodeForAttempt(ctx, db.ReadPhoneCodeForAttemptParams{Phone: phone, Now: pgconv.Instant(s.now())})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrInvalidCode
	}
	if err != nil {
		return 0, err
	}
	expected, err := hex.DecodeString(row)
	if err != nil {
		return 0, ErrInvalidCode
	}
	actual, err := s.codeHash(phone, inputCode)
	if err != nil {
		return 0, err
	}
	if len(actual) != len(expected) || subtle.ConstantTimeCompare(actual, expected) != 1 {
		return 0, ErrInvalidCode
	}
	deleted, err := s.queries.DeletePhoneCode(ctx, db.DeletePhoneCodeParams{Phone: phone, CodeHash: row})
	if err != nil {
		return 0, err
	}
	if deleted != 1 {
		return 0, ErrInvalidCode
	}
	return s.accounts.ResolveExternalAccount(ctx, "phone", phone)
}

func (s *Service) codeHash(phone, code string) ([]byte, error) {
	if s.secret == "" {
		return nil, ErrSMSUnavailable
	}
	mac := hmac.New(sha256.New, []byte(s.secret))
	_, _ = mac.Write([]byte(phone + ":" + code))
	return mac.Sum(nil), nil
}

func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func verificationMessage(code, origin string) (string, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("phoneauth: invalid frontend origin")
	}
	return fmt.Sprintf("Taproot verification code: %s. It expires in 5 minutes.\n@%s #%s", code, u.Hostname(), code), nil
}
