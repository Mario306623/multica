package handler

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/analytics"
	"github.com/multica-ai/multica/server/internal/auth"
	"github.com/multica-ai/multica/server/internal/logger"
	obsmetrics "github.com/multica-ai/multica/server/internal/metrics"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// SignupError represents signup restriction errors
type SignupError struct {
	Message string
}

func (e SignupError) Error() string {
	return e.Message
}

var ErrSignupProhibited = SignupError{Message: "user registration is disabled on this self-hosted instance"}
var ErrEmailNotAllowed = SignupError{Message: "email address or domain not allowed on this instance"}

const (
	googleLoginCodeAccountDisabled     = "account_disabled"
	googleLoginCodeSignupProhibited    = "signup_prohibited"
	googleLoginCodeEmailNotAllowed     = "email_not_allowed"
	googleLoginCodeAccountWithoutEmail = "google_account_no_email"
	googleLoginCodeInvalidOAuthCode    = "oauth_code_invalid"
)

const (
	// Per-email cross-code lockout defaults: after 10 consecutive failed
	// verification attempts across one or more codes, lock the email for 15m
	// so requesting fresh codes cannot bypass the per-code 5-attempt cap.
	defaultVerificationEmailLockoutThreshold = 10
	defaultVerificationEmailLockoutDuration  = 15 * time.Minute

	// Per-email password lockout defaults. The per-IP rate limiter bounds one
	// client; this bounds a guessing run spread across many.
	defaultPasswordLoginLockoutThreshold = 10
	defaultPasswordLoginLockoutDuration  = 15 * time.Minute

	// At most one code per email and flow per cooldown.
	verificationCodeCooldown = 60 * time.Second
	verificationCodeTTL      = 10 * time.Minute

	// The single answer every failed password sign-in gets, so the endpoint
	// cannot be used to learn which addresses have accounts.
	invalidCredentialsMessage = "invalid email or password"
)

// supportedLanguages mirrors `SUPPORTED_LOCALES` in packages/core/i18n/types.ts.
// Keep both lists in sync when adding a locale — the user-controlled `language`
// field round-trips through GetMe back into i18n.changeLanguage(), so without
// validation an arbitrary string would persist and echo to every device.
var supportedLanguages = map[string]struct{}{
	"en":      {},
	"zh-Hans": {},
}

