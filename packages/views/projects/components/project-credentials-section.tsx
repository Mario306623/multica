"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import { Loader2, Pencil, Trash2 } from "@multica/ui/icons";
import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import { Badge } from "@multica/ui/components/ui/badge";
import { Button } from "@multica/ui/components/ui/button";
import { IconButton } from "@multica/ui/components/common/icon-button";
import { Input } from "@multica/ui/components/ui/input";
import { Label } from "@multica/ui/components/ui/label";
import { useCurrentWorkspace } from "@multica/core/paths";
import { useCurrentMember } from "@multica/core/permissions";
import {
  projectCredentialListOptions,
  useDeleteProjectCredential,
  useUpsertProjectCredential,
} from "@multica/core/project-credentials/queries";
import { useT } from "../../i18n";
import { ObjectSection, ObjectSectionCard } from "../../layout/object-page";

// Project credentials section of the project page.
//
// The four Jenkins values only work together: a run triggers a build when the
// project stores all of them, and the build step is skipped when it stores
// none. So they are one setting rather than four rows — the group reads as
// stored only when every key has a value, and replacing it types the values
// together. The server returns the build target in the clear, so a stored URL,
// job and user are shown as they are; the API token comes back masked and is
// only ever replaced.

const JENKINS_URL_KEY = "JENKINS_URL";
const JENKINS_JOB_KEY = "JENKINS_JOB";
const JENKINS_USER_KEY = "JENKINS_USER";
const JENKINS_API_TOKEN_KEY = "JENKINS_API_TOKEN";

type FieldKey =
  | typeof JENKINS_URL_KEY
  | typeof JENKINS_JOB_KEY
  | typeof JENKINS_USER_KEY
  | typeof JENKINS_API_TOKEN_KEY;

const FIELDS: { key: FieldKey; secret: boolean }[] = [
  { key: JENKINS_URL_KEY, secret: false },
  { key: JENKINS_JOB_KEY, secret: false },
  { key: JENKINS_USER_KEY, secret: false },
  { key: JENKINS_API_TOKEN_KEY, secret: true },
];

// Mirrors the server's limit so an obvious mistake costs no round trip; the
// server stays the authority on everything else.
const MAX_VALUE_BYTES = 8 * 1024;
const MASKED_VALUE = "••••••••";

function byteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

