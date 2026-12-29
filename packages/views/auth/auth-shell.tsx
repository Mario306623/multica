import type { ReactNode } from "react";
import "./login.css";

/**
 * Frame for the sign-in surfaces: the ambient backdrop plus a centred column.
 * The column keeps its own width and spacing; the shell only owns the page, so
 * every auth screen (email, code, CLI authorize, desktop handoff) sits on the
 * same ground.
 *
 * `aside` splits the page instead: the brand panel takes the left column from
 * `lg` up and the form keeps the right one. Below `lg` the panel is not laid
 * out at all, so a narrow window still gets the centred column on its own.
 */
export function AuthShell({
  children,
  aside,
}: {
  children: ReactNode;
  aside?: ReactNode;
}) {
  if (!aside) {
    return (
      <div className="relative isolate flex min-h-svh w-full items-center justify-center overflow-hidden px-4 py-10">
        <Backdrop />
        <div className="relative w-full max-w-sm">{children}</div>
      </div>
    );
  }

  return (
    <div className="relative isolate grid min-h-svh w-full lg:grid-cols-[minmax(0,0.92fr)_minmax(0,1.08fr)]">
      {aside}
      <div className="relative flex min-h-svh w-full items-center justify-center overflow-hidden px-6 py-12">
        <Backdrop />
        <div className="relative w-full max-w-sm">{children}</div>
      </div>
    </div>
  );
}

function Backdrop() {
  return (
    <div aria-hidden="true" className="auth-backdrop">
      <div className="auth-glow auth-glow-primary" />
      <div className="auth-glow auth-glow-secondary" />
      <div className="auth-grid" />
    </div>
  );
}