package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
)

var (
	ErrEmailExists         = errors.New("email already registered")
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrInvalidToken        = errors.New("invalid or expired token")
	ErrTokenReuseDetected  = errors.New("refresh token reuse detected")
	ErrInvalidTOTP         = errors.New("invalid 2FA code")
	ErrTOTPNotConfigured   = errors.New("2FA setup has not been initiated")
	ErrTOTPAlreadyEnabled  = errors.New("2FA is already enabled")
	ErrSessionNotFound     = errors.New("session not found")
)

type UserDTO struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	BaseCurrency string    `json:"base_currency"`
	Timezone     string    `json:"timezone"`
	TOTPEnabled  bool      `json:"totp_enabled"`
}

type AuthResult struct {
	Requires2FA    bool     `json:"requires_2fa"`
	ChallengeToken string   `json:"challenge_token,omitempty"`
	AccessToken    string   `json:"access_token,omitempty"`
	User           *UserDTO `json:"user,omitempty"`
	RefreshToken   string   `json:"-"` // set in HttpOnly cookie, never in JSON body
}

type Setup2FAResult struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
}

type SessionDTO struct {
	ID         uuid.UUID `json:"id"`
	DeviceInfo string    `json:"device_info"`
	IPAddress  string    `json:"ip_address"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
}

type ClientMeta struct {
	IPAddress string
	UserAgent string
}

type Service struct {
	pool             *pgxpool.Pool
	q                *sqlc.Queries
	tokens           *TokenManager
	cipher           *crypto.Cipher
	now              func() time.Time
	onUserRegistered func(ctx context.Context, userID uuid.UUID, baseCurrency string) error
}

// SetOnUserRegistered registers a hook executed right after a new user account is created
// (used to seed default accounts and categories without tight module coupling).
func (s *Service) SetOnUserRegistered(fn func(ctx context.Context, userID uuid.UUID, baseCurrency string) error) {
	s.onUserRegistered = fn
}

func NewService(pool *pgxpool.Pool, tokens *TokenManager, cipher *crypto.Cipher) *Service {
	return &Service{
		pool:   pool,
		q:      sqlc.New(pool),
		tokens: tokens,
		cipher: cipher,
		now:    time.Now,
	}
}

// ValidateAccessToken implements middleware.TokenValidator.
func (s *Service) ValidateAccessToken(tokenStr string) (uuid.UUID, error) {
	claims, err := s.tokens.ParseAndValidate(tokenStr, TokenTypeAccess)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return claims.UserID, nil
}

func (s *Service) Register(ctx context.Context, email, password, displayName, baseCurrency, timezone string, meta ClientMeta) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if baseCurrency == "" {
		baseCurrency = "TWD"
	}
	if timezone == "" {
		timezone = "Asia/Taipei"
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	user, err := s.q.CreateUser(ctx, sqlc.CreateUserParams{
		ID:           uuid.New(),
		Email:        email,
		PasswordHash: hash,
		DisplayName:  strings.TrimSpace(displayName),
		BaseCurrency: strings.ToUpper(baseCurrency),
		Timezone:     timezone,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrEmailExists
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	if s.onUserRegistered != nil {
		if err := s.onUserRegistered(ctx, user.ID, strings.TrimSpace(user.BaseCurrency)); err != nil {
			return nil, fmt.Errorf("seed user defaults: %w", err)
		}
	}

	s.logAudit(ctx, uuid.NullUUID{UUID: user.ID, Valid: true}, "REGISTER", meta, nil)
	return s.issueSession(ctx, user.ID, newUserDTO(user.ID, user.Email, user.DisplayName, user.BaseCurrency, user.Timezone, user.TotpEnabled), uuid.New(), meta)
}

func (s *Service) Login(ctx context.Context, email, password string, meta ClientMeta) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.logAudit(ctx, uuid.NullUUID{}, "LOGIN_FAIL", meta, map[string]any{"email": email, "reason": "not_found"})
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("get user by email: %w", err)
	}

	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		s.logAudit(ctx, uuid.NullUUID{UUID: user.ID, Valid: true}, "LOGIN_FAIL", meta, map[string]any{"reason": "wrong_password"})
		return nil, ErrInvalidCredentials
	}

	if user.TotpEnabled {
		challenge, err := s.tokens.Issue2FAChallengeToken(user.ID)
		if err != nil {
			return nil, fmt.Errorf("issue 2fa challenge: %w", err)
		}
		return &AuthResult{
			Requires2FA:    true,
			ChallengeToken: challenge,
		}, nil
	}

	s.logAudit(ctx, uuid.NullUUID{UUID: user.ID, Valid: true}, "LOGIN_SUCCESS", meta, nil)
	return s.issueSession(ctx, user.ID, newUserDTO(user.ID, user.Email, user.DisplayName, user.BaseCurrency, user.Timezone, user.TotpEnabled), uuid.New(), meta)
}

func (s *Service) Login2FA(ctx context.Context, challengeToken, code string, meta ClientMeta) (*AuthResult, error) {
	claims, err := s.tokens.ParseAndValidate(challengeToken, TokenType2FAChallenge)
	if err != nil {
		return nil, ErrInvalidToken
	}

	user, err := s.q.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	if !user.TotpEnabled || len(user.TotpSecretEnc) == 0 {
		return nil, ErrTOTPNotConfigured
	}

	secretBytes, err := s.cipher.Decrypt(user.TotpSecretEnc, user.TotpSecretNonce, []byte(user.ID.String()))
	if err != nil {
		return nil, fmt.Errorf("decrypt totp secret: %w", err)
	}

	valid := ValidateTOTP(code, string(secretBytes), s.now())
	usedRecovery := false
	if !valid {
		remaining, matched := ConsumeRecoveryCode(code, user.RecoveryCodesHash)
		if !matched {
			s.logAudit(ctx, uuid.NullUUID{UUID: user.ID, Valid: true}, "LOGIN_2FA_FAIL", meta, nil)
			return nil, ErrInvalidTOTP
		}
		usedRecovery = true
		if err := s.q.UpdateUserRecoveryCodes(ctx, sqlc.UpdateUserRecoveryCodesParams{
			ID:                user.ID,
			RecoveryCodesHash: remaining,
		}); err != nil {
			return nil, fmt.Errorf("consume recovery code: %w", err)
		}
	}

	s.logAudit(ctx, uuid.NullUUID{UUID: user.ID, Valid: true}, "LOGIN_SUCCESS", meta, map[string]any{"2fa": true, "recovery_code": usedRecovery})
	return s.issueSession(ctx, user.ID, newUserDTO(user.ID, user.Email, user.DisplayName, user.BaseCurrency, user.Timezone, user.TotpEnabled), uuid.New(), meta)
}

// Refresh rotates the refresh token and revokes the entire token family if reuse is detected.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken string, meta ClientMeta) (*AuthResult, error) {
	if rawRefreshToken == "" {
		return nil, ErrInvalidToken
	}

	tokenHash := HashToken(rawRefreshToken)
	stored, err := s.q.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidToken
		}
		return nil, fmt.Errorf("get refresh token: %w", err)
	}

	// Reuse Detection: a previously revoked token was presented again!
	if stored.RevokedAt.Valid {
		_ = s.q.RevokeRefreshTokenFamily(ctx, stored.FamilyID)
		s.logAudit(ctx, uuid.NullUUID{UUID: stored.UserID, Valid: true}, "REFRESH_TOKEN_REUSE", meta, map[string]any{
			"family_id": stored.FamilyID.String(),
		})
		return nil, ErrTokenReuseDetected
	}

	if s.now().After(stored.ExpiresAt.Time) {
		return nil, ErrInvalidToken
	}

	if err := s.q.RevokeRefreshTokenByID(ctx, stored.ID); err != nil {
		return nil, fmt.Errorf("revoke old refresh token: %w", err)
	}

	user, err := s.q.GetUserByID(ctx, stored.UserID)
	if err != nil {
		return nil, ErrInvalidToken
	}

	return s.issueSession(ctx, user.ID, newUserDTO(user.ID, user.Email, user.DisplayName, user.BaseCurrency, user.Timezone, user.TotpEnabled), stored.FamilyID, meta)
}

func (s *Service) Logout(ctx context.Context, rawRefreshToken string, userID uuid.NullUUID, meta ClientMeta) error {
	if rawRefreshToken != "" {
		stored, err := s.q.GetRefreshTokenByHash(ctx, HashToken(rawRefreshToken))
		if err == nil && !stored.RevokedAt.Valid {
			_ = s.q.RevokeRefreshTokenByID(ctx, stored.ID)
			if !userID.Valid {
				userID = uuid.NullUUID{UUID: stored.UserID, Valid: true}
			}
		}
	}
	s.logAudit(ctx, userID, "LOGOUT", meta, nil)
	return nil
}

func (s *Service) GetMe(ctx context.Context, userID uuid.UUID) (*UserDTO, error) {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return nil, ErrInvalidToken
	}
	return newUserDTO(user.ID, user.Email, user.DisplayName, user.BaseCurrency, user.Timezone, user.TotpEnabled), nil
}

func (s *Service) ListSessions(ctx context.Context, userID uuid.UUID) ([]SessionDTO, error) {
	rows, err := s.q.ListActiveSessionsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	res := make([]SessionDTO, 0, len(rows))
	for _, r := range rows {
		ipStr := ""
		if r.IpAddress != nil {
			ipStr = r.IpAddress.String()
		}
		res = append(res, SessionDTO{
			ID:         r.ID,
			DeviceInfo: r.DeviceInfo.String,
			IPAddress:  ipStr,
			ExpiresAt:  r.ExpiresAt.Time,
			CreatedAt:  r.CreatedAt.Time,
		})
	}
	return res, nil
}

// RevokeSession enforces tenant isolation by requiring both sessionID and userID to match.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	affected, err := s.q.RevokeSessionByUserAndID(ctx, sqlc.RevokeSessionByUserAndIDParams{
		ID:     sessionID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	if affected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (s *Service) Setup2FA(ctx context.Context, userID uuid.UUID) (*Setup2FAResult, error) {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return nil, ErrInvalidToken
	}
	if user.TotpEnabled {
		return nil, ErrTOTPAlreadyEnabled
	}

	secret, url, err := GenerateTOTP(user.Email)
	if err != nil {
		return nil, err
	}

	ct, nonce, err := s.cipher.Encrypt([]byte(secret), []byte(user.ID.String()))
	if err != nil {
		return nil, fmt.Errorf("encrypt totp secret: %w", err)
	}

	if err := s.q.SetUserPendingTOTP(ctx, sqlc.SetUserPendingTOTPParams{
		ID:              user.ID,
		TotpSecretEnc:   ct,
		TotpSecretNonce: nonce,
	}); err != nil {
		return nil, fmt.Errorf("store pending totp: %w", err)
	}

	return &Setup2FAResult{Secret: secret, OTPAuthURL: url}, nil
}

func (s *Service) Verify2FA(ctx context.Context, userID uuid.UUID, code string, meta ClientMeta) ([]string, error) {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return nil, ErrInvalidToken
	}
	if len(user.TotpSecretEnc) == 0 {
		return nil, ErrTOTPNotConfigured
	}

	secretBytes, err := s.cipher.Decrypt(user.TotpSecretEnc, user.TotpSecretNonce, []byte(user.ID.String()))
	if err != nil {
		return nil, fmt.Errorf("decrypt totp secret: %w", err)
	}

	if !ValidateTOTP(code, string(secretBytes), s.now()) {
		return nil, ErrInvalidTOTP
	}

	plainCodes, hashes, err := GenerateRecoveryCodes()
	if err != nil {
		return nil, err
	}

	if err := s.q.EnableUserTOTP(ctx, sqlc.EnableUserTOTPParams{
		ID:                user.ID,
		RecoveryCodesHash: hashes,
	}); err != nil {
		return nil, fmt.Errorf("enable totp: %w", err)
	}

	s.logAudit(ctx, uuid.NullUUID{UUID: user.ID, Valid: true}, "2FA_ENABLED", meta, nil)
	return plainCodes, nil
}

func (s *Service) Disable2FA(ctx context.Context, userID uuid.UUID, password string, meta ClientMeta) error {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return ErrInvalidToken
	}
	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		return ErrInvalidCredentials
	}
	if err := s.q.DisableUserTOTP(ctx, user.ID); err != nil {
		return fmt.Errorf("disable totp: %w", err)
	}
	s.logAudit(ctx, uuid.NullUUID{UUID: user.ID, Valid: true}, "2FA_DISABLED", meta, nil)
	return nil
}

func (s *Service) issueSession(ctx context.Context, userID uuid.UUID, dto *UserDTO, familyID uuid.UUID, meta ClientMeta) (*AuthResult, error) {
	accessToken, err := s.tokens.IssueAccessToken(userID)
	if err != nil {
		return nil, fmt.Errorf("issue access token: %w", err)
	}
	rawRefresh, refreshHash, err := GenerateOpaqueToken()
	if err != nil {
		return nil, err
	}

	_, err = s.q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		ID:         uuid.New(),
		UserID:     userID,
		FamilyID:   familyID,
		TokenHash:  refreshHash,
		DeviceInfo: pgtype.Text{String: truncate(meta.UserAgent, 250), Valid: meta.UserAgent != ""},
		IpAddress:  parseIPAddr(meta.IPAddress),
		ExpiresAt:  pgtype.Timestamptz{Time: s.now().Add(RefreshTokenTTL), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}

	return &AuthResult{
		Requires2FA:  false,
		AccessToken:  accessToken,
		User:         dto,
		RefreshToken: rawRefresh,
	}, nil
}

func (s *Service) logAudit(ctx context.Context, userID uuid.NullUUID, action string, meta ClientMeta, extra map[string]any) {
	var rawMeta []byte
	if extra != nil {
		rawMeta, _ = json.Marshal(extra)
	}
	_ = s.q.CreateAuditLog(ctx, sqlc.CreateAuditLogParams{
		ID:        uuid.New(),
		UserID:    userID,
		Action:    action,
		IpAddress: parseIPAddr(meta.IPAddress),
		UserAgent: pgtype.Text{String: truncate(meta.UserAgent, 500), Valid: meta.UserAgent != ""},
		Metadata:  rawMeta,
	})
}

func newUserDTO(id uuid.UUID, email, displayName, baseCurrency, timezone string, totpEnabled bool) *UserDTO {
	return &UserDTO{
		ID:           id,
		Email:        email,
		DisplayName:  displayName,
		BaseCurrency: strings.TrimSpace(baseCurrency),
		Timezone:     timezone,
		TOTPEnabled:  totpEnabled,
	}
}

func parseIPAddr(raw string) *netip.Addr {
	if raw == "" {
		return nil
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return nil
	}
	return &addr
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
