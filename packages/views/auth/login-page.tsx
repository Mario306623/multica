"use client";

import { useState, useEffect, useCallback, useRef, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Alert, AlertDescription } from "@multica/ui/components/ui/alert";
import { Input } from "@multica/ui/components/ui/input";
import { Button } from "@multica/ui/components/ui/button";
import { Label } from "@multica/ui/components/ui/label";
import {
  InputOTP,
  InputOTPGroup,
  InputOTPSlot,
} from "@multica/ui/components/ui/input-otp";
import { Eye, EyeOff, Loader2 } from "@multica/ui/icons";
import { cn } from "@multica/ui/lib/utils";
import { useAuthStore } from "@multica/core/auth";
import { workspaceKeys } from "@multica/core/workspace/queries";
import { api } from "@multica/core/api";
import type { User } from "@multica/core/types";
import { useT } from "../i18n";
import {
  validateCliCallback,
  formatCliCallbackHost,
  redirectToCliCallback,
} from "./cli-callback";
import { CliAuthorizeCard } from "./cli-authorize-card";
import { AuthBrandPanel } from "./auth-brand-panel";
import { AuthShell } from "./auth-shell";
import {
  createGoogleOAuthState,
  type GoogleOAuthStateMetadata,
} from "./google-oauth-state";

export { validateCliCallback, formatCliCallbackHost, redirectToCliCallback };

// Types

/**
 * Sign-in is one step; registration and password reset are two each, because
 * both prove the address with an emailed code before the password exists.
 */
type Step =
  | "signin"
  | "signup_email"
  | "signup_code"
  | "reset_email"
  | "reset_code"
  | "cli_confirm";

/** How the visible step arrived: forward, back, or on first paint. */
type StepMotion = "fade" | "next" | "prev";

const STEP_ENTER_CLASS: Record<StepMotion, string> = {
  fade: "animate-inbox-enter-fade",
  next: "animate-inbox-enter-next",
  prev: "animate-inbox-enter-prev",
};

const OTP_SLOT_INDEXES = [0, 1, 2, 3, 4, 5] as const;

const RESEND_COOLDOWN_SECONDS = 60;

/** Mirrors `auth.MinPasswordLength` in the server; the server re-checks it. */
const MIN_PASSWORD_LENGTH = 8;
/** Mirrors `auth.MaxPasswordLength` in the server; the server re-checks it. */
const MAX_PASSWORD_LENGTH = 128;

interface GoogleAuthConfig {
  clientId: string;
  redirectUri: string;
  /** Metadata stored in browser sessionStorage bound to the random OAuth CSRF state. */
  statePayload?: GoogleOAuthStateMetadata;
}

interface CliCallbackConfig {
  /** Validated localhost callback URL */
  url: string;
  /** Opaque state to pass back to CLI */
  state: string;
}

interface LoginPageProps {
  /** Logo element rendered above the title */
  logo?: ReactNode;
  /** Called after successful login. The workspace list is seeded into React
   *  Query before this fires, so the caller can compute a destination URL. */
  onSuccess: () => void;
  /** Google OAuth config. Omit to disable Google login. */
  google?: GoogleAuthConfig;
  /** CLI callback config for authorizing CLI tools. */
  cliCallback?: CliCallbackConfig;
  /** Called after a token is obtained (e.g. to set cookies). */
  onTokenObtained?: () => void;
  /** Override Google login handler (e.g. desktop opens browser externally). When provided, renders the Google button even if `google` config is omitted. */
  onGoogleLogin?: () => void;
  /** Slot rendered at the bottom of the sign-in column, below the
   *  Google button. The web shell uses it for a "Prefer the desktop
   *  app?" prompt; desktop omits it (a download prompt inside the app
   *  would be absurd). */
  extra?: ReactNode;
}

// Shared pieces

/**
 * Frame every step shares: the column stays put and only its content remounts
 * on a step change, which is what replays the enter animation.
 */
