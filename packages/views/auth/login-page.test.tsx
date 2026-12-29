import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor, act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactElement, ReactNode } from "react";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../locales/en/common.json";
import enAuth from "../locales/en/auth.json";
import enSettings from "../locales/en/settings.json";

const TEST_RESOURCES = {
  en: { common: enCommon, auth: enAuth, settings: enSettings },
};

function I18nWrapper({ children }: { children: ReactNode }) {
  return (
    <I18nProvider locale="en" resources={TEST_RESOURCES}>
      {children}
    </I18nProvider>
  );
}

function renderWithI18n(ui: ReactElement) {
  return render(ui, { wrapper: I18nWrapper });
}

// ---------------------------------------------------------------------------
// Hoisted mocks
// ---------------------------------------------------------------------------

const mockSendSignupCode = vi.hoisted(() => vi.fn());
const mockSendPasswordResetCode = vi.hoisted(() => vi.fn());
const mockSignup = vi.hoisted(() => vi.fn());
const mockLogin = vi.hoisted(() => vi.fn());
const mockResetPassword = vi.hoisted(() => vi.fn());
const mockApiListWorkspaces = vi.hoisted(() => vi.fn());
const mockApiLogin = vi.hoisted(() => vi.fn());
const mockApiSetToken = vi.hoisted(() => vi.fn());
const mockApiGetMe = vi.hoisted(() => vi.fn());
const mockApiIssueCliToken = vi.hoisted(() => vi.fn());
const mockSetQueryData = vi.hoisted(() => vi.fn());
// Mutable slice of auth state the component subscribes to.
const mockAuthState = vi.hoisted(() => ({ expired: false, accessNotAllowed: false }));

const PASSWORD = "hunter2hunter2";

vi.mock("@tanstack/react-query", async () => {
  const actual = await vi.importActual<typeof import("@tanstack/react-query")>(
    "@tanstack/react-query",
  );
  return { ...actual, useQueryClient: () => ({ setQueryData: mockSetQueryData }) };
});

vi.mock("@multica/core/auth", () => ({
  useAuthStore: Object.assign(
    // Zustand hook form — component may call useAuthStore(selector)
    (selector?: (s: unknown) => unknown) => {
      const state = {
        sendSignupCode: mockSendSignupCode,
        sendPasswordResetCode: mockSendPasswordResetCode,
        signup: mockSignup,
        login: mockLogin,
        resetPassword: mockResetPassword,
        expired: mockAuthState.expired,
        accessNotAllowed: mockAuthState.accessNotAllowed,
      };
      return selector ? selector(state) : state;
    },
    {
      getState: () => ({
        sendSignupCode: mockSendSignupCode,
        sendPasswordResetCode: mockSendPasswordResetCode,
        signup: mockSignup,
        login: mockLogin,
        resetPassword: mockResetPassword,
      }),
    },
  ),
}));

vi.mock("@multica/core/api", () => ({
  api: {
    listWorkspaces: mockApiListWorkspaces,
    login: mockApiLogin,
    setToken: mockApiSetToken,
    getMe: mockApiGetMe,
    issueCliToken: mockApiIssueCliToken,
  },
}));

vi.mock("@multica/core/types", () => ({}));

// ---------------------------------------------------------------------------
// Import after mocks
// ---------------------------------------------------------------------------

import { LoginPage, validateCliCallback } from "./login-page";
import { consumeGoogleOAuthState } from "./google-oauth-state";

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

function getOTPInput() {
  // input-otp renders a single hidden <input> that holds the OTP value
  return screen.getByRole("textbox", { hidden: true });
}

