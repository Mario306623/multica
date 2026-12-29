"use client";

import type { ReactNode } from "react";
import { Button } from "@multica/ui/components/ui/button";
import { useT } from "../i18n";
import { formatCliCallbackHost } from "./cli-callback";
import { AuthBrandPanel } from "./auth-brand-panel";
import { AuthShell } from "./auth-shell";

export interface CliAuthorizeCardProps {
  logo?: ReactNode;
  email: string;
  callbackUrl: string;
  loading?: boolean;
  error?: string;
  onAuthorize: () => void;
  secondaryLabel: string;
  onSecondaryAction: () => void;
}

export function CliAuthorizeCard({
  logo,
  email,
  callbackUrl,
  loading = false,
  error,
  onAuthorize,
  secondaryLabel,
  onSecondaryAction,
}: CliAuthorizeCardProps) {
  const { t } = useT("auth");
  const callbackHost = formatCliCallbackHost(callbackUrl);

  return (
    <AuthShell aside={<AuthBrandPanel />}>
      <div className="animate-inbox-enter-next flex flex-col gap-6">
        <div className="flex flex-col gap-2">
          {logo && <div className="mb-2">{logo}</div>}
          <h1 className="font-heading text-display-sm font-semibold tracking-tight">
            {t(($) => $.cli.title)}
          </h1>
          <p className="text-body text-muted-foreground">
            {t(($) => $.cli.description, { email })}
          </p>
        </div>
        <div className="rounded-lg border bg-muted/50 px-3.5 py-2.5">
          <p className="text-caption text-muted-foreground">
            {t(($) => $.cli.callback_host_label)}
          </p>
          <p
            data-testid="cli-callback-host"
            className="mt-1 font-mono text-body font-medium break-all text-foreground"
          >
            {callbackHost}
          </p>
        </div>
        {error && (
          <p
            role="alert"
            className="animate-inbox-enter-fade text-body text-destructive"
          >
            {error}
          </p>
        )}
        <div className="flex flex-col gap-3">
          <Button
            onClick={onAuthorize}
            disabled={loading}
            className="w-full"
            size="lg"
          >
            {loading ? t(($) => $.cli.authorizing) : t(($) => $.cli.authorize)}
          </Button>
          <Button
            variant="ghost"
            className="w-full"
            disabled={loading}
            onClick={onSecondaryAction}
          >
            {secondaryLabel}
          </Button>
        </div>
      </div>
    </AuthShell>
  );
}
