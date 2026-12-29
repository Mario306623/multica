package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/auth"
)

func postAuthJSON(h http.HandlerFunc, path string, payload map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(payload)
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func signupPayload(email, code string) map[string]string {
	return map[string]string{"email": email, "code": code, "password": testPassword}
}

func TestVerificationCodeLifecycleNoPlaintextInDB(t *testing.T) {
	const email = "lifecycle-no-plaintext@multica.ai"
	cleanupAuthTestEmail(t, email)
	ctx := context.Background()

	// 1. Send code
	w := postAuthJSON(testHandler.SendSignupCode, "/auth/signup/send-code", map[string]string{"email": email})
	if w.Code != http.StatusOK {
		t.Fatalf("SendSignupCode: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	sentCode := lastSentVerificationCode(t, email, auth.VerificationPurposeSignup)

	// Confirm zero plaintext in database.
	var storedCode, storedHash string
	if err := testPool.QueryRow(ctx,
		`SELECT code, code_hash FROM verification_code WHERE email = $1 ORDER BY created_at DESC LIMIT 1`,
		email,
	).Scan(&storedCode, &storedHash); err != nil {
		t.Fatalf("query verification_code: %v", err)
	}
	if storedCode != "" {
		t.Fatalf("plaintext code persisted in DB: %q", storedCode)
	}
	if storedHash != auth.HashVerificationCode(email, sentCode) {
		t.Fatalf("stored code_hash mismatch: got %q", storedHash)
	}
	if storedHash == sentCode {
		t.Fatal("code_hash must not equal plaintext code")
	}

	// 2. Signup succeeds once
	w = postAuthJSON(testHandler.Signup, "/auth/signup", signupPayload(email, sentCode))
	if w.Code != http.StatusOK {
		t.Fatalf("Signup (valid): expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Replaying the same code fails. The account now exists, so the answer is
	// the existence conflict rather than a second redemption.
	w = postAuthJSON(testHandler.Signup, "/auth/signup", signupPayload(email, sentCode))
	if w.Code != http.StatusConflict {
		t.Fatalf("Signup (replay): expected 409, got %d: %s", w.Code, w.Body.String())
	}

	// 4. Expired code fails
	const expiredEmail = "lifecycle-expired@multica.ai"
	cleanupAuthTestEmail(t, expiredEmail)
	_, err := testPool.Exec(ctx, `
		INSERT INTO verification_code (email, code, code_hash, expires_at, purpose)
		VALUES ($1, '', $2, now() - interval '1 minute', $3)
	`, expiredEmail, auth.HashVerificationCode(expiredEmail, "654321"), auth.VerificationPurposeSignup)
	if err != nil {
		t.Fatalf("insert expired code: %v", err)
	}
	w = postAuthJSON(testHandler.Signup, "/auth/signup", signupPayload(expiredEmail, "654321"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Signup (expired): expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestSignupConcurrent50WrongAttemptsCapped(t *testing.T) {
	const email = "concurrent-50-wrong@multica.ai"
	cleanupAuthTestEmail(t, email)
	ctx := context.Background()

	createVerificationCodeForTest(t, email, "918273", auth.VerificationPurposeSignup)

	const workers = 50
	start := make(chan struct{})
	var wg sync.WaitGroup
	var okCount atomic.Int32

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			w := postAuthJSON(testHandler.Signup, "/auth/signup", signupPayload(email, "000000"))
			if w.Code == http.StatusOK {
				okCount.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if okCount.Load() != 0 {
		t.Fatalf("expected 0 successful signups, got %d", okCount.Load())
	}

	var attempts int32
	if err := testPool.QueryRow(ctx,
		`SELECT attempts FROM verification_code WHERE email = $1 ORDER BY created_at DESC LIMIT 1`,
		email,
	).Scan(&attempts); err != nil {
		t.Fatalf("read attempts: %v", err)
	}
	if attempts != 5 {
		t.Fatalf("concurrent attempts exceeded or missed cap: got %d, want exactly 5", attempts)
	}

	// Even with the correct code, the exhausted row must not verify.
	w := postAuthJSON(testHandler.Signup, "/auth/signup", signupPayload(email, "918273"))
	if w.Code == http.StatusOK {
		t.Fatalf("expected exhausted code to be rejected, got 200")
	}
}

func TestSignupConcurrent50CorrectAttemptsSingleRedemption(t *testing.T) {
	const email = "concurrent-50-correct@multica.ai"
	cleanupAuthTestEmail(t, email)

	createVerificationCodeForTest(t, email, "554433", auth.VerificationPurposeSignup)

	const workers = 50
	start := make(chan struct{})
	var wg sync.WaitGroup
	var okCount atomic.Int32
	var rejectedCount atomic.Int32
	var otherCount atomic.Int32

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			w := postAuthJSON(testHandler.Signup, "/auth/signup", signupPayload(email, "554433"))
			switch w.Code {
			case http.StatusOK:
				okCount.Add(1)
			// A loser either finds the code already spent, hits the per-email
			// lockout, or sees the account the winner just created.
			case http.StatusBadRequest, http.StatusTooManyRequests, http.StatusConflict:
				rejectedCount.Add(1)
			default:
				otherCount.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if okCount.Load() != 1 {
		t.Fatalf("code redeemed %d times under 50 concurrent valid requests; want exactly 1 (rejected=%d, other=%d)",
			okCount.Load(), rejectedCount.Load(), otherCount.Load())
	}
	if otherCount.Load() != 0 {
		t.Fatalf("unexpected responses outside 200/400/409/429: %d", otherCount.Load())
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM "user" WHERE email = $1`, email); n != 1 {
		t.Fatalf("expected exactly one account, got %d", n)
	}
}

func TestSignupPerEmailLockoutBlocksNewCode(t *testing.T) {
	const email = "email-lockout-test@multica.ai"
	cleanupAuthTestEmail(t, email)
	ctx := context.Background()

	h := *testHandler
	h.VerificationLockoutThreshold = 10
	h.VerificationLockoutDuration = 10 * time.Minute

	// First code: 5 wrong attempts.
	createVerificationCodeForTest(t, email, "111111", auth.VerificationPurposeSignup)
	for i := 0; i < 5; i++ {
		w := postAuthJSON(h.Signup, "/auth/signup", signupPayload(email, "000000"))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("code #1 attempt %d: expected 400, got %d: %s", i+1, w.Code, w.Body.String())
		}
	}

	// Second code (attacker re-requests a fresh code): 5 more wrong attempts → hits threshold 10.
	createVerificationCodeForTest(t, email, "222222", auth.VerificationPurposeSignup)
	for i := 0; i < 5; i++ {
		w := postAuthJSON(h.Signup, "/auth/signup", signupPayload(email, "000000"))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("code #2 attempt %d: expected 400, got %d: %s", i+1, w.Code, w.Body.String())
		}
	}

	// Issue a brand-new valid code while the email is locked out.
	createVerificationCodeForTest(t, email, "333333", auth.VerificationPurposeSignup)
	w := postAuthJSON(h.Signup, "/auth/signup", signupPayload(email, "333333"))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("new valid code during email lockout: expected 429, got %d: %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header when locked out")
	}

	// Confirm the newly issued code was not consumed while locked out.
	var attempts int32
	if err := testPool.QueryRow(ctx,
		`SELECT attempts FROM verification_code WHERE email = $1 ORDER BY created_at DESC LIMIT 1`,
		email,
	).Scan(&attempts); err != nil {
		t.Fatalf("read newest code attempts: %v", err)
	}
	if attempts != 0 {
		t.Fatalf("locked-out request should not consume attempts on the fresh code; got %d", attempts)
	}

	// Once the lockout expires, the valid code succeeds and resets the lockout row.
	if _, err := testPool.Exec(ctx,
		`UPDATE verification_code_lockout SET locked_until = now() - interval '1 second' WHERE email = $1`,
		email,
	); err != nil {
		t.Fatalf("expire lockout: %v", err)
	}
	w = postAuthJSON(h.Signup, "/auth/signup", signupPayload(email, "333333"))
	if w.Code != http.StatusOK {
		t.Fatalf("valid code after lockout expiry: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var remainingLockouts int
	if err := testPool.QueryRow(ctx,
		`SELECT count(*) FROM verification_code_lockout WHERE email = $1`,
		email,
	).Scan(&remainingLockouts); err != nil {
		t.Fatalf("count lockout rows: %v", err)
	}
	if remainingLockouts != 0 {
		t.Fatalf("expected lockout state to be cleared after successful signup, got %d rows", remainingLockouts)
	}
}

func TestSignupWithoutLiveCodeDoesNotLockEmail(t *testing.T) {
	const email = "no-live-code-lockout@multica.ai"
	cleanupAuthTestEmail(t, email)
	ctx := context.Background()

	h := *testHandler
	h.VerificationLockoutThreshold = 3
	h.VerificationLockoutDuration = 10 * time.Minute

	for i := 0; i < 5; i++ {
		w := postAuthJSON(h.Signup, "/auth/signup", signupPayload(email, "000000"))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("guess %d without a live code: expected 400, got %d: %s", i+1, w.Code, w.Body.String())
		}
	}

	var lockouts int
	if err := testPool.QueryRow(ctx,
		`SELECT count(*) FROM verification_code_lockout WHERE email = $1`,
		email,
	).Scan(&lockouts); err != nil {
		t.Fatalf("count lockout rows: %v", err)
	}
	if lockouts != 0 {
		t.Fatalf("guesses without a live code must not record lockout failures, got %d rows", lockouts)
	}

	createVerificationCodeForTest(t, email, "424242", auth.VerificationPurposeSignup)
	w := postAuthJSON(h.Signup, "/auth/signup", signupPayload(email, "424242"))
	if w.Code != http.StatusOK {
		t.Fatalf("owner's real code after stray guesses: expected 200, got %d: %s", w.Code, w.Body.String())
	}
}