/** Sign-in form filled in and ready to submit. */
async function fillSignIn(
  user: ReturnType<typeof userEvent.setup>,
  email = "test@example.com",
  password = PASSWORD,
) {
  await user.type(screen.getByLabelText("Email"), email);
  await user.type(screen.getByLabelText("Password"), password);
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

describe("LoginPage", () => {
  const onSuccess = vi.fn();

  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.clearAllMocks();
    mockAuthState.expired = false;
    mockAuthState.accessNotAllowed = false;
    // Default: no existing session (getMe rejects when no auth)
    mockApiGetMe.mockRejectedValue(new Error("unauthorized"));
    localStorage.clear();
    sessionStorage.clear();
    // Reset window.location for tests that change it
    Object.defineProperty(window, "location", {
      writable: true,
      value: { href: "http://localhost:3000" },
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  // -------------------------------------------------------------------------
  // Sign-in step rendering
  // -------------------------------------------------------------------------

  it("says the session expired when that is why the user is here", () => {
    mockAuthState.expired = true;
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    expect(
      screen.getByText(/your session expired/i),
    ).toBeInTheDocument();
  });

  it("says the account is not allowed when the access allowlist ended the session", () => {
    mockAuthState.expired = true;
    mockAuthState.accessNotAllowed = true;
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    expect(screen.getByText(/this account is not allowed to use this instance/i)).toBeInTheDocument();
    expect(screen.queryByText(/your session expired/i)).not.toBeInTheDocument();
  });

  it("stays quiet on an ordinary visit to the login page", () => {
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    expect(screen.queryByText(/your session expired/i)).not.toBeInTheDocument();
  });

  it("renders email and password form with 'Sign in to Multica' title", () => {
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    expect(
      screen.getByText(/sign in to multica/i),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/enter your email and password/i),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Email")).toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /^sign in$/i }),
    ).toBeInTheDocument();
  });

  it("offers registration and password reset from the sign-in step", () => {
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    expect(screen.getByRole("button", { name: /create an account/i })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /forgot password/i })).toBeInTheDocument();
  });

  it("keeps the sign-in button disabled until both fields are filled", async () => {
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    const button = screen.getByRole("button", { name: /^sign in$/i });
    const user = userEvent.setup();

    expect(button).toBeDisabled();
    await user.type(screen.getByLabelText("Email"), "test@example.com");
    expect(button).toBeDisabled();
    await user.type(screen.getByLabelText("Password"), PASSWORD);
    expect(button).not.toBeDisabled();
  });

  it("toggles password visibility", async () => {
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    const user = userEvent.setup();
    const password = screen.getByLabelText("Password");
    expect(password).toHaveAttribute("type", "password");

    await user.click(screen.getByRole("button", { name: /show password/i }));
    expect(password).toHaveAttribute("type", "text");

    await user.click(screen.getByRole("button", { name: /hide password/i }));
    expect(password).toHaveAttribute("type", "password");
  });

  // -------------------------------------------------------------------------
  // Password sign-in
  // -------------------------------------------------------------------------

  it("calls login, seeds workspace list cache, then onSuccess", async () => {
    mockLogin.mockResolvedValueOnce(undefined);
    mockApiListWorkspaces.mockResolvedValueOnce([{ id: "ws-1" }]);

    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await fillSignIn(user);
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    await waitFor(() => {
      expect(mockLogin).toHaveBeenCalledWith({
        email: "test@example.com",
        password: PASSWORD,
      });
      expect(mockApiListWorkspaces).toHaveBeenCalled();
      // The workspace list is seeded into React Query so onSuccess can read
      // it synchronously to compute a destination URL.
      expect(mockSetQueryData).toHaveBeenCalledWith(
        expect.arrayContaining(["workspaces", "list"]),
        [{ id: "ws-1" }],
      );
      expect(onSuccess).toHaveBeenCalled();
    });
  });

  it("shows 'Signing in...' while submitting", async () => {
    // Never resolve so loading stays true
    mockLogin.mockReturnValueOnce(new Promise(() => {}));
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await fillSignIn(user);
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    expect(screen.getByText(/signing in/i)).toBeInTheDocument();
  });

  it("shows the server's message when sign-in fails", async () => {
    mockLogin.mockRejectedValueOnce(new Error("invalid email or password"));
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await fillSignIn(user);
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    await waitFor(() => {
      expect(screen.getByText("invalid email or password")).toBeInTheDocument();
    });
    expect(onSuccess).not.toHaveBeenCalled();
  });

  it("shows generic error when login throws non-Error", async () => {
    mockLogin.mockRejectedValueOnce("boom");
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await fillSignIn(user);
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    await waitFor(() => {
      expect(screen.getByText(/sign-in failed/i)).toBeInTheDocument();
    });
  });

  // -------------------------------------------------------------------------
  // Registration
  // -------------------------------------------------------------------------

  it("registers with an emailed code and a password, then signs in", async () => {
    mockSendSignupCode.mockResolvedValueOnce(undefined);
    mockSignup.mockResolvedValueOnce(undefined);
    mockApiListWorkspaces.mockResolvedValueOnce([{ id: "ws-1" }]);

    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(mockSendSignupCode).toHaveBeenCalledWith("new@example.com");
      expect(screen.getByText(/confirm your email/i)).toBeInTheDocument();
    });

    await user.type(getOTPInput(), "123456");
    await user.type(screen.getByLabelText("Password"), PASSWORD);
    await user.click(screen.getByRole("button", { name: /^create account$/i }));

    await waitFor(() => {
      expect(mockSignup).toHaveBeenCalledWith({
        email: "new@example.com",
        code: "123456",
        password: PASSWORD,
      });
      expect(onSuccess).toHaveBeenCalled();
    });
  });

  it("autofocuses the OTP input when the code step opens", async () => {
    mockSendSignupCode.mockResolvedValueOnce(undefined);
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText(/confirm your email/i)).toBeInTheDocument();
    });

    // The OTP field should be focused on mount so the user can type the code
    // without clicking it first — important when repeatedly switching accounts.
    expect(getOTPInput()).toHaveFocus();
  });

  it("shows error when sending the signup code fails", async () => {
    mockSendSignupCode.mockRejectedValueOnce(new Error("Rate limited"));
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText("Rate limited")).toBeInTheDocument();
    });
  });

  it("shows generic error when sending the signup code throws non-Error", async () => {
    mockSendSignupCode.mockRejectedValueOnce("boom");
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(
        screen.getByText(/failed to send code/i),
      ).toBeInTheDocument();
    });
  });

  it("rejects a short password without spending a code attempt", async () => {
    mockSendSignupCode.mockResolvedValueOnce(undefined);
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText(/confirm your email/i)).toBeInTheDocument();
    });

    await user.type(getOTPInput(), "123456");
    await user.type(screen.getByLabelText("Password"), "short");
    await user.click(screen.getByRole("button", { name: /^create account$/i }));

    expect(await screen.findByText(/use at least 8 characters/i)).toBeInTheDocument();
    expect(mockSignup).not.toHaveBeenCalled();
  });

  it("shows error on invalid code", async () => {
    mockSendSignupCode.mockResolvedValueOnce(undefined);
    mockSignup.mockRejectedValueOnce(new Error("Invalid code"));

    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText(/confirm your email/i)).toBeInTheDocument();
    });

    await user.type(getOTPInput(), "000000");
    await user.type(screen.getByLabelText("Password"), PASSWORD);
    await user.click(screen.getByRole("button", { name: /^create account$/i }));

    await waitFor(() => {
      expect(screen.getByText("Invalid code")).toBeInTheDocument();
    });
    expect(onSuccess).not.toHaveBeenCalled();
  });

  // -------------------------------------------------------------------------
  // Password reset
  // -------------------------------------------------------------------------

  it("resets the password with an emailed code and signs in", async () => {
    mockSendPasswordResetCode.mockResolvedValueOnce(undefined);
    mockResetPassword.mockResolvedValueOnce(undefined);
    mockApiListWorkspaces.mockResolvedValueOnce([{ id: "ws-1" }]);

    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /forgot password/i }));
    await user.type(screen.getByLabelText("Email"), "known@example.com");
    await user.click(screen.getByRole("button", { name: /send code/i }));

    await waitFor(() => {
      expect(mockSendPasswordResetCode).toHaveBeenCalledWith("known@example.com");
      expect(screen.getByText(/set a new password/i)).toBeInTheDocument();
    });

    await user.type(getOTPInput(), "654321");
    await user.type(screen.getByLabelText("New password"), PASSWORD);
    await user.click(screen.getByRole("button", { name: /^reset password$/i }));

    await waitFor(() => {
      expect(mockResetPassword).toHaveBeenCalledWith({
        email: "known@example.com",
        code: "654321",
        password: PASSWORD,
      });
      expect(onSuccess).toHaveBeenCalled();
    });
  });

  it("never calls signup from the reset flow", async () => {
    mockSendPasswordResetCode.mockResolvedValueOnce(undefined);
    mockResetPassword.mockResolvedValueOnce(undefined);
    mockApiListWorkspaces.mockResolvedValueOnce([]);

    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /forgot password/i }));
    await user.type(screen.getByLabelText("Email"), "known@example.com");
    await user.click(screen.getByRole("button", { name: /send code/i }));

    await waitFor(() => {
      expect(screen.getByText(/set a new password/i)).toBeInTheDocument();
    });

    await user.type(getOTPInput(), "654321");
    await user.type(screen.getByLabelText("New password"), PASSWORD);
    await user.click(screen.getByRole("button", { name: /^reset password$/i }));

    await waitFor(() => {
      expect(mockResetPassword).toHaveBeenCalled();
    });
    expect(mockSendSignupCode).not.toHaveBeenCalled();
    expect(mockSignup).not.toHaveBeenCalled();
  });

  // -------------------------------------------------------------------------
  // Resend code with cooldown
  // -------------------------------------------------------------------------

  it("disables resend button during cooldown", async () => {
    mockSendSignupCode.mockResolvedValue(undefined);
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText(/confirm your email/i)).toBeInTheDocument();
    });

    // After transitioning to code step, cooldown is 60s
    const resendBtn = screen.getByRole("button", { name: /resend in/i });
    expect(resendBtn).toBeDisabled();
  });

  it("sends the signup code again when resend is clicked after cooldown", async () => {
    mockSendSignupCode.mockResolvedValue(undefined);
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText(/confirm your email/i)).toBeInTheDocument();
    });

    // The code was sent once for the initial send
    expect(mockSendSignupCode).toHaveBeenCalledTimes(1);

    // Advance past the 60s cooldown one second at a time so React can
    // process each setCooldown state update between ticks.
    for (let i = 0; i < 61; i++) {
      await act(async () => {
        vi.advanceTimersByTime(1_000);
      });
    }

    await waitFor(() => {
      expect(screen.getByText(/resend code/i)).toBeInTheDocument();
    });

    const resendBtn = screen.getByRole("button", { name: /resend code/i });
    expect(resendBtn).not.toBeDisabled();

    await user.click(resendBtn);
    expect(mockSendSignupCode).toHaveBeenCalledTimes(2);
  });

  // -------------------------------------------------------------------------
  // Back navigation
  // -------------------------------------------------------------------------

  it("back button on the code step returns to the email step", async () => {
    mockSendSignupCode.mockResolvedValueOnce(undefined);
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText(/confirm your email/i)).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: /back/i }));

    expect(
      screen.getByText(/create your account/i),
    ).toBeInTheDocument();
  });

  it("back button on the email step returns to sign in", async () => {
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /create an account/i }));
    await user.click(screen.getByRole("button", { name: /back/i }));

    expect(
      screen.getByText(/sign in to multica/i),
    ).toBeInTheDocument();
  });

  // -------------------------------------------------------------------------
  // Google OAuth
  // -------------------------------------------------------------------------

  it("renders Google OAuth button when google prop provided", () => {
    render(
      <LoginPage
        onSuccess={onSuccess}
        google={{ clientId: "goog-123", redirectUri: "http://localhost/cb" }}
      />,
    );
    expect(
      screen.getByRole("button", { name: /continue with google/i }),
    ).toBeInTheDocument();
  });

  it("hides Google OAuth button when google prop omitted", () => {
    renderWithI18n(<LoginPage onSuccess={onSuccess} />);
    expect(
      screen.queryByRole("button", { name: /continue with google/i }),
    ).not.toBeInTheDocument();
  });

  it("stores CSRF state and sensitive metadata in sessionStorage when starting Google OAuth", async () => {
    renderWithI18n(
      <LoginPage
        onSuccess={onSuccess}
        google={{
          clientId: "goog-123",
          redirectUri: "http://localhost/auth/callback",
          statePayload: {
            cliCallback: "http://127.0.0.1:46233/callback",
            cliState: "cli-state-1",
            next: "/invite/abc",
          },
        }}
      />,
    );

    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: /continue with google/i }),
    );

    const redirectUrl = new URL(window.location.href);
    expect(redirectUrl.origin).toBe("https://accounts.google.com");
    const stateParam = redirectUrl.searchParams.get("state");
    expect(stateParam).toMatch(/^[0-9a-f]{48}$/);
    expect(stateParam).not.toContain("cli_callback");
    expect(stateParam).not.toContain("127.0.0.1");

    const stored = consumeGoogleOAuthState(stateParam);
    expect(stored).toMatchObject({
      cliCallback: "http://127.0.0.1:46233/callback",
      cliState: "cli-state-1",
      next: "/invite/abc",
    });
  });

  // -------------------------------------------------------------------------
  // CLI callback — existing session
  // -------------------------------------------------------------------------

  it("shows cli_confirm step when existing session + cliCallback", async () => {
    localStorage.setItem("multica_token", "existing-jwt");
    // Cookie attempt fails first, then localStorage fallback succeeds
    mockApiGetMe
      .mockRejectedValueOnce(new Error("no cookie"))
      .mockResolvedValueOnce({
        id: "u-1",
        email: "user@example.com",
        name: "Test User",
      });

    render(
      <LoginPage
        onSuccess={onSuccess}
        cliCallback={{ url: "http://localhost:9876/callback", state: "abc" }}
      />,
    );

    await waitFor(() => {
      expect(
        screen.getByText(/authorize cli/i),
      ).toBeInTheDocument();
    });
    expect(screen.getByText(/user@example.com/)).toBeInTheDocument();
    expect(screen.getByTestId("cli-callback-host")).toHaveTextContent(
      "localhost:9876",
    );
    expect(
      screen.getByRole("button", { name: /authorize/i }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /use a different account/i }),
    ).toBeInTheDocument();
  });

  it("still finds the stored token after the cookie probe's 401 clears it", async () => {
    localStorage.setItem("multica_token", "existing-jwt");
    // The cookie probe 401s, and a 401 ends the session — which wipes the very
    // key the localStorage fallback is about to look for. The component has to
    // have read it before probing, or token-mode users can never authorize a
    // CLI (they land on the sign-in step instead).
    mockApiGetMe
      .mockImplementationOnce(() => {
        localStorage.removeItem("multica_token");
        return Promise.reject(new Error("no cookie"));
      })
      .mockResolvedValueOnce({
        id: "u-1",
        email: "user@example.com",
        name: "Test User",
      });

    render(
      <LoginPage
        onSuccess={onSuccess}
        cliCallback={{ url: "http://localhost:9876/callback", state: "abc" }}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText(/authorize cli/i)).toBeInTheDocument();
    });
    expect(mockApiSetToken).toHaveBeenCalledWith("existing-jwt");
    expect(localStorage.getItem("multica_token")).toBe("existing-jwt");
  });

  it("CLI authorize button redirects to callback URL", async () => {
    localStorage.setItem("multica_token", "existing-jwt");
    // Cookie attempt fails, localStorage fallback succeeds
    mockApiGetMe
      .mockRejectedValueOnce(new Error("no cookie"))
      .mockResolvedValueOnce({
        id: "u-1",
        email: "user@example.com",
        name: "Test User",
      });
    const onTokenObtained = vi.fn();

    render(
      <LoginPage
        onSuccess={onSuccess}
        onTokenObtained={onTokenObtained}
        cliCallback={{ url: "http://localhost:9876/callback", state: "abc" }}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText(/authorize cli/i)).toBeInTheDocument();
    });

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^authorize$/i }));

    expect(onTokenObtained).toHaveBeenCalled();
    expect(window.location.href).toContain(
      "http://localhost:9876/callback?token=existing-jwt&state=abc",
    );
  });

  it("'Use a different account' returns to sign-in step", async () => {
    localStorage.setItem("multica_token", "existing-jwt");
    // Cookie attempt fails, localStorage fallback succeeds
    mockApiGetMe
      .mockRejectedValueOnce(new Error("no cookie"))
      .mockResolvedValueOnce({
        id: "u-1",
        email: "user@example.com",
        name: "Test User",
      });

    render(
      <LoginPage
        onSuccess={onSuccess}
        cliCallback={{ url: "http://localhost:9876/callback", state: "abc" }}
      />,
    );

    await waitFor(() => {
      expect(
        screen.getByText(/authorize cli/i),
      ).toBeInTheDocument();
    });

    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: /use a different account/i }),
    );

    expect(
      screen.getByText(/sign in to multica/i),
    ).toBeInTheDocument();
  });

  // -------------------------------------------------------------------------
  // CLI callback — cookie-based session (no localStorage token)
  // -------------------------------------------------------------------------

  it("detects cookie-based session and shows cli_confirm when no localStorage token", async () => {
    // No localStorage token — getMe succeeds via HttpOnly cookie
    mockApiGetMe.mockResolvedValueOnce({
      id: "u-1",
      email: "cookie@example.com",
      name: "Cookie User",
    });

    render(
      <LoginPage
        onSuccess={onSuccess}
        cliCallback={{ url: "http://localhost:9876/callback", state: "abc" }}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText(/authorize cli/i)).toBeInTheDocument();
    });
    expect(screen.getByText(/cookie@example.com/)).toBeInTheDocument();
  });

  it("CLI authorize with cookie session calls issueCliToken and redirects", async () => {
    // No localStorage token — getMe succeeds via cookie
    mockApiGetMe.mockResolvedValueOnce({
      id: "u-1",
      email: "cookie@example.com",
      name: "Cookie User",
    });
    mockApiIssueCliToken.mockResolvedValueOnce({ token: "fresh-jwt" });
    const onTokenObtained = vi.fn();

    render(
      <LoginPage
        onSuccess={onSuccess}
        onTokenObtained={onTokenObtained}
        cliCallback={{ url: "http://localhost:9876/callback", state: "abc" }}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText(/authorize cli/i)).toBeInTheDocument();
    });

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^authorize$/i }));

    await waitFor(() => {
      expect(mockApiIssueCliToken).toHaveBeenCalled();
      expect(onTokenObtained).toHaveBeenCalled();
      expect(window.location.href).toContain(
        "http://localhost:9876/callback?token=fresh-jwt&state=abc",
      );
    });
  });

  // -------------------------------------------------------------------------
  // CLI callback — fresh sign-in requires explicit confirmation
  // -------------------------------------------------------------------------

  it("CLI password sign-in shows confirmation with target host before redirecting", async () => {
    mockApiLogin.mockResolvedValueOnce({
      token: "new-jwt-token",
      user: { id: "u-cli", email: "cli@example.com", name: "CLI User" },
    });
    const onTokenObtained = vi.fn();

    renderWithI18n(
      <LoginPage
        onSuccess={onSuccess}
        onTokenObtained={onTokenObtained}
        cliCallback={{ url: "http://localhost:9876/callback", state: "xyz" }}
      />,
    );

    const user = userEvent.setup();
    await fillSignIn(user, "cli@example.com");
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    await waitFor(() => {
      expect(mockApiLogin).toHaveBeenCalledWith({
        email: "cli@example.com",
        password: PASSWORD,
      });
      expect(screen.getByText(/authorize cli/i)).toBeInTheDocument();
    });

    // Must NOT redirect before the user clicks Authorize.
    expect(window.location.href).toBe("http://localhost:3000");
    expect(screen.getByText(/cli@example.com/)).toBeInTheDocument();
    expect(screen.getByTestId("cli-callback-host")).toHaveTextContent(
      "localhost:9876",
    );

    await user.click(screen.getByRole("button", { name: /^authorize$/i }));

    await waitFor(() => {
      expect(onTokenObtained).toHaveBeenCalled();
      expect(window.location.href).toContain(
        "http://localhost:9876/callback?token=new-jwt-token&state=xyz",
      );
    });

    // The store must not adopt the session in the CLI path.
    expect(mockLogin).not.toHaveBeenCalled();
    // onSuccess should NOT be called in CLI path — redirect handles it
    expect(onSuccess).not.toHaveBeenCalled();
  });

  // -------------------------------------------------------------------------
  // Logo prop
  // -------------------------------------------------------------------------

  it("renders logo when provided", () => {
    render(
      <LoginPage
        onSuccess={onSuccess}
        logo={<div data-testid="custom-logo">Logo</div>}
      />,
    );
    expect(screen.getByTestId("custom-logo")).toBeInTheDocument();
  });

  // -------------------------------------------------------------------------
  // onTokenObtained callback
  // -------------------------------------------------------------------------

  it("calls onTokenObtained after successful sign-in", async () => {
    mockLogin.mockResolvedValueOnce(undefined);
    mockApiListWorkspaces.mockResolvedValueOnce([{ id: "ws-1" }]);
    const onTokenObtained = vi.fn();

    render(
      <LoginPage
        onSuccess={onSuccess}
        onTokenObtained={onTokenObtained}
      />,
    );

    const user = userEvent.setup();
    await fillSignIn(user);
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    await waitFor(() => {
      expect(onTokenObtained).toHaveBeenCalled();
      expect(onSuccess).toHaveBeenCalled();
    });
  });

});