export function ProjectCredentialsSection({ projectId }: { projectId: string }) {
  const { t } = useT("projects");
  const fieldLabels: Record<FieldKey, string> = {
    [JENKINS_URL_KEY]: t(($) => $.credentials.url_label),
    [JENKINS_JOB_KEY]: t(($) => $.credentials.job_label),
    [JENKINS_USER_KEY]: t(($) => $.credentials.user_label),
    [JENKINS_API_TOKEN_KEY]: t(($) => $.credentials.token_label),
  };
  const workspace = useCurrentWorkspace();
  const wsId = workspace?.id ?? "";
  const currentMember = useCurrentMember(wsId);
  const canManage =
    !currentMember.isLoading &&
    (currentMember.role === "owner" || currentMember.role === "admin");

  const listQuery = useQuery({
    ...projectCredentialListOptions(projectId),
    // A member would only collect a 403; the section stays hidden for them.
    enabled: canManage && projectId !== "",
  });
  const upsert = useUpsertProjectCredential(projectId);
  const remove = useDeleteProjectCredential(projectId);

  const rows = useMemo(() => listQuery.data ?? [], [listQuery.data]);
  const storedKeys = useMemo(
    () => new Set(rows.filter((row) => row.has_value).map((row) => row.key)),
    [rows],
  );
  // The server returns a value only for the keys it reports in the clear, so
  // an empty one means "kept sealed" — the API token, or a server that
  // predates the field.
  const storedValues = useMemo(
    () => new Map(rows.map((row) => [row.key, row.value])),
    [rows],
  );
  const allStored = FIELDS.every((field) => storedKeys.has(field.key));
  const anyStored = FIELDS.some((field) => storedKeys.has(field.key));

  // Per-key drafts. A value is never prefilled: replacing one means typing it.
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [replacing, setReplacing] = useState(false);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const inputMode = !allStored || replacing;
  const idPrefix = useId();

  // The page can unmount while a write is in flight (a tab switch). The toast is
  // attached to the promise so the outcome still reaches the user; local state
  // is only touched while this component is still mounted.
  const mounted = useRef(true);
  useEffect(() => {
    // StrictMode runs the cleanup and then the effect again on mount, so the
    // flag has to be set here as well.
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const startReplace = () => {
    if (pending) return;
    setError("");
    setDraft({});
    setReplacing(true);
  };

  const cancelReplace = () => {
    if (pending) return;
    setError("");
    setDraft({});
    setReplacing(false);
  };

  const submit = () => {
    if (pending) return;
    // A blank field keeps what is stored; one that is neither stored nor typed
    // leaves the group incomplete, which is what the badge reports.
    const missing = FIELDS.some(
      (field) => !(draft[field.key] ?? "").trim() && !storedKeys.has(field.key),
    );
    if (missing) {
      setError(t(($) => $.credentials.required));
      return;
    }
    if (FIELDS.some((field) => byteLength(draft[field.key] ?? "") > MAX_VALUE_BYTES)) {
      setError(t(($) => $.credentials.value_too_long));
      return;
    }
    setError("");
    const writes = FIELDS.filter(
      (field) => (draft[field.key] ?? "").trim() !== "",
    ).map((field) =>
      upsert.mutateAsync({ key: field.key, value: draft[field.key] ?? "" }),
    );
    if (writes.length === 0) {
      setDraft({});
      setReplacing(false);
      return;
    }
    setPending(true);
    void Promise.all(writes).then(
      () => {
        toast.success(t(($) => $.credentials.saved_toast));
        if (!mounted.current) return;
        setPending(false);
        setDraft({});
        setReplacing(false);
      },
      (writeError: unknown) => {
        toast.error(
          errorMessage(writeError, t(($) => $.credentials.save_failed_toast)),
        );
        if (!mounted.current) return;
        setPending(false);
      },
    );
  };

  const clear = () => {
    if (pending) return;
    const writes = FIELDS.filter((field) => storedKeys.has(field.key)).map(
      (field) => remove.mutateAsync(field.key),
    );
    if (writes.length === 0) return;
    setError("");
    setPending(true);
    void Promise.all(writes).then(
      () => {
        toast.success(t(($) => $.credentials.removed_toast));
        if (!mounted.current) return;
        setPending(false);
        setDraft({});
        setReplacing(false);
      },
      (deleteError: unknown) => {
        toast.error(
          errorMessage(deleteError, t(($) => $.credentials.remove_failed_toast)),
        );
        if (!mounted.current) return;
        setPending(false);
      },
    );
  };

  if (!canManage) return null;

  return (
    <ObjectSection
      title={t(($) => $.credentials.section_title)}
      action={
        listQuery.isLoading ? undefined : (
          <Badge variant={allStored ? "secondary" : "outline"}>
            {allStored
              ? t(($) => $.credentials.configured)
              : t(($) => $.credentials.not_configured)}
          </Badge>
        )
      }
    >
      <div className="space-y-2">
        <ObjectSectionCard>
          {listQuery.isError ? (
            <p className="px-4 py-6 text-caption text-destructive">
              {t(($) => $.credentials.load_failed)}
            </p>
          ) : (
            <>
              <div className="grid gap-3 px-4 py-3.5 sm:grid-cols-2">
                {FIELDS.map((field) => {
                  const storedValue = storedValues.get(field.key) ?? "";
                  return (
                    <div key={field.key} className="min-w-0">
                      <div className="mb-1.5 flex items-baseline gap-2">
                        <Label htmlFor={`${idPrefix}-${field.key}`}>
                          {fieldLabels[field.key]}
                        </Label>
                        <span className="truncate font-mono text-caption text-muted-foreground">
                          {field.key}
                        </span>
                      </div>
                      {inputMode ? (
                        <Input
                          id={`${idPrefix}-${field.key}`}
                          type={field.secret ? "password" : "text"}
                          value={draft[field.key] ?? ""}
                          onChange={(event) => {
                            const next = event.target.value;
                            setDraft((current) => ({ ...current, [field.key]: next }));
                            setError("");
                          }}
                          placeholder={t(($) => $.credentials.value_placeholder)}
                          autoComplete="off"
                          disabled={pending}
                          className="font-mono text-caption"
                        />
                      ) : (
                        <Input
                          id={`${idPrefix}-${field.key}`}
                          disabled
                          value={field.secret ? MASKED_VALUE : storedValue || MASKED_VALUE}
                          className="font-mono text-caption"
                        />
                      )}
                    </div>
                  );
                })}
              </div>
              <div className="flex items-center justify-end gap-1 px-4 py-3">
                {inputMode ? (
                  <>
                    <Button size="sm" disabled={pending} onClick={submit}>
                      {pending ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                      ) : null}
                      {t(($) => $.credentials.save_action)}
                    </Button>
                    {allStored ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={pending}
                        onClick={cancelReplace}
                      >
                        {t(($) => $.credentials.cancel_action)}
                      </Button>
                    ) : null}
                  </>
                ) : (
                  <>
                    <IconButton
                      variant="ghost"
                      size="icon-sm"
                      disabled={pending}
                      onClick={startReplace}
                      label={t(($) => $.credentials.edit_action)}
                    >
                      <Pencil className="h-3.5 w-3.5" />
                    </IconButton>
                    <IconButton
                      variant="ghost"
                      size="icon-sm"
                      disabled={pending || !anyStored}
                      onClick={clear}
                      className="text-muted-foreground hover:text-destructive"
                      label={t(($) => $.credentials.clear_action)}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </IconButton>
                  </>
                )}
              </div>
              {error ? (
                <p className="px-4 pb-3.5 text-caption text-destructive">{error}</p>
              ) : null}
            </>
          )}
        </ObjectSectionCard>
        <p className="text-caption text-muted-foreground">
          {t(($) => $.credentials.section_description)}
        </p>
      </div>
    </ObjectSection>
  );
}
