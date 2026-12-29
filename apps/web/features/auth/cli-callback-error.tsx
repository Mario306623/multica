"use client";

import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@multica/ui/components/ui/card";
import { useT } from "@multica/views/i18n";
import { AuthShell } from "@multica/views/auth";

export function CliCallbackError() {
  const { t } = useT("auth");
  return (
    <AuthShell>
      <Card className="animate-inbox-enter-fade w-full py-6 shadow-[var(--floating-shadow)]" role="alert">
        <CardHeader className="px-6 text-center">
          <CardTitle className="text-display-sm font-semibold tracking-tight">
            {t(($) => $.web.cli_callback.failed_title)}
          </CardTitle>
          <CardDescription>
            {t(($) => $.web.cli_callback.invalid_description)}
          </CardDescription>
        </CardHeader>
      </Card>
    </AuthShell>
  );
}