function StepCard({
  step,
  motion,
  logo,
  title,
  description,
  children,
  footer,
}: {
  step: Step;
  motion: StepMotion;
  logo?: ReactNode;
  title: string;
  description?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <AuthShell aside={<AuthBrandPanel />}>
      <div
        key={step}
        className={cn("flex flex-col gap-6", STEP_ENTER_CLASS[motion])}
      >
        <div className="flex flex-col gap-2">
          {logo && <div className="mb-2">{logo}</div>}
          <h1 className="font-heading text-display-sm font-semibold tracking-tight">
            {title}
          </h1>
          {description && (
            <p className="text-body text-muted-foreground">{description}</p>
          )}
        </div>
        {children}
        {footer && <div className="flex flex-col gap-3">{footer}</div>}
      </div>
    </AuthShell>
  );
}

function ErrorText({ children }: { children: ReactNode }) {
  if (!children) return null;
  return (
    <p role="alert" className="animate-inbox-enter-fade text-body text-destructive">
      {children}
    </p>
  );
}

function EmailField({
  id,
  value,
  onChange,
  label,
  placeholder,
  autoFocus,
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
  label: string;
  placeholder: string;
  autoFocus?: boolean;
}) {
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        type="email"
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        autoComplete="email"
        autoFocus={autoFocus}
        required
        className="h-9"
      />
    </div>
  );
}

function PasswordField({
  id,
  value,
  onChange,
  label,
  autoComplete,
  showLabel,
  hideLabel,
  autoFocus,
  trailing,
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
  label: string;
  autoComplete: "current-password" | "new-password";
  showLabel: string;
  hideLabel: string;
  autoFocus?: boolean;
  /** Action that belongs to the password, such as resetting it. */
  trailing?: ReactNode;
}) {
  const [visible, setVisible] = useState(false);
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-3">
        <Label htmlFor={id}>{label}</Label>
        {trailing}
      </div>
      <div className="relative">
        <Input
          id={id}
          type={visible ? "text" : "password"}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          autoComplete={autoComplete}
          autoFocus={autoFocus}
          maxLength={MAX_PASSWORD_LENGTH}
          required
          className="h-9 pr-9"
        />
        <button
          type="button"
          onClick={() => setVisible((shown) => !shown)}
          aria-label={visible ? hideLabel : showLabel}
          className="absolute top-1/2 right-2 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground"
        >
          {visible ? (
            <EyeOff className="size-4" />
          ) : (
            <Eye className="size-4" />
          )}
        </button>
      </div>
    </div>
  );
}

// Component

