import type { ReactNode } from "react";
import "./login.css";

/**
 * Frame for the sign-in surfaces: the ambient backdrop plus a centred column.
 * The card keeps its own width and spacing; the shell only owns the page, so
 * every auth screen (email, code, CLI authorize, desktop handoff) sits on the
 * same ground.
 */
export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="relative isolate flex min-h-svh w-full items-center justify-center overflow-hidden px-4 py-10">
      <div aria-hidden="true" className="auth-backdrop">
        <div className="auth-glow auth-glow-primary" />
        <div className="auth-glow auth-glow-secondary" />
        <div className="auth-grid" />
      </div>
      <div className="relative w-full max-w-sm">{children}</div>
    </div>
  );
}
