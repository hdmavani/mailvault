package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/hdmavani/mailvault/internal/apitoken"
	"github.com/hdmavani/mailvault/internal/config"
	"github.com/hdmavani/mailvault/internal/security"
	"github.com/hdmavani/mailvault/internal/user"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrAccountSuspended   = errors.New("account suspended")
	ErrInvalidToken       = errors.New("invalid token")
)

// Failed password confirmations allowed per account in each window. These
// checks run inside a signed-in session (creating an agent token, changing
// the password), where they are what stops someone holding a stolen session
// from taking over the account, so they are limited like sign-in is. The key
// is the account alone: the session already names it, and the caller's
// address adds nothing against someone who holds that session.
const (
	passwordCheckWindow      = 15 * time.Minute
	maxPasswordCheckFailures = 10
)

// TooManyAttemptsError is returned when an account has failed too many
// password confirmations; RetryAfter says when the next one is allowed
type TooManyAttemptsError struct {
	RetryAfter time.Duration
}

func (e *TooManyAttemptsError) Error() string {
	return "too many failed password attempts"
}

// Service handles authentication logic
type Service struct {
	userRepo *user.Repository
	tokens   *apitoken.Repository
	config   *config.Config

	// Agent tokens: failed lookups per client address, and requests per token
	tokenFailures *security.AttemptLimiter
	tokenRequests *security.AttemptLimiter

	// Failed password confirmations per account (VerifyPassword, ChangePassword)
	passwordChecks *security.AttemptLimiter

	// dummyHash is compared against when a username doesn't exist, so the
	// response time doesn't reveal which usernames are registered.
	dummyHash []byte
}

// NewService creates a new auth service
func NewService(userRepo *user.Repository, tokens *apitoken.Repository, cfg *config.Config) *Service {
	dummyHash, _ := bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)
	return &Service{
		userRepo:      userRepo,
		tokens:        tokens,
		config:        cfg,
		dummyHash:     dummyHash,
		tokenFailures: security.NewAttemptLimiter(maxTokenFailuresByIP, tokenWindow),
		tokenRequests: security.NewAttemptLimiter(maxRequestsPerToken, tokenWindow),

		passwordChecks: security.NewAttemptLimiter(maxPasswordCheckFailures, passwordCheckWindow),
	}
}

// VerifyPassword checks an account's current password, for actions that
// need it confirmed again even within a valid session
func (s *Service) VerifyPassword(ctx context.Context, userID, password string) error {
	_, err := s.confirmPassword(ctx, userID, password)
	return err
}

// confirmPassword checks password against the account's current one, counting
// failures against the account. Once it has failed too often it refuses
// without checking and returns a *TooManyAttemptsError.
func (s *Service) confirmPassword(ctx context.Context, userID, password string) (*user.User, error) {
	// Reserved before the check, so simultaneous guesses are all counted
	if wait := s.passwordChecks.Begin(userID); wait > 0 {
		return nil, &TooManyAttemptsError{RetryAfter: wait}
	}
	failed := false
	defer func() { s.passwordChecks.Done(userID, failed) }()

	u, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		failed = true
		return nil, ErrInvalidCredentials
	}
	return u, nil
}

// HashPassword returns the bcrypt hash stored for an account password
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(hash), nil
}

// Login verifies credentials and returns a JWT along with the signed-in user
func (s *Service) Login(ctx context.Context, username, password string) (string, *user.User, error) {
	// fetching user
	u, err := s.userRepo.GetByUsername(ctx, user.NormalizeUsername(username))
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
			return "", nil, ErrInvalidCredentials
		}
		return "", nil, fmt.Errorf("failed to fetch user: %w", err)
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Checked after the password so suspension isn't revealed to guessers
	if !u.IsActive() {
		return "", nil, ErrAccountSuspended
	}

	// Generate JWT
	token, err := s.GenerateToken(u)
	if err != nil {
		return "", nil, err
	}

	if err := s.userRepo.TouchLastLogin(ctx, u.ID); err == nil {
		now := time.Now()
		u.LastLoginAt = &now
	}

	return token, u, nil
}

// GenerateToken creates a new JWT for a user
func (s *Service) GenerateToken(u *user.User) (string, error) {
	expirationTime := time.Now().Add(24 * time.Hour)
	claims := &Claims{
		UserID:       u.ID,
		Username:     u.Username,
		Role:         u.Role,
		TokenVersion: u.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "mail-service-backend",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(s.config.Auth.JWTSecret))
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, nil
}

// ParseToken validates a JWT and returns its claims
func (s *Service) ParseToken(tokenString string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		return []byte(s.config.Auth.JWTSecret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ChangePassword verifies the old password and sets the new one. The change
// revokes every existing login token for the account, including the one used
// for this request, so it returns a fresh token for the caller to keep using.
// It also revokes all of the account's agent tokens.
func (s *Service) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) (string, error) {
	if _, err := s.confirmPassword(ctx, userID, oldPassword); err != nil {
		return "", err
	}

	if err := user.ValidatePassword(newPassword); err != nil {
		return "", err
	}
	newHash, err := HashPassword(newPassword)
	if err != nil {
		return "", err
	}

	if err := s.userRepo.UpdatePassword(ctx, userID, newHash); err != nil {
		return "", fmt.Errorf("failed to update password: %w", err)
	}
	// Agent tokens go too: a password change is how an account is taken back
	// after a compromise, and a token minted by an intruder must not survive it
	if _, err := s.tokens.RevokeAllForUser(ctx, userID); err != nil {
		return "", err
	}

	// Reload for the bumped token_version
	u, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("failed to reload user: %w", err)
	}
	return s.GenerateToken(u)
}