export function LoginPage({
  logo,
  onSuccess,
  google,
  cliCallback,
  onTokenObtained,
  onGoogleLogin,
  extra,
}: LoginPageProps) {
  const { t } = useT("auth");
  const qc = useQueryClient();
  const [step, setStep] = useState<Step>("signin");
  const [stepMotion, setStepMotion] = useState<StepMotion>("fade");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [cooldown, setCooldown] = useState(0);
  const [existingUser, setExistingUser] = useState<User | null>(null);
  // Tracks how the session was detected so handleCliAuthorize uses the matching
  // token source (cookie → issueCliToken, localStorage → stored token,
  // verified → freshly issued token awaiting explicit CLI confirmation).
  const authSourceRef = useRef<"cookie" | "localStorage" | "verified">("cookie");
  const pendingCliTokenRef = useRef<string | null>(null);
  // The last session ended because the server rejected its credential, not
  // because the user asked to leave. Without saying so, landing here reads as
  // the app having lost their work for no reason.
  const sessionExpired = useAuthStore((state) => state.expired);
  const accessNotAllowed = useAuthStore((state) => state.accessNotAllowed);

  // The flow only ever moves one step at a time, so the direction is known when
  // the step changes and the shared enter animation can play it. A cold arrival
  // fades instead.
  const goToStep = useCallback((next: Step, motion: StepMotion = "next") => {
    setStepMotion(motion);
    setStep(next);
  }, []);

  // Check for existing session when CLI callback is present.
  // Prioritises cookie auth (= current browser session) to avoid authorising
  // the CLI with a stale or mismatched localStorage token.
  useEffect(() => {
    if (!cliCallback) return;

    // Snapshot the token before probing. The probe below is *expected* to 401
    // for a token-mode session, and a 401 ends the session — clearing this
    // very key — so reading it after the probe would always come back null
    // and the fallback could never run.
    const storedToken = localStorage.getItem("multica_token");

    // Ensure no stale bearer token interferes — we want to test the cookie first.
    api.setToken(null);

    api
      .getMe()
      .then((user) => {
        authSourceRef.current = "cookie";
        setExistingUser(user);
        goToStep("cli_confirm");
      })
      .catch(() => {
        // Cookie auth failed — fall back to the token this browser had.
        if (!storedToken) return;

        localStorage.setItem("multica_token", storedToken);
        api.setToken(storedToken);
        api
          .getMe()
          .then((user) => {
            authSourceRef.current = "localStorage";
            setExistingUser(user);
            goToStep("cli_confirm");
          })
          .catch(() => {
            api.setToken(null);
            localStorage.removeItem("multica_token");
          });
      });
  }, [cliCallback, goToStep]);

  // Cooldown timer for resend
  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = setTimeout(() => setCooldown((c) => c - 1), 1000);
    return () => clearTimeout(timer);
  }, [cooldown]);

  const handleCliAuthorize = async () => {
    if (!cliCallback) return;
    setLoading(true);

    try {
      let token: string;

      if (authSourceRef.current === "verified") {
        const verifiedToken = pendingCliTokenRef.current;
        if (!verifiedToken) throw new Error("token missing");
        token = verifiedToken;
      } else if (authSourceRef.current === "localStorage") {
        // Session was detected via localStorage — reuse that token directly.
        const stored = localStorage.getItem("multica_token");
        if (!stored) throw new Error("token missing");
        token = stored;
      } else {
        // Session was detected via cookie — obtain a bearer token from the server.
        const res = await api.issueCliToken();
        token = res.token;
      }

      onTokenObtained?.();
      redirectToCliCallback(cliCallback.url, token, cliCallback.state);
    } catch {
      pendingCliTokenRef.current = null;
      setError(t(($) => $.errors.cli_auth_failed));
      setExistingUser(null);
      goToStep("signin", "prev");
      setLoading(false);
    }
  };

  const handleGoogleLogin = () => {
    if (onGoogleLogin) {
      onGoogleLogin();
      return;
    }
    if (!google) return;
    const state = createGoogleOAuthState(google.statePayload);
    const params = new URLSearchParams({
      client_id: google.clientId,
      redirect_uri: google.redirectUri,
      response_type: "code",
      scope: "openid email profile",
      access_type: "offline",
      prompt: "select_account",
      state,
    });
    // eslint-disable-next-line no-restricted-syntax -- web OAuth redirect; Desktop passes onGoogleLogin and returns above
    window.location.href = `https://accounts.google.com/o/oauth2/v2/auth?${params}`;
  };

  /**
   * CLI path: hold the freshly issued token back until the user confirms the
   * target callback host, rather than signing this browser in behind their
   * back.
   */
  const adoptCliSession = (token: string, user: User | undefined) => {
    localStorage.setItem("multica_token", token);
    api.setToken(token);
    onTokenObtained?.();
    pendingCliTokenRef.current = token;
    authSourceRef.current = "verified";
    setExistingUser(user ?? ({ id: "", email, name: "" } as User));
    goToStep("cli_confirm");
  };

  /**
   * Normal path: seed the workspace list into the Query cache so the caller's
   * onSuccess can read it synchronously to compute a destination URL (first
   * workspace's slug, or /workspaces/new for zero-workspace users).
   */
  const finishSignIn = async () => {
    const wsList = await api.listWorkspaces();
    qc.setQueryData(workspaceKeys.list(), wsList);
    onTokenObtained?.();
    onSuccess();
  };

  const sendCodeFor = async (flow: "signup" | "reset") => {
    if (flow === "signup") {
      await useAuthStore.getState().sendSignupCode(email);
    } else {
      await useAuthStore.getState().sendPasswordResetCode(email);
    }
  };

  const handleSendCode = async (flow: "signup" | "reset", e?: React.FormEvent) => {
    e?.preventDefault();
    if (!email) {
      setError(t(($) => $.common.email_required));
      return;
    }
    setLoading(true);
    setError("");
    try {
      await sendCodeFor(flow);
      goToStep(flow === "signup" ? "signup_code" : "reset_code");
      setCode("");
      setPassword("");
      setCooldown(RESEND_COOLDOWN_SECONDS);
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : `${t(($) => $.errors.send_failed)} ${t(($) => $.errors.server_unreachable)}`,
      );
    } finally {
      setLoading(false);
    }
  };

  const handleResend = async () => {
    if (cooldown > 0) return;
    setError("");
    try {
      await sendCodeFor(step === "signup_code" ? "signup" : "reset");
      setCooldown(RESEND_COOLDOWN_SECONDS);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t(($) => $.errors.resend_failed),
      );
    }
  };

  const handleSignIn = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!email) {
      setError(t(($) => $.common.email_required));
      return;
    }
    if (!password) {
      setError(t(($) => $.common.password_required));
      return;
    }
    setLoading(true);
    setError("");
    try {
      if (cliCallback) {
        const { token, user } = await api.login({ email, password });
        adoptCliSession(token, user);
        return;
      }
      await useAuthStore.getState().login({ email, password });
      await finishSignIn();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t(($) => $.errors.signin_failed),
      );
    } finally {
      setLoading(false);
    }
  };

  /**
   * Both code steps end the same way: redeem the code with the password the
   * user chose, then sign in. Registration creates the account and a reset
   * replaces the password on the existing one.
   */
  const handleRedeemCode = async (flow: "signup" | "reset", e?: React.FormEvent) => {
    e?.preventDefault();
    if (code.length !== 6) {
      setError(t(($) => $.errors.code_invalid));
      return;
    }
    // Checked here so a rejected password does not spend one of the code's
    // attempts on a round trip.
    if (Array.from(password).length < MIN_PASSWORD_LENGTH) {
      setError(
        t(($) => $.common.password_too_short, { min: MIN_PASSWORD_LENGTH }),
      );
      return;
    }
    setLoading(true);
    setError("");
    try {
      if (cliCallback) {
        const session =
          flow === "signup"
            ? await api.signup({ email, code, password })
            : await api.resetPassword({ email, code, password });
        adoptCliSession(session.token, session.user);
        return;
      }
      if (flow === "signup") {
        await useAuthStore.getState().signup({ email, code, password });
      } else {
        await useAuthStore.getState().resetPassword({ email, code, password });
      }
      await finishSignIn();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t(($) => $.errors.code_invalid),
      );
    } finally {
      setLoading(false);
    }
  };

  // CLI confirm step

  if (step === "cli_confirm" && existingUser && cliCallback) {
    return (
      <CliAuthorizeCard
        logo={logo}
        email={existingUser.email}
        callbackUrl={cliCallback.url}
        loading={loading}
        error={error}
        onAuthorize={handleCliAuthorize}
        secondaryLabel={t(($) => $.cli.different_account)}
        onSecondaryAction={() => {
          pendingCliTokenRef.current = null;
          setExistingUser(null);
          setError("");
          goToStep("signin", "prev");
        }}
      />
    );
  }

  // Code steps

  if (step === "signup_code" || step === "reset_code") {
    const isSignup = step === "signup_code";
    const formId = isSignup ? "signup-form" : "reset-form";
    return (
      <StepCard
        step={step}
        motion={stepMotion}
        logo={logo}
        title={isSignup ? t(($) => $.signup.verify_title) : t(($) => $.reset.verify_title)}
        description={
          isSignup
            ? t(($) => $.signup.verify_description, { email })
            : t(($) => $.reset.verify_description, { email })
        }
        footer={
          <>
            <Button
              type="submit"
              form={formId}
              className="w-full"
              size="lg"
              disabled={loading || code.length !== 6 || !password}
              aria-busy={loading || undefined}
            >
              {loading && (
                <Loader2 className="size-4 animate-spin motion-reduce:animate-none" />
              )}
              {loading
                ? isSignup
                  ? t(($) => $.signup.submitting)
                  : t(($) => $.reset.submitting)
                : isSignup
                  ? t(($) => $.signup.submit)
                  : t(($) => $.reset.submit)}
            </Button>
            <Button
              type="button"
              variant="ghost"
              className="w-full"
              onClick={() => {
                goToStep(isSignup ? "signup_email" : "reset_email", "prev");
                setCode("");
                setPassword("");
                setError("");
              }}
            >
              {t(($) => $.common.back)}
            </Button>
          </>
        }
      >
        <form
          id={formId}
          onSubmit={(e) => handleRedeemCode(isSignup ? "signup" : "reset", e)}
          className="space-y-4"
        >
          <div className="flex">
            <InputOTP
              autoFocus
              maxLength={6}
              value={code}
              onChange={setCode}
              disabled={loading}
            >
              <InputOTPGroup className="gap-2">
                {OTP_SLOT_INDEXES.map((index) => (
                  <InputOTPSlot
                    key={index}
                    index={index}
                    className="size-9 rounded-lg border text-title-sm sm:size-10"
                  />
                ))}
              </InputOTPGroup>
            </InputOTP>
          </div>
          <PasswordField
            id={`${formId}-password`}
            value={password}
            onChange={setPassword}
            label={isSignup ? t(($) => $.common.password) : t(($) => $.common.new_password)}
            autoComplete="new-password"
            showLabel={t(($) => $.common.show_password)}
            hideLabel={t(($) => $.common.hide_password)}
          />
          <ErrorText>{error}</ErrorText>
        </form>
        <div className="flex items-center gap-2 text-body text-muted-foreground">
          <button
            type="button"
            onClick={handleResend}
            disabled={cooldown > 0}
            className="text-primary underline-offset-4 hover:underline disabled:text-muted-foreground disabled:no-underline disabled:cursor-not-allowed"
          >
            {cooldown > 0
              ? t(($) => $.verify.resend_cooldown, { seconds: cooldown })
              : t(($) => $.verify.resend)}
          </button>
        </div>
      </StepCard>
    );
  }

  // Email-only steps that start a code flow

  if (step === "signup_email" || step === "reset_email") {
    const isSignup = step === "signup_email";
    const formId = isSignup ? "signup-email-form" : "reset-email-form";
    return (
      <StepCard
        step={step}
        motion={stepMotion}
        logo={logo}
        title={isSignup ? t(($) => $.signup.title) : t(($) => $.reset.title)}
        description={
          isSignup
            ? t(($) => $.signup.description)
            : t(($) => $.reset.description)
        }
        footer={
          <>
            <Button
              type="submit"
              form={formId}
              className="w-full"
              size="lg"
              disabled={!email || loading}
              aria-busy={loading || undefined}
            >
              {loading && (
                <Loader2 className="size-4 animate-spin motion-reduce:animate-none" />
              )}
              {loading
                ? isSignup
                  ? t(($) => $.signup.sending)
                  : t(($) => $.reset.sending)
                : isSignup
                  ? t(($) => $.signup.continue)
                  : t(($) => $.reset.continue)}
            </Button>
            <Button
              type="button"
              variant="ghost"
              className="w-full"
              onClick={() => {
                goToStep("signin", "prev");
                setPassword("");
                setError("");
              }}
            >
              {t(($) => $.common.back)}
            </Button>
          </>
        }
      >
        <form
          id={formId}
          onSubmit={(e) => handleSendCode(isSignup ? "signup" : "reset", e)}
          className="space-y-4"
        >
          <EmailField
            id={`${formId}-email`}
            value={email}
            onChange={setEmail}
            label={t(($) => $.common.email)}
            placeholder={t(($) => $.common.email_placeholder)}
            autoFocus
          />
          <ErrorText>{error}</ErrorText>
        </form>
      </StepCard>
    );
  }

  // Sign-in step

  return (
    <StepCard
      step={step}
      motion={stepMotion}
      logo={logo}
      title={t(($) => $.signin.title)}
      description={t(($) => $.signin.description)}
      footer={
        <>
          <Button
            type="submit"
            form="login-form"
            className="w-full"
            size="lg"
            disabled={!email || !password || loading}
            aria-busy={loading || undefined}
          >
            {loading && (
              <Loader2 className="size-4 animate-spin motion-reduce:animate-none" />
            )}
            {loading
              ? t(($) => $.signin.submitting)
              : t(($) => $.signin.submit)}
          </Button>
          {(google || onGoogleLogin) && (
            <>
              <div className="flex items-center gap-3">
                <span aria-hidden="true" className="h-px flex-1 bg-border" />
                <span className="text-caption text-muted-foreground">
                  {t(($) => $.common.or)}
                </span>
                <span aria-hidden="true" className="h-px flex-1 bg-border" />
              </div>
              <Button
                type="button"
                variant="outline"
                className="w-full"
                size="lg"
                onClick={handleGoogleLogin}
                disabled={loading}
              >
                <svg className="mr-2 h-4 w-4" viewBox="0 0 24 24">
                  <path
                    d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z"
                    fill="#4285F4"
                  />
                  <path
                    d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z"
                    fill="#34A853"
                  />
                  <path
                    d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z"
                    fill="#FBBC05"
                  />
                  <path
                    d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z"
                    fill="#EA4335"
                  />
                </svg>
                {t(($) => $.signin.google)}
              </Button>
            </>
          )}
          <p className="text-body text-muted-foreground">
            {t(($) => $.signin.no_account)}{" "}
            <button
              type="button"
              className="text-primary underline-offset-4 hover:underline"
              onClick={() => {
                goToStep("signup_email");
                setPassword("");
                setError("");
              }}
            >
              {t(($) => $.signin.create_account)}
            </button>
          </p>
          {extra && <div className="w-full pt-1">{extra}</div>}
        </>
      }
    >
      {sessionExpired && (
        <Alert>
          <AlertDescription>
            {accessNotAllowed
              ? t(($) => $.errors.access_not_allowed)
              : t(($) => $.errors.session_expired)}
          </AlertDescription>
        </Alert>
      )}
      <form id="login-form" onSubmit={handleSignIn} className="space-y-4">
        <EmailField
          id="login-email"
          value={email}
          onChange={setEmail}
          label={t(($) => $.common.email)}
          placeholder={t(($) => $.common.email_placeholder)}
          autoFocus
        />
        <PasswordField
          id="login-password"
          value={password}
          onChange={setPassword}
          label={t(($) => $.common.password)}
          autoComplete="current-password"
          showLabel={t(($) => $.common.show_password)}
          hideLabel={t(($) => $.common.hide_password)}
          trailing={
            <button
              type="button"
              className="text-caption text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
              onClick={() => {
                goToStep("reset_email");
                setPassword("");
                setError("");
              }}
            >
              {t(($) => $.signin.forgot_password)}
            </button>
          }
        />
        <ErrorText>{error}</ErrorText>
      </form>
    </StepCard>
  );
}