// ---------------------------------------------------------------------------
// validateCliCallback (exported helper)
// ---------------------------------------------------------------------------

describe("validateCliCallback", () => {
  it("accepts loopback hosts by default (localhost, 127.0.0.1, [::1])", () => {
    expect(validateCliCallback("http://localhost:9876/callback")).toBe(true);
    expect(validateCliCallback("http://127.0.0.1:8080/cb")).toBe(true);
    expect(validateCliCallback("http://[::1]:9876/callback")).toBe(true);
  });

  it("rejects RFC 1918 private IPs by default when allowPrivateIps is not enabled", () => {
    expect(validateCliCallback("http://10.0.0.5:9876/callback")).toBe(false);
    expect(validateCliCallback("http://172.16.0.1:9876/callback")).toBe(false);
    expect(validateCliCallback("http://192.168.1.131:41117/callback")).toBe(false);
    expect(
      validateCliCallback("http://192.168.1.131:41117/callback", {
        allowPrivateIps: false,
      }),
    ).toBe(false);
  });

  it("accepts strictly parsed RFC 1918 IPv4 literals when allowPrivateIps is enabled", () => {
    expect(
      validateCliCallback("http://10.0.0.5:9876/callback", {
        allowPrivateIps: true,
      }),
    ).toBe(true);
    expect(
      validateCliCallback("http://10.255.255.255:1234/cb", {
        allowPrivateIps: true,
      }),
    ).toBe(true);
    expect(
      validateCliCallback("http://172.16.0.1:9876/callback", {
        allowPrivateIps: true,
      }),
    ).toBe(true);
    expect(
      validateCliCallback("http://172.31.255.255:1234/cb", {
        allowPrivateIps: true,
      }),
    ).toBe(true);
    expect(
      validateCliCallback("http://192.168.1.131:41117/callback", {
        allowPrivateIps: true,
      }),
    ).toBe(true);
    expect(
      validateCliCallback("http://192.168.0.1:8080/cb", {
        allowPrivateIps: true,
      }),
    ).toBe(true);
  });

  it.each([
    "http://10.evil.com/",
    "http://10.evil.com:9876/callback",
    "http://192.168.attacker.net/",
    "http://192.168.1.attacker.net:9876/callback",
    "http://172.16.x.evil.com/",
    "http://172.16.0.1.evil.com:9876/callback",
    "http://127.0.0.1.evil.com:9876/callback",
    "http://localhost.evil.com:9876/callback",
  ])("always rejects lookalike domain %s regardless of allowPrivateIps", (url) => {
    expect(validateCliCallback(url)).toBe(false);
    expect(validateCliCallback(url, { allowPrivateIps: true })).toBe(false);
  });

  it("rejects 172.x outside 16-31 range even with allowPrivateIps", () => {
    expect(
      validateCliCallback("http://172.15.0.1:9876/callback", {
        allowPrivateIps: true,
      }),
    ).toBe(false);
    expect(
      validateCliCallback("http://172.32.0.1:9876/callback", {
        allowPrivateIps: true,
      }),
    ).toBe(false);
  });

  it("rejects https:// URLs and URLs with embedded credentials", () => {
    expect(validateCliCallback("https://localhost:9876/callback")).toBe(false);
    expect(validateCliCallback("http://user:pass@127.0.0.1:9876/callback")).toBe(
      false,
    );
  });

  it("rejects public IPs and domains", () => {
    expect(validateCliCallback("http://evil.com:9876/callback")).toBe(false);
    expect(validateCliCallback("http://8.8.8.8:9876/callback")).toBe(false);
    expect(
      validateCliCallback("http://192.169.1.1:9876/callback", {
        allowPrivateIps: true,
      }),
    ).toBe(false);
  });

  it.each(["198.18.0.1", "100.64.0.1", "169.254.1.1", "[fd00::1]"])(
    "rejects unsupported callback address %s",
    (host) => {
      expect(validateCliCallback(`http://${host}:9876/callback`)).toBe(false);
      expect(
        validateCliCallback(`http://${host}:9876/callback`, {
          allowPrivateIps: true,
        }),
      ).toBe(false);
    },
  );

  it("rejects invalid URLs", () => {
    expect(validateCliCallback("not-a-url")).toBe(false);
  });
});