type UserResponse struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	AvatarURL *string `json:"avatar_url"`
	Language  *string `json:"language"`
	// Pinned IANA tz; nil = no preference (use browser-detected tz).
	Timezone                *string         `json:"timezone"`
	OnboardedAt             *string         `json:"onboarded_at"`
	OnboardingQuestionnaire json.RawMessage `json:"onboarding_questionnaire"`
	ProfileDescription      string          `json:"profile_description"`
	// Always serialized (null when unset): clients treat a missing key as
	// "server cannot track What's new" and suppress the auto-opening card.
	WhatsNewSeenVersion *string `json:"whats_new_seen_version"`
	// Star prompt bookkeeping. The count is always serialized: clients treat
	// a missing key as "server cannot track the prompt" and never show it.
	StarPromptShownCount  int32   `json:"star_prompt_shown_count"`
	StarPromptLastShownAt *string `json:"star_prompt_last_shown_at"`
	StarPromptStarredAt   *string `json:"star_prompt_starred_at"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
}

// MaxProfileDescriptionLen caps the user-supplied profile_description body.
// Picked at 2000 chars per MUL-2406: enough room for role / stack / a few
// preferences, short enough that injecting it into every agent brief
// doesn't move the needle on prompt cost.
const MaxProfileDescriptionLen = 2000

func (h *Handler) userToResponse(u db.User) UserResponse {
	// JSONB column is []byte with DEFAULT '{}', so it's never nil at the DB
	// level. Defensive coalesce just in case a future ALTER makes the column
	// nullable and some row comes back with no default applied.
	q := u.OnboardingQuestionnaire
	if len(q) == 0 {
		q = []byte("{}")
	}
	return UserResponse{
		ID:                      uuidToString(u.ID),
		Name:                    u.Name,
		Email:                   u.Email,
		AvatarURL:               h.resolveAvatarURLPtr(textToPtr(u.AvatarUrl)),
		Language:                textToPtr(u.Language),
		Timezone:                textToPtr(u.Timezone),
		OnboardedAt:             timestampToPtr(u.OnboardedAt),
		OnboardingQuestionnaire: json.RawMessage(q),
		ProfileDescription:      u.ProfileDescription,
		WhatsNewSeenVersion:     textToPtr(u.WhatsNewSeenVersion),
		StarPromptShownCount:    u.StarPromptShownCount,
		StarPromptLastShownAt:   timestampToPtr(u.StarPromptLastShownAt),
		StarPromptStarredAt:     timestampToPtr(u.StarPromptStarredAt),
		CreatedAt:               timestampToString(u.CreatedAt),
		UpdatedAt:               timestampToString(u.UpdatedAt),
	}
}

type LoginResponse struct {
	Token string       `json:"token"`
	User  UserResponse `json:"user"`
}

type EmailRequest struct {
	Email string `json:"email"`
}

type SignupRequest struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type ResetPasswordRequest struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

var (
	errVerificationCodeRateLimited = errors.New("please wait before requesting another code")
	errInvalidVerificationCode     = errors.New("invalid or expired code")
	errVerificationLockedOut       = errors.New("too many failed attempts, please try again later")
)

func generateCode() (string, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	n := binary.BigEndian.Uint32(buf[:]) % 1000000
	return fmt.Sprintf("%06d", n), nil
}

// defaultUserName derives the display name a new account starts with.
func defaultUserName(email string) string {
	if at := strings.Index(email, "@"); at > 0 {
		return email[:at]
	}
	return email
}

func (h *Handler) verificationLockoutPolicy() (threshold int32, duration time.Duration) {
	threshold = defaultVerificationEmailLockoutThreshold
	if h.VerificationLockoutThreshold > 0 {
		threshold = int32(h.VerificationLockoutThreshold)
	}
	duration = defaultVerificationEmailLockoutDuration
	if h.VerificationLockoutDuration > 0 {
		duration = h.VerificationLockoutDuration
	}
	return threshold, duration
}

func (h *Handler) recordVerificationFailure(ctx context.Context, email string) {
	threshold, duration := h.verificationLockoutPolicy()
	if _, err := h.Queries.RecordVerificationCodeFailure(ctx, db.RecordVerificationCodeFailureParams{
		Email:            email,
		LockoutThreshold: threshold,
		LockoutSeconds:   duration.Seconds(),
	}); err != nil {
		slog.Warn("failed to record verification code failure", "email", email, "error", err)
	}
}

func (h *Handler) passwordLoginLockoutPolicy() (threshold int32, duration time.Duration) {
	threshold = defaultPasswordLoginLockoutThreshold
	if h.PasswordLoginLockoutThreshold > 0 {
		threshold = int32(h.PasswordLoginLockoutThreshold)
	}
	duration = defaultPasswordLoginLockoutDuration
	if h.PasswordLoginLockoutDuration > 0 {
		duration = h.PasswordLoginLockoutDuration
	}
	return threshold, duration
}

func (h *Handler) recordPasswordLoginFailure(ctx context.Context, email string) {
	threshold, duration := h.passwordLoginLockoutPolicy()
	if _, err := h.Queries.RecordPasswordLoginFailure(ctx, db.RecordPasswordLoginFailureParams{
		Email:            email,
		LockoutThreshold: threshold,
		LockoutSeconds:   duration.Seconds(),
	}); err != nil {
		slog.Warn("failed to record password login failure", "email", email, "error", err)
	}
}

// passwordLoginLockedFor reports how long an address must wait before another
// password attempt. An unreadable lockout row counts as unlocked: the per-IP
// rate limiter still bounds the request, and refusing every sign-in on a
// database blip would lock out the whole instance.
func (h *Handler) passwordLoginLockedFor(ctx context.Context, email string) (time.Duration, bool) {
	lockout, err := h.Queries.GetPasswordLoginLockout(ctx, email)
	if err != nil {
		if !isNotFound(err) {
			slog.Warn("failed to read password login lockout", "email", email, "error", err)
		}
		return 0, false
	}
	if !lockout.LockedUntil.Valid || !lockout.LockedUntil.Time.After(time.Now()) {
		return 0, false
	}
	return time.Until(lockout.LockedUntil.Time), true
}

// dummyPasswordHash gives an unknown address, and an account that has no
// password yet, the same hashing cost as a real check, so response time does
// not reveal which addresses have accounts.
var dummyPasswordHash = sync.OnceValue(func() string {
	hash, err := auth.HashPassword("multica-timing-equalizer")
	if err != nil {
		panic("auth: hash dummy password: " + err.Error())
	}
	return hash
})

func (h *Handler) issueJWT(user db.User) (string, error) {
	if auth.IsTemporarilyDisabledUser(uuidToString(user.ID), user.Email) {
		return "", auth.ErrTemporarilyDisabledUser
	}
	// `sid` identifies this login for as long as it lasts: sliding renewal
	// copies it forward, so it stays put while `exp` moves. The CSRF token is
	// bound to it rather than to the token string, which is what lets the
	// auth cookie be re-issued mid-session without invalidating CSRF tokens
	// other tabs are already holding (MUL-7436).
	sid, err := auth.NewSessionID()
	if err != nil {
		return "", err
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":   uuidToString(user.ID),
		"email": user.Email,
		"name":  user.Name,
		"sid":   sid,
		"exp":   time.Now().Add(auth.AuthTokenTTL()).Unix(),
		"iat":   time.Now().Unix(),
	})
	return token.SignedString(auth.JWTSecret())
}

// findOrCreateUser returns the existing user for an email, or creates one if
// none exists. isNew reports whether this call created the user — the signup
// event fires on that edge, covering both the verification-code and Google
// OAuth entry points.
func (h *Handler) findOrCreateUser(ctx context.Context, email string) (user db.User, isNew bool, err error) {
	if auth.IsTemporarilyDisabledUserEmail(email) {
		return db.User{}, false, auth.ErrTemporarilyDisabledUser
	}
	if !auth.IsEmailAccessAllowed(email) {
		return db.User{}, false, ErrEmailNotAllowed
	}

	user, err = h.Queries.GetUserByEmail(ctx, email)
	isNew = isNotFound(err)
	if err != nil && !isNew {
		return db.User{}, false, err
	}
	if !isNew && auth.IsTemporarilyDisabledUser(uuidToString(user.ID), user.Email) {
		return db.User{}, false, auth.ErrTemporarilyDisabledUser
	}

	if err := h.checkSignupAllowed(ctx, email, isNew); err != nil {
		return db.User{}, false, err
	}

	if !isNew {
		return user, false, nil
	}

	name := defaultUserName(email)
	created, err := h.Queries.CreateUser(ctx, db.CreateUserParams{
		Name:  name,
		Email: email,
	})
	if err != nil {
		return db.User{}, false, err
	}
	return created, true, nil
}

// signupSourceFromRequest reads the attribution cookie the web frontend
// sets on the first pageview (UTM + referrer bundle). The frontend writes
// a JSON string URL-encoded into the cookie value — Go does not
// auto-decode Cookie.Value, so we have to unescape here before the string
// lands in PostHog. Missing cookie / decode failures collapse to the
// empty string; that simply omits signup_source from the event rather
// than sending percent-encoded garbage. Never fall back to r.Referer() —
// the frontend has already sanitised attribution and a raw referer can
// leak OAuth code/state from the callback URL.
//
// The cap is the server-side defence against a client that manages to set
// an oversize cookie; it matches SIGNUP_SOURCE_MAX_LEN on the frontend.
const signupSourceMaxLen = 512

func signupSourceFromRequest(r *http.Request) string {
	c, err := r.Cookie("multica_signup_source")
	if err != nil || c == nil {
		return ""
	}
	decoded, err := url.QueryUnescape(c.Value)
	if err != nil {
		return ""
	}
	if len(decoded) > signupSourceMaxLen {
		return ""
	}
	return decoded
}

func (h *Handler) checkSignupAllowed(ctx context.Context, email string, isNewUser bool) error {
	if !isNewUser {
		return nil // existing users always allowed to log in
	}

	email = strings.ToLower(email)
	domain := ""
	if at := strings.Index(email, "@"); at > 0 {
		domain = email[at+1:]
	}

	// 1. explicit email allowlist always wins
	if len(h.cfg.AllowedEmails) > 0 && contains(h.cfg.AllowedEmails, email) {
		return nil
	}

	// 2. domain allowlist always wins
	if len(h.cfg.AllowedEmailDomains) > 0 && contains(h.cfg.AllowedEmailDomains, domain) {
		return nil
	}

	// 3. unrestricted signup needs no invitation lookup.
	if h.cfg.AllowSignup && len(h.cfg.AllowedEmailDomains) == 0 && len(h.cfg.AllowedEmails) == 0 {
		return nil
	}

	// 4. A live invitation is an implicit per-email signup allowance. This
	// also permits invited emails outside configured allowlists, regardless
	// of ALLOW_SIGNUP. Recheck at account creation in findOrCreateUser.
	invited, err := h.Queries.HasPendingInvitationForEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("check pending invitation for signup: %w", err)
	}
	if invited {
		return nil
	}

	if !h.cfg.AllowSignup {
		return ErrSignupProhibited
	}
	return ErrEmailNotAllowed
}

func contains(slice []string, s string) bool {
	for _, item := range slice {
		if strings.EqualFold(item, s) {
			return true
		}
	}
	return false
}

func normalizeAuthEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// decodeEmailRequest reads the single-field body both code-sending endpoints
// take, answering the request itself when the address is unusable.
func decodeEmailRequest(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req EmailRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return "", false
	}
	email := normalizeAuthEmail(req.Email)
	if email == "" {
		writeError(w, http.StatusBadRequest, "email is required")
		return "", false
	}
	return email, true
}

// checkEmailMayAuthenticate refuses an address this instance will not let sign
// in at all, before any code is sent or any password is checked.
func checkEmailMayAuthenticate(w http.ResponseWriter, email string) bool {
	if auth.IsTemporarilyDisabledUserEmail(email) {
		writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
		return false
	}
	if !auth.IsEmailAccessAllowed(email) {
		writeError(w, http.StatusForbidden, ErrEmailNotAllowed.Error())
		return false
	}
	return true
}

// writeSignupRestriction maps a checkSignupAllowed error onto its response.
func writeSignupRestriction(w http.ResponseWriter, r *http.Request, email string, err error) {
	var signupErr SignupError
	if errors.As(err, &signupErr) {
		writeError(w, http.StatusForbidden, signupErr.Error())
		return
	}
	slog.Warn("signup eligibility check failed", append(logger.RequestAttrs(r), "error", err, "email", email)...)
	writeError(w, http.StatusInternalServerError, "failed to check signup eligibility")
}

// writeTooManyAttempts answers a locked-out address with the wait it must
// observe.
func writeTooManyAttempts(w http.ResponseWriter, lockedFor time.Duration) {
	seconds := int(math.Ceil(lockedFor.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeError(w, http.StatusTooManyRequests, errVerificationLockedOut.Error())
}

// issueVerificationCode mints and delivers a code for one flow. Only the newest
// code for that flow and address can be redeemed, and at most one can be
// requested per cooldown.
func (h *Handler) issueVerificationCode(ctx context.Context, email, purpose string) error {
	latest, err := h.Queries.GetLatestCodeByEmail(ctx, db.GetLatestCodeByEmailParams{
		Email:   email,
		Purpose: purpose,
	})
	if err == nil && time.Since(latest.CreatedAt.Time) < verificationCodeCooldown {
		return errVerificationCodeRateLimited
	}
	if err != nil && !isNotFound(err) {
		return err
	}

	code, err := generateCode()
	if err != nil {
		return err
	}
	// Invalidate prior unused codes for this flow so only the newest one can be
	// redeemed.
	if err := h.Queries.InvalidateActiveVerificationCodes(ctx, db.InvalidateActiveVerificationCodesParams{
		Email:   email,
		Purpose: purpose,
	}); err != nil {
		return err
	}
	if _, err := h.Queries.CreateVerificationCode(ctx, db.CreateVerificationCodeParams{
		Email:     email,
		CodeHash:  auth.HashVerificationCode(email, code),
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(verificationCodeTTL), Valid: true},
		Purpose:   purpose,
	}); err != nil {
		return err
	}
	if err := h.EmailService.SendVerificationCode(email, code, purpose); err != nil {
		slog.Error("failed to send verification code", "email", email, "purpose", purpose, "error", err)
		return err
	}

	// Best-effort cleanup of expired codes and stale lockout rows.
	_ = h.Queries.DeleteExpiredVerificationCodes(ctx)
	_ = h.Queries.DeleteExpiredVerificationCodeLockouts(ctx)
	return nil
}

func writeIssueCodeError(w http.ResponseWriter, err error) {
	if errors.Is(err, errVerificationCodeRateLimited) {
		writeError(w, http.StatusTooManyRequests, err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, "failed to send verification code")
}

// SendSignupCode starts registration: it emails a code only the signup flow can
// redeem. An address that already has an account is refused here rather than
// after the user has typed a code.
func (h *Handler) SendSignupCode(w http.ResponseWriter, r *http.Request) {
	email, ok := decodeEmailRequest(w, r)
	if !ok {
		return
	}
	if !checkEmailMayAuthenticate(w, email) {
		return
	}

	ctx := r.Context()
	if _, err := h.Queries.GetUserByEmail(ctx, email); err == nil {
		writeError(w, http.StatusConflict, "an account with this email already exists")
		return
	} else if !isNotFound(err) {
		writeError(w, http.StatusInternalServerError, "failed to lookup user")
		return
	}
	if err := h.checkSignupAllowed(ctx, email, true); err != nil {
		writeSignupRestriction(w, r, email, err)
		return
	}

	if err := h.issueVerificationCode(ctx, email, auth.VerificationPurposeSignup); err != nil {
		writeIssueCodeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Verification code sent"})
}

// SendPasswordResetCode emails a code only the password-reset flow can redeem.
// An unknown address answers exactly like a known one, so the endpoint does not
// reveal which addresses have accounts.
func (h *Handler) SendPasswordResetCode(w http.ResponseWriter, r *http.Request) {
	email, ok := decodeEmailRequest(w, r)
	if !ok {
		return
	}
	if !checkEmailMayAuthenticate(w, email) {
		return
	}

	ctx := r.Context()
	user, err := h.Queries.GetUserByEmail(ctx, email)
	if err != nil {
		if !isNotFound(err) {
			writeError(w, http.StatusInternalServerError, "failed to lookup user")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "Verification code sent"})
		return
	}
	if auth.IsTemporarilyDisabledUser(uuidToString(user.ID), user.Email) {
		writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
		return
	}

	if err := h.issueVerificationCode(ctx, email, auth.VerificationPurposePasswordReset); err != nil {
		writeIssueCodeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Verification code sent"})
}

// redeemVerificationCode claims one attempt on the newest live code for a flow
// and compares it. It returns how long the address must wait when the per-email
// lockout is in force, and the same sentinel for every mismatch so a caller
// cannot tell "no such code" from "wrong code".
func (h *Handler) redeemVerificationCode(ctx context.Context, email, code, purpose string) (time.Duration, error) {
	// Enforce the per-email lockout before consuming attempts or verifying any
	// code, including one issued after the lockout started.
	lockout, err := h.Queries.GetVerificationCodeLockout(ctx, email)
	if err != nil && !isNotFound(err) {
		return 0, err
	}
	if err == nil && lockout.LockedUntil.Valid && lockout.LockedUntil.Time.After(time.Now()) {
		return time.Until(lockout.LockedUntil.Time), errVerificationLockedOut
	}

	// Atomically claim one attempt on the latest active code before comparing
	// so concurrent requests cannot exceed the per-code attempt ceiling.
	dbCode, err := h.Queries.ConsumeVerificationCodeAttempt(ctx, db.ConsumeVerificationCodeAttemptParams{
		Email:   email,
		Purpose: purpose,
	})
	if err != nil {
		if isNotFound(err) {
			// No live code means nothing was guessed, so this does not count
			// toward the email lockout: otherwise anyone who knows an address
			// could lock its owner out without ever requesting a code.
			return 0, errInvalidVerificationCode
		}
		return 0, err
	}

	if dbCode.CodeHash == "" || !auth.VerifyVerificationCodeHash(email, code, dbCode.CodeHash) {
		h.recordVerificationFailure(ctx, email)
		return 0, errInvalidVerificationCode
	}

	rowsAffected, err := h.Queries.MarkVerificationCodeUsed(ctx, dbCode.ID)
	if err != nil {
		return 0, err
	}
	if rowsAffected == 0 {
		return 0, errInvalidVerificationCode
	}

	if err := h.Queries.ResetVerificationCodeLockout(ctx, email); err != nil {
		slog.Warn("failed to reset verification code lockout", "email", email, "error", err)
	}
	return 0, nil
}

func writeRedeemCodeError(w http.ResponseWriter, retryAfter time.Duration, err error) {
	switch {
	case errors.Is(err, errVerificationLockedOut):
		writeTooManyAttempts(w, retryAfter)
	case errors.Is(err, errInvalidVerificationCode):
		writeError(w, http.StatusBadRequest, errInvalidVerificationCode.Error())
	default:
		writeError(w, http.StatusInternalServerError, "failed to verify code")
	}
}

// completeLogin finishes every credential flow that ends in a session: it
// records the signup event for a newly created account, issues the token, and
// writes the cookies and body every client expects.
func (h *Handler) completeLogin(w http.ResponseWriter, r *http.Request, user db.User, isNew bool, authMethod string) {
	if isNew {
		evt := analytics.Signup(uuidToString(user.ID), user.Email, signupSourceFromRequest(r))
		evt.Properties["auth_method"] = authMethod
		obsmetrics.RecordEvent(h.Analytics, h.Metrics, evt)
	}

	tokenString, err := h.issueJWT(user)
	if err != nil {
		if errors.Is(err, auth.ErrTemporarilyDisabledUser) {
			writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
			return
		}
		slog.Warn("login failed", append(logger.RequestAttrs(r), "error", err, "email", user.Email)...)
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}

	// Set HttpOnly auth cookie (browser clients) + CSRF cookie.
	if err := auth.SetAuthCookies(w, tokenString); err != nil {
		slog.Warn("failed to set auth cookies", "error", err)
	}

	// Set CloudFront signed cookies for CDN access.
	if h.CFSigner != nil {
		for _, cookie := range h.CFSigner.SignedCookies(time.Now().Add(auth.AuthTokenTTL())) {
			http.SetCookie(w, cookie)
		}
	}

	slog.Info("user logged in", append(logger.RequestAttrs(r), "user_id", uuidToString(user.ID), "email", user.Email, "auth_method", authMethod)...)
	writeJSON(w, http.StatusOK, LoginResponse{
		Token: tokenString,
		User:  h.userToResponse(user),
	})
}

// Signup creates an account from an email verified by a signup code plus a
// password, then signs the new user in.
func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var req SignupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	email := normalizeAuthEmail(req.Email)
	code := strings.TrimSpace(req.Code)
	if email == "" || code == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "email, code and password are required")
		return
	}
	if !checkEmailMayAuthenticate(w, email) {
		return
	}
	// Check the password before spending a code attempt, so a rejected
	// password does not burn one of the five tries.
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := r.Context()
	if _, err := h.Queries.GetUserByEmail(ctx, email); err == nil {
		writeError(w, http.StatusConflict, "an account with this email already exists")
		return
	} else if !isNotFound(err) {
		writeError(w, http.StatusInternalServerError, "failed to lookup user")
		return
	}
	if err := h.checkSignupAllowed(ctx, email, true); err != nil {
		writeSignupRestriction(w, r, email, err)
		return
	}

	retryAfter, err := h.redeemVerificationCode(ctx, email, code, auth.VerificationPurposeSignup)
	if err != nil {
		writeRedeemCodeError(w, retryAfter, err)
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		slog.Warn("failed to hash password", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = defaultUserName(email)
	}

	user, err := h.Queries.CreateUserWithPassword(ctx, db.CreateUserWithPasswordParams{
		Name:         name,
		Email:        email,
		PasswordHash: pgtype.Text{String: hash, Valid: true},
	})
	if err != nil {
		// A second request for the same address can pass the existence check
		// above and race this insert; the unique index settles the tie.
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "an account with this email already exists")
			return
		}
		slog.Warn("signup user creation failed", append(logger.RequestAttrs(r), "error", err, "email", email)...)
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	h.completeLogin(w, r, user, true, "password")
}

// Login signs in with an email and a password. Every failure answers with the
// same message and records a failure, so the endpoint cannot be used to learn
// which addresses have accounts or which of them have a password set.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	email := normalizeAuthEmail(req.Email)
	if email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "email and password are required")
		return
	}
	if !checkEmailMayAuthenticate(w, email) {
		return
	}

	ctx := r.Context()
	if lockedFor, locked := h.passwordLoginLockedFor(ctx, email); locked {
		writeTooManyAttempts(w, lockedFor)
		return
	}

	user, err := h.Queries.GetUserByEmail(ctx, email)
	if err != nil && !isNotFound(err) {
		writeError(w, http.StatusInternalServerError, "failed to lookup user")
		return
	}
	if isNotFound(err) || !user.PasswordHash.Valid {
		// Spend the hashing cost a real check would, so response time does not
		// separate an unknown address from a wrong password.
		auth.VerifyPassword(req.Password, dummyPasswordHash())
		h.recordPasswordLoginFailure(ctx, email)
		writeError(w, http.StatusUnauthorized, invalidCredentialsMessage)
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash.String) {
		h.recordPasswordLoginFailure(ctx, email)
		writeError(w, http.StatusUnauthorized, invalidCredentialsMessage)
		return
	}

	if auth.IsTemporarilyDisabledUser(uuidToString(user.ID), user.Email) {
		writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
		return
	}
	if err := h.Queries.ResetPasswordLoginLockout(ctx, email); err != nil {
		slog.Warn("failed to reset password login lockout", "email", email, "error", err)
	}

	h.completeLogin(w, r, user, false, "password")
}

// ResetPassword sets a new password from an emailed code and signs the user in.
// Accounts created before passwords existed carry no password_hash, so this is
// also how their owners get one.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	email := normalizeAuthEmail(req.Email)
	code := strings.TrimSpace(req.Code)
	if email == "" || code == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "email, code and password are required")
		return
	}
	if !checkEmailMayAuthenticate(w, email) {
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := r.Context()
	retryAfter, err := h.redeemVerificationCode(ctx, email, code, auth.VerificationPurposePasswordReset)
	if err != nil {
		writeRedeemCodeError(w, retryAfter, err)
		return
	}

	user, err := h.Queries.GetUserByEmail(ctx, email)
	if err != nil {
		if isNotFound(err) {
			// The code was already redeemed, so answering differently here
			// would only confirm that the address has no account.
			writeError(w, http.StatusBadRequest, errInvalidVerificationCode.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to lookup user")
		return
	}
	if auth.IsTemporarilyDisabledUser(uuidToString(user.ID), user.Email) {
		writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		slog.Warn("failed to hash password", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to reset password")
		return
	}

	updated, err := h.Queries.SetUserPassword(ctx, db.SetUserPasswordParams{
		ID:           user.ID,
		PasswordHash: pgtype.Text{String: hash, Valid: true},
	})
	if err != nil {
		slog.Warn("failed to set password", append(logger.RequestAttrs(r), "error", err, "email", email)...)
		writeError(w, http.StatusInternalServerError, "failed to reset password")
		return
	}
	// A successful reset is proof of control over the address, so it clears
	// any password guessing streak against it.
	if err := h.Queries.ResetPasswordLoginLockout(ctx, email); err != nil {
		slog.Warn("failed to reset password login lockout", "email", email, "error", err)
	}

	h.completeLogin(w, r, updated, false, "password_reset")
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	user, err := h.Queries.GetUser(r.Context(), parseUUID(userID))
	if errors.Is(err, pgx.ErrNoRows) {
		// The credential no longer identifies an existing user. Return the
		// same terminal status as an expired token so clients can sign in again.
		writeError(w, http.StatusUnauthorized, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user")
		return
	}

	writeJSON(w, http.StatusOK, h.userToResponse(user))
}

type UpdateMeRequest struct {
	Name               *string `json:"name"`
	AvatarURL          *string `json:"avatar_url"`
	Language           *string `json:"language"`
	ProfileDescription *string `json:"profile_description"`
	// IANA tz to pin; "" clears back to NULL; nil leaves untouched.
	Timezone *string `json:"timezone"`
}

type GoogleLoginRequest struct {
	Code        string `json:"code"`
	RedirectURI string `json:"redirect_uri"`
}

type googleTokenResponse struct {
	AccessToken string `json:"access_token"`
	IDToken     string `json:"id_token"`
	TokenType   string `json:"token_type"`
}

type googleUserInfo struct {
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

func writeGoogleLoginActionableError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, auth.ErrTemporarilyDisabledUser):
		writeErrorCode(w, http.StatusForbidden, googleLoginCodeAccountDisabled, auth.TemporarilyDisabledUserError)
	case errors.Is(err, ErrSignupProhibited):
		writeErrorCode(w, http.StatusForbidden, googleLoginCodeSignupProhibited, ErrSignupProhibited.Error())
	case errors.Is(err, ErrEmailNotAllowed):
		writeErrorCode(w, http.StatusForbidden, googleLoginCodeEmailNotAllowed, ErrEmailNotAllowed.Error())
	default:
		var signupErr SignupError
		if !errors.As(err, &signupErr) {
			return false
		}
		// Preserve the actionable fallback for signup restrictions without a code.
		writeError(w, http.StatusForbidden, signupErr.Error())
	}
	return true
}

// googleOAuthClient bounds each Google OAuth call. The API server sets no
// WriteTimeout, so an unanswered call would otherwise hold the handler open.
var googleOAuthClient = &http.Client{Timeout: 15 * time.Second}

func (h *Handler) googleHTTPClient() *http.Client {
	if h.googleOAuthHTTPClient != nil {
		return h.googleOAuthHTTPClient
	}
	return googleOAuthClient
}

func (h *Handler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	var req GoogleLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Code == "" {
		writeError(w, http.StatusBadRequest, "code is required")
		return
	}

	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	clientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")
	if clientID == "" || clientSecret == "" {
		writeFeatureDisabled(w, "google_login_not_configured", "Google login is not configured")
		return
	}

	redirectURI := req.RedirectURI
	if redirectURI == "" {
		redirectURI = os.Getenv("GOOGLE_REDIRECT_URI")
	}

	// Exchange authorization code for tokens.
	tokenForm := url.Values{
		"code":          {req.Code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	}
	tokenReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(tokenForm.Encode()))
	if err != nil {
		slog.Error("failed to create google token request", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenResp, err := h.googleHTTPClient().Do(tokenReq)
	if err != nil {
		slog.Error("google oauth token exchange failed", "error", err)
		writeError(w, http.StatusBadGateway, "failed to exchange code with Google")
		return
	}
	defer tokenResp.Body.Close()

	tokenBody, err := io.ReadAll(tokenResp.Body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "failed to read Google token response")
		return
	}

	if tokenResp.StatusCode != http.StatusOK {
		slog.Error("google oauth token exchange returned error", "status", tokenResp.StatusCode, "body", string(tokenBody))
		var tokenErr struct {
			Error string `json:"error"`
		}
		// Only a valid invalid_grant response identifies a rejected authorization
		// code. Configuration, provider and malformed responses are server failures.
		if err := json.Unmarshal(tokenBody, &tokenErr); err == nil &&
			tokenResp.StatusCode == http.StatusBadRequest && tokenErr.Error == "invalid_grant" {
			writeErrorCode(w, http.StatusBadRequest, googleLoginCodeInvalidOAuthCode, "failed to exchange code with Google")
			return
		}
		writeError(w, http.StatusBadGateway, "failed to exchange code with Google")
		return
	}

	var gToken googleTokenResponse
	if err := json.Unmarshal(tokenBody, &gToken); err != nil {
		writeError(w, http.StatusBadGateway, "failed to parse Google token response")
		return
	}
	if strings.TrimSpace(gToken.AccessToken) == "" {
		slog.Error("google oauth token response has no access token")
		writeError(w, http.StatusBadGateway, "invalid Google token response")
		return
	}

	// Fetch user info from Google.
	userInfoReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	if err != nil {
		slog.Error("failed to create userinfo request", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	userInfoReq.Header.Set("Authorization", "Bearer "+gToken.AccessToken)

	userInfoResp, err := h.googleHTTPClient().Do(userInfoReq)
	if err != nil {
		slog.Error("google userinfo fetch failed", "error", err)
		writeError(w, http.StatusBadGateway, "failed to fetch user info from Google")
		return
	}
	defer userInfoResp.Body.Close()

	if userInfoResp.StatusCode != http.StatusOK {
		body, readErr := io.ReadAll(io.LimitReader(userInfoResp.Body, 4096))
		if readErr != nil {
			slog.Error("google userinfo error response could not be read", "status", userInfoResp.StatusCode, "error", readErr)
		} else {
			slog.Error("google userinfo returned error", "status", userInfoResp.StatusCode, "body", string(body))
		}
		writeError(w, http.StatusBadGateway, "failed to fetch user info from Google")
		return
	}

	var gUser *googleUserInfo
	if err := json.NewDecoder(userInfoResp.Body).Decode(&gUser); err != nil {
		writeError(w, http.StatusBadGateway, "failed to parse Google user info")
		return
	}
	if gUser == nil {
		writeError(w, http.StatusBadGateway, "invalid Google user info")
		return
	}

	email := strings.ToLower(strings.TrimSpace(gUser.Email))
	if email == "" {
		writeErrorCode(w, http.StatusBadRequest, googleLoginCodeAccountWithoutEmail, "Google did not provide an email address for this sign-in")
		return
	}

	if auth.IsTemporarilyDisabledUserEmail(email) {
		writeErrorCode(w, http.StatusForbidden, googleLoginCodeAccountDisabled, auth.TemporarilyDisabledUserError)
		return
	}

	user, isNew, err := h.findOrCreateUser(r.Context(), email)
	if err != nil {
		if writeGoogleLoginActionableError(w, err) {
			return
		}
		slog.Warn("login user lookup or creation failed", append(logger.RequestAttrs(r), "error", err, "email", email)...)
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	if isNew {
		evt := analytics.Signup(uuidToString(user.ID), user.Email, signupSourceFromRequest(r))
		evt.Properties["auth_method"] = "google"
		obsmetrics.RecordEvent(h.Analytics, h.Metrics, evt)
	}

	// Update name and avatar from Google profile if the user was just created
	// (default name is email prefix) or has no avatar yet.
	needsUpdate := false
	newName := user.Name
	newAvatar := user.AvatarUrl

	if gUser.Name != "" && user.Name == strings.Split(email, "@")[0] {
		newName = gUser.Name
		needsUpdate = true
	}
	if gUser.Picture != "" && !user.AvatarUrl.Valid {
		newAvatar = pgtype.Text{String: gUser.Picture, Valid: true}
		needsUpdate = true
	}

	if needsUpdate {
		updated, err := h.Queries.UpdateUser(r.Context(), db.UpdateUserParams{
			ID:        user.ID,
			Name:      newName,
			AvatarUrl: newAvatar,
		})
		if err == nil {
			user = updated
		}
	}

	tokenString, err := h.issueJWT(user)
	if err != nil {
		if writeGoogleLoginActionableError(w, err) {
			return
		}
		slog.Warn("google login failed", append(logger.RequestAttrs(r), "error", err, "email", email)...)
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}

	if err := auth.SetAuthCookies(w, tokenString); err != nil {
		slog.Warn("failed to set auth cookies", "error", err)
	}

	if h.CFSigner != nil {
		for _, cookie := range h.CFSigner.SignedCookies(time.Now().Add(72 * time.Hour)) {
			http.SetCookie(w, cookie)
		}
	}

	slog.Info("user logged in via google", append(logger.RequestAttrs(r), "user_id", uuidToString(user.ID), "email", user.Email)...)
	writeJSON(w, http.StatusOK, LoginResponse{
		Token: tokenString,
		User:  h.userToResponse(user),
	})
}

// IssueCliToken returns a fresh JWT for the authenticated user.
// This allows cookie-authenticated browser sessions to obtain a bearer token
// that can be handed off to the CLI via the cli_callback redirect.
//
// Machine credentials (mat_ task tokens) are refused
// here as well as at the router (MUL-8154), so a route refactor cannot turn
// a scoped agent credential into a long-lived session.
func (h *Handler) IssueCliToken(w http.ResponseWriter, r *http.Request) {
	if isMachineCredentialActor(r) {
		writeError(w, http.StatusForbidden, humanActorOnlyMessage)
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	user, err := h.Queries.GetUser(r.Context(), parseUUID(userID))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	tokenString, err := h.issueJWT(user)
	if err != nil {
		if errors.Is(err, auth.ErrTemporarilyDisabledUser) {
			writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
			return
		}
		slog.Warn("cli-token: failed to issue JWT", append(logger.RequestAttrs(r), "error", err, "user_id", userID)...)
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"token": tokenString})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearAuthCookies(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "logged out"})
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	var req UpdateMeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currentUser, err := h.Queries.GetUser(r.Context(), parseUUID(userID))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	name := currentUser.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" {
			writeError(w, http.StatusBadRequest, "name is required")
			return
		}
	}

	params := db.UpdateUserParams{
		ID:   currentUser.ID,
		Name: name,
	}
	if req.AvatarURL != nil {
		avatarURL, ok := h.acceptAvatarURL(w, r, *req.AvatarURL, currentUser.AvatarUrl.String)
		if !ok {
			return
		}
		params.AvatarUrl = pgtype.Text{String: avatarURL, Valid: true}
	}
	if req.Language != nil {
		lang := strings.TrimSpace(*req.Language)
		if _, ok := supportedLanguages[lang]; !ok {
			writeError(w, http.StatusBadRequest, "unsupported language")
			return
		}
		params.Language = pgtype.Text{String: lang, Valid: true}
	}
	if req.ProfileDescription != nil {
		// Count runes, not bytes: 2000 chars of Chinese must not be rejected
		// as ~6000 bytes. utf8.RuneCountInString handles invalid UTF-8 by
		// counting each bad byte as one rune, which still bounds the column.
		desc := strings.TrimSpace(*req.ProfileDescription)
		if utf8.RuneCountInString(desc) > MaxProfileDescriptionLen {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("profile_description exceeds %d characters", MaxProfileDescriptionLen))
			return
		}
		params.ProfileDescription = pgtype.Text{String: desc, Valid: true}
	}

	if req.Timezone != nil {
		// Valid=false → column untouched; Valid=true + "" → clear to
		// NULL; Valid=true + IANA → set. Three-way semantics enforced
		// in the UpdateUser SQL CASE.
		tz := strings.TrimSpace(*req.Timezone)
		if tz != "" {
			if loc, err := time.LoadLocation(tz); err != nil || loc == nil {
				writeError(w, http.StatusBadRequest, "invalid timezone")
				return
			}
		}
		params.Timezone = pgtype.Text{String: tz, Valid: true}
	}

	updatedUser, err := h.Queries.UpdateUser(r.Context(), params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update user")
		return
	}

	writeJSON(w, http.StatusOK, h.userToResponse(updatedUser))
}
