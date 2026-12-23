"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import { Eye, EyeOff, KeyRound, Loader2, Pencil, Plus, Trash2 } from "@multica/ui/icons";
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
  useDeleteWorkspaceCredential,
  useRevealWorkspaceCredential,
  useUpsertWorkspaceCredential,
  workspaceCredentialListOptions,
} from "@multica/core/workspace-credentials/queries";
import { useT } from "../../i18n";
import {
  SettingsCard,
  SettingsReadOnlyNotice,
  SettingsSection,
  SettingsTab,
} from "./settings-layout";

/**
 * The workspace's credentials: environment variables an admin stores once for
 * the whole workspace, which every agent run receives and which the daemon's
 * git commands use to clone and fetch a repository.
 *
 * Values are never part of the list this page reads. A plaintext reaches the
 * browser only through the reveal endpoint, one key at a time, and only after
 * the server has written an audit row — so nothing here fetches on mount.
 */

// These mirror the server's limits so an obvious mistake costs no round trip.
// The server stays the authority: when the two disagree, its message wins,
// because reserved names and the per-workspace cap are not knowable here.
const KEY_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/;
const MAX_KEY_LENGTH = 128;
const MAX_VALUE_BYTES = 8 * 1024;
const MASKED_VALUE = "••••••••";
/** Row id of the unsaved draft, which has no key to be tracked by yet. */
const DRAFT_ROW = " draft";

/**
 * The Chaoxing account the agent signs in with for features like requirement
 * import and log submission. It is two
 * workspace credentials behind one form: the pair is typed together, and the
 * generic list below hides both keys so the account reads as one setting
 * instead of two unrelated variables.
 */
const CHAOXING_USERNAME_KEY = "CHAOXING_USERNAME";
const CHAOXING_PASSWORD_KEY = "CHAOXING_PASSWORD";
const CHAOXING_KEYS = [CHAOXING_USERNAME_KEY, CHAOXING_PASSWORD_KEY];

function byteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

function without<T>(record: Record<string, T>, row: string): Record<string, T> {
  if (!(row in record)) return record;
  const next = { ...record };
  delete next[row];
  return next;
}

export function WorkspaceCredentialsTab() {
  const { t } = useT("settings");
  const workspace = useCurrentWorkspace();
  const wsId = workspace?.id ?? "";
  const currentMember = useCurrentMember(wsId);
  const canManage =
    !currentMember.isLoading &&
    (currentMember.role === "owner" || currentMember.role === "admin");

  const listQuery = useQuery({
    ...workspaceCredentialListOptions(wsId),
    // A member would only collect a 403; the notice below says why instead.
    enabled: canManage,
  });
  const upsert = useUpsertWorkspaceCredential(wsId);
  const remove = useDeleteWorkspaceCredential(wsId);
  const reveal = useRevealWorkspaceCredential(wsId);

  const allRows = useMemo(() => listQuery.data ?? [], [listQuery.data]);
  const existingKeys = useMemo(() => new Set(allRows.map((row) => row.key)), [allRows]);
  // The Chaoxing pair has its own form, so it never shows up as a generic row.
  const rows = useMemo(
    () => allRows.filter((row) => !CHAOXING_KEYS.includes(row.key)),
    [allRows],
  );

  const [adding, setAdding] = useState(false);
  const [draftKey, setDraftKey] = useState("");
  const [draftValue, setDraftValue] = useState("");
  const [draftError, setDraftError] = useState("");
  // Per-key editing state. A value is never prefilled: replacing a credential
  // means typing a new one, exactly like the agent env tab.
  const [editValues, setEditValues] = useState<Record<string, string>>({});
  const [editErrors, setEditErrors] = useState<Record<string, string>>({});
  const [revealed, setRevealed] = useState<Record<string, string>>({});
  const [revealing, setRevealing] = useState<Record<string, boolean>>({});
  const [pending, setPending] = useState<Record<string, boolean>>({});

  // The Chaoxing form writes both keys in one go. A blank field keeps what is
  // stored: values are never prefilled, so retyping one of them is the only
  // way to replace it.
  const [chaoxingUsername, setChaoxingUsername] = useState("");
  const [chaoxingPassword, setChaoxingPassword] = useState("");
  const [chaoxingError, setChaoxingError] = useState("");
  const [chaoxingPending, setChaoxingPending] = useState(false);
  // A stored pair reads as disabled and is replaced through one explicit edit,
  // so a saved account never looks like an empty form. The account is not a
  // secret: it is read once and stays visible. The password keeps its mask and
  // only the reveal control shows it.
  const [chaoxingReplacing, setChaoxingReplacing] = useState(false);
  const [chaoxingAccount, setChaoxingAccount] = useState<string | undefined>(
    undefined,
  );
  const [chaoxingPasswordPlain, setChaoxingPasswordPlain] = useState<
    string | undefined
  >(undefined);
  const [chaoxingPasswordRevealing, setChaoxingPasswordRevealing] = useState(false);
  // One reveal per stored account: a refused read stays masked instead of
  // retrying on every render.
  const accountRevealAttempted = useRef(false);
  const chaoxingUsernameId = useId();
  const chaoxingPasswordId = useId();

  // The tab can unmount while a write is in flight (a settings tab switch).
  // The toast is attached to the promise so the outcome still reaches the
  // user; local state is only touched while this component is still mounted.
  const mounted = useRef(true);
  useEffect(() => {
    // StrictMode runs the cleanup and then the effect again on mount, so the
    // flag has to be set here as well; otherwise it stays false forever and
    // every write below would leave its row spinning.
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const markPending = (row: string, value: boolean) => {
    if (!mounted.current) return;
    setPending((current) => {
      if (!!current[row] === value) return current;
      return value ? { ...current, [row]: true } : without(current, row);
    });
  };

  const runWrite = (
    row: string,
    promise: Promise<unknown>,
    okMessage: string,
    failMessage: string,
    onSaved?: () => void,
  ) => {
    markPending(row, true);
    void promise.then(
      () => {
        markPending(row, false);
        toast.success(okMessage);
        if (mounted.current) onSaved?.();
      },
      (error: unknown) => {
        markPending(row, false);
        toast.error(errorMessage(error, failMessage));
      },
    );
  };

  const validateKey = (key: string): string => {
    if (key === "") return t(($) => $.credentials.key_required);
    if (key.length > MAX_KEY_LENGTH) return t(($) => $.credentials.key_too_long);
    if (!KEY_PATTERN.test(key)) return t(($) => $.credentials.key_invalid);
    return "";
  };

  const validateValue = (value: string): string => {
    if (value === "") return t(($) => $.credentials.value_required);
    if (byteLength(value) > MAX_VALUE_BYTES) {
      return t(($) => $.credentials.value_too_long);
    }
    return "";
  };

  const openDraft = () => {
    setAdding(true);
    setDraftKey("");
    setDraftValue("");
    setDraftError("");
  };

  const cancelDraft = () => {
    if (pending[DRAFT_ROW]) return;
    setAdding(false);
    setDraftKey("");
    setDraftValue("");
    setDraftError("");
  };

  const submitDraft = () => {
    if (pending[DRAFT_ROW]) return;
    const key = draftKey.trim();
    const keyError = validateKey(key);
    if (keyError) {
      setDraftError(keyError);
      return;
    }
    if (existingKeys.has(key)) {
      setDraftError(t(($) => $.credentials.key_duplicate));
      return;
    }
    const valueError = validateValue(draftValue);
    if (valueError) {
      setDraftError(valueError);
      return;
    }
    setDraftError("");
    runWrite(
      DRAFT_ROW,
      upsert.mutateAsync({ key, value: draftValue }),
      t(($) => $.credentials.saved_toast),
      t(($) => $.credentials.save_failed_toast),
      () => {
        setAdding(false);
        setDraftKey("");
        setDraftValue("");
      },
    );
  };

  const startEdit = (row: string) => {
    if (pending[row]) return;
    setEditValues((current) => ({ ...current, [row]: "" }));
    setEditErrors((current) => without(current, row));
    // The plaintext on screen is the value being replaced; keep it out of
    // sight next to an empty replacement field.
    setRevealed((current) => without(current, row));
  };

  const cancelEdit = (row: string) => {
    if (pending[row]) return;
    setEditValues((current) => without(current, row));
    setEditErrors((current) => without(current, row));
  };

  const submitEdit = (row: string) => {
    if (pending[row]) return;
    const value = editValues[row] ?? "";
    const valueError = validateValue(value);
    if (valueError) {
      setEditErrors((current) => ({ ...current, [row]: valueError }));
      return;
    }
    setEditErrors((current) => without(current, row));
    runWrite(
      row,
      upsert.mutateAsync({ key: row, value }),
      t(($) => $.credentials.saved_toast),
      t(($) => $.credentials.save_failed_toast),
      () => {
        setEditValues((current) => without(current, row));
        setRevealed((current) => without(current, row));
      },
    );
  };

  const toggleReveal = (row: string) => {
    if (row in revealed) {
      setRevealed((current) => without(current, row));
      return;
    }
    if (revealing[row]) return;
    setRevealing((current) => ({ ...current, [row]: true }));
    void reveal.mutateAsync(row).then(
      (value) => {
        if (!mounted.current) return;
        setRevealing((current) => without(current, row));
        setRevealed((current) => ({ ...current, [row]: value.value }));
      },
      (error: unknown) => {
        if (mounted.current) setRevealing((current) => without(current, row));
        toast.error(
          errorMessage(error, t(($) => $.credentials.reveal_failed_toast)),
        );
      },
    );
  };

  const handleDelete = (row: string) => {
    runWrite(
      row,
      remove.mutateAsync(row),
      t(($) => $.credentials.removed_toast),
      t(($) => $.credentials.remove_failed_toast),
      () => {
        setEditValues((current) => without(current, row));
        setEditErrors((current) => without(current, row));
        setRevealed((current) => without(current, row));
      },
    );
  };

  const usernameStored = existingKeys.has(CHAOXING_USERNAME_KEY);
  const passwordStored = existingKeys.has(CHAOXING_PASSWORD_KEY);
  const anyChaoxingStored = usernameStored || passwordStored;
  // The pair is one setting: it reads as stored only when both keys are, and
  // replacing it always types the account and the password together.
  const chaoxingStored = usernameStored && passwordStored;
  const chaoxingEditing = !chaoxingStored || chaoxingReplacing;

  const startChaoxingEdit = () => {
    if (chaoxingPending) return;
    setChaoxingError("");
    setChaoxingReplacing(true);
    setChaoxingUsername("");
    setChaoxingPassword("");
    // The password plaintext on screen belongs to the value being replaced;
    // the account stays cached so cancelling shows it again.
    setChaoxingPasswordPlain(undefined);
  };

  const cancelChaoxingEdit = () => {
    if (chaoxingPending) return;
    setChaoxingError("");
    setChaoxingReplacing(false);
    setChaoxingUsername("");
    setChaoxingPassword("");
    setChaoxingPasswordPlain(undefined);
  };

  // The stored account is shown as it is, so it is read once when the stored
  // view appears. The reveal endpoint is the only source of a plaintext, and
  // the server audits that read.
  useEffect(() => {
    if (!usernameStored || chaoxingEditing || chaoxingAccount !== undefined) return;
    if (accountRevealAttempted.current) return;
    accountRevealAttempted.current = true;
    void reveal.mutateAsync(CHAOXING_USERNAME_KEY).then(
      (value) => {
        if (!mounted.current) return;
        setChaoxingAccount(value.value);
      },
      (error: unknown) => {
        if (!mounted.current) return;
        toast.error(
          errorMessage(error, t(($) => $.credentials.reveal_failed_toast)),
        );
      },
    );
  }, [usernameStored, chaoxingEditing, chaoxingAccount, reveal, t]);

  const toggleChaoxingPasswordReveal = () => {
    if (chaoxingPasswordPlain !== undefined) {
      setChaoxingPasswordPlain(undefined);
      return;
    }
    if (chaoxingPasswordRevealing) return;
    setChaoxingPasswordRevealing(true);
    void reveal.mutateAsync(CHAOXING_PASSWORD_KEY).then(
      (value) => {
        if (!mounted.current) return;
        setChaoxingPasswordRevealing(false);
        setChaoxingPasswordPlain(value.value);
      },
      (error: unknown) => {
        if (mounted.current) setChaoxingPasswordRevealing(false);
        toast.error(
          errorMessage(error, t(($) => $.credentials.reveal_failed_toast)),
        );
      },
    );
  };

  const submitChaoxing = () => {
    if (chaoxingPending) return;
    const username = chaoxingUsername.trim();
    const password = chaoxingPassword;
    const missing =
      (!username && !existingKeys.has(CHAOXING_USERNAME_KEY)) ||
      (!password && !existingKeys.has(CHAOXING_PASSWORD_KEY));
    if (missing) {
      setChaoxingError(t(($) => $.credentials.chaoxing.required));
      return;
    }
    setChaoxingError("");
    const writes: Promise<unknown>[] = [];
    if (username) {
      writes.push(upsert.mutateAsync({ key: CHAOXING_USERNAME_KEY, value: username }));
    }
    if (password) {
      writes.push(upsert.mutateAsync({ key: CHAOXING_PASSWORD_KEY, value: password }));
    }
    setChaoxingPending(true);
    void Promise.all(writes).then(
      () => {
        toast.success(t(($) => $.credentials.chaoxing.saved_toast));
        if (!mounted.current) return;
        setChaoxingPending(false);
        setChaoxingUsername("");
        setChaoxingPassword("");
        setChaoxingReplacing(false);
        setChaoxingPasswordPlain(undefined);
        // The server has the typed account, so it is what the stored view shows.
        if (username) setChaoxingAccount(username);
      },
      (error: unknown) => {
        toast.error(
          errorMessage(error, t(($) => $.credentials.chaoxing.save_failed_toast)),
        );
        if (!mounted.current) return;
        setChaoxingPending(false);
      },
    );
  };

  const clearChaoxing = () => {
    if (chaoxingPending) return;
    const writes = CHAOXING_KEYS.filter((key) => existingKeys.has(key)).map((key) =>
      remove.mutateAsync(key),
    );
    if (writes.length === 0) return;
    setChaoxingError("");
    setChaoxingPending(true);
    void Promise.all(writes).then(
      () => {
        toast.success(t(($) => $.credentials.chaoxing.removed_toast));
        if (!mounted.current) return;
        setChaoxingPending(false);
        setChaoxingUsername("");
        setChaoxingPassword("");
        setChaoxingReplacing(false);
        setChaoxingAccount(undefined);
        setChaoxingPasswordPlain(undefined);
      },
      (error: unknown) => {
        toast.error(
          errorMessage(error, t(($) => $.credentials.chaoxing.remove_failed_toast)),
        );
        if (!mounted.current) return;
        setChaoxingPending(false);
      },
    );
  };

  return (
    <SettingsTab
      title={t(($) => $.page.tabs.credentials)}
      description={t(($) => $.credentials.description)}
      scope="workspace"
    >
      {!canManage && !currentMember.isLoading ? (
        <SettingsReadOnlyNotice wsId={wsId} />
      ) : null}
      {canManage ? (
        <SettingsSection
          title={t(($) => $.credentials.chaoxing.title)}
          description={t(($) => $.credentials.chaoxing.description)}
          action={
            listQuery.isLoading ? undefined : (
              <Badge variant={chaoxingStored ? "secondary" : "outline"}>
                {chaoxingStored
                  ? t(($) => $.credentials.chaoxing.configured)
                  : t(($) => $.credentials.chaoxing.not_configured)}
              </Badge>
            )
          }
        >
          <SettingsCard>
            <div className="flex flex-wrap items-end gap-3 px-4 py-3.5">
              <div className="min-w-40 flex-1">
                <div className="mb-1.5 flex items-baseline gap-2">
                  <Label htmlFor={chaoxingUsernameId}>
                    {t(($) => $.credentials.chaoxing.username_label)}
                  </Label>
                </div>
                {chaoxingEditing ? (
                  <Input
                    id={chaoxingUsernameId}
                    value={chaoxingUsername}
                    onChange={(event) => {
                      setChaoxingUsername(event.target.value);
                      setChaoxingError("");
                    }}
                    autoComplete="off"
                    disabled={chaoxingPending}
                  />
                ) : (
                  <Input
                    id={chaoxingUsernameId}
                    disabled
                    value={chaoxingAccount ?? MASKED_VALUE}
                    className="font-mono text-caption"
                  />
                )}
              </div>
              <div className="min-w-40 flex-1">
                <div className="mb-1.5 flex items-baseline gap-2">
                  <Label htmlFor={chaoxingPasswordId}>
                    {t(($) => $.credentials.chaoxing.password_label)}
                  </Label>
                </div>
                {chaoxingEditing ? (
                  <Input
                    id={chaoxingPasswordId}
                    type="password"
                    value={chaoxingPassword}
                    onChange={(event) => {
                      setChaoxingPassword(event.target.value);
                      setChaoxingError("");
                    }}
                    autoComplete="new-password"
                    disabled={chaoxingPending}
                  />
                ) : (
                  <Input
                    id={chaoxingPasswordId}
                    disabled
                    value={chaoxingPasswordPlain ?? MASKED_VALUE}
                    className="font-mono text-caption"
                  />
                )}
              </div>
              <div className="flex shrink-0 items-center gap-1">
                {chaoxingEditing ? (
                  <>
                    <Button
                      size="sm"
                      disabled={chaoxingPending}
                      onClick={submitChaoxing}
                    >
                      {chaoxingPending ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                      ) : null}
                      {t(($) => $.credentials.chaoxing.save_action)}
                    </Button>
                    {chaoxingStored ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={chaoxingPending}
                        onClick={cancelChaoxingEdit}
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
                      disabled={chaoxingPending || chaoxingPasswordRevealing}
                      onClick={toggleChaoxingPasswordReveal}
                      label={
                        chaoxingPasswordPlain !== undefined
                          ? t(($) => $.credentials.hide_action)
                          : t(($) => $.credentials.show_action)
                      }
                    >
                      {chaoxingPasswordRevealing ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                      ) : chaoxingPasswordPlain !== undefined ? (
                        <EyeOff className="h-3.5 w-3.5" />
                      ) : (
                        <Eye className="h-3.5 w-3.5" />
                      )}
                    </IconButton>
                    <IconButton
                      variant="ghost"
                      size="icon-sm"
                      disabled={chaoxingPending}
                      onClick={startChaoxingEdit}
                      label={t(($) => $.credentials.edit_action)}
                    >
                      <Pencil className="h-3.5 w-3.5" />
                    </IconButton>
                    <IconButton
                      variant="ghost"
                      size="icon-sm"
                      disabled={chaoxingPending || !anyChaoxingStored}
                      onClick={clearChaoxing}
                      className="text-muted-foreground hover:text-destructive"
                      label={t(($) => $.credentials.chaoxing.clear_action)}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </IconButton>
                  </>
                )}
              </div>
            </div>
            {chaoxingError ? (
              <p className="px-4 pb-3.5 text-caption text-destructive">
                {chaoxingError}
              </p>
            ) : null}
          </SettingsCard>
        </SettingsSection>
      ) : null}
      {canManage ? (
        <SettingsSection
          title={t(($) => $.credentials.section_title)}
          description={t(($) => $.credentials.section_description)}
          action={
            <Button size="sm" disabled={adding} onClick={openDraft}>
              <Plus className="h-4 w-4" />
              {t(($) => $.credentials.add_action)}
            </Button>
          }
        >
          <SettingsCard>
            {listQuery.isLoading ? (
              <div className="flex items-center justify-center py-8 text-muted-foreground">
                <Loader2 className="h-4 w-4 animate-spin" />
              </div>
            ) : listQuery.isError ? (
              <p className="px-4 py-6 text-caption text-destructive">
                {t(($) => $.credentials.load_failed)}
              </p>
            ) : rows.length === 0 && !adding ? (
              <div className="px-4 py-8 text-center">
                <KeyRound className="mx-auto h-5 w-5 text-muted-foreground" />
                <p className="mt-3 text-body font-medium">
                  {t(($) => $.credentials.empty_title)}
                </p>
                <p className="mt-1 text-caption text-muted-foreground">
                  {t(($) => $.credentials.empty_description)}
                </p>
              </div>
            ) : (
              <ul className="divide-y divide-surface-border">
                {rows.map((row) => {
                  const editing = row.key in editValues;
                  const plaintext = revealed[row.key];
                  const busy = !!pending[row.key];
                  const showing = revealing[row.key] === true;
                  return (
                    <li key={row.key} className="px-4 py-3.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="min-w-0 basis-full break-all font-mono text-caption sm:basis-64 sm:shrink-0">
                          {row.key}
                        </span>
                        <div className="flex min-w-0 flex-1 items-center gap-2">
                          {editing ? (
                            <Input
                              type="password"
                              value={editValues[row.key] ?? ""}
                              onChange={(event) => {
                                const next = event.target.value;
                                setEditValues((current) => ({
                                  ...current,
                                  [row.key]: next,
                                }));
                              }}
                              placeholder={t(($) => $.credentials.value_placeholder)}
                              aria-label={t(($) => $.credentials.value_label)}
                              disabled={busy}
                              className="font-mono text-caption"
                            />
                          ) : plaintext !== undefined ? (
                            <Input
                              readOnly
                              value={plaintext}
                              aria-label={t(($) => $.credentials.value_label)}
                              className="font-mono text-caption"
                            />
                          ) : (
                            <div className="flex h-8 min-w-0 flex-1 items-center rounded-input border border-input bg-muted/40 px-2.5 font-mono text-caption text-muted-foreground">
                              {row.has_value
                                ? MASKED_VALUE
                                : t(($) => $.credentials.no_value)}
                            </div>
                          )}
                        </div>
                        <div className="flex shrink-0 items-center gap-1">
                          {editing ? (
                            <>
                              <Button
                                size="sm"
                                disabled={busy}
                                onClick={() => submitEdit(row.key)}
                              >
                                {busy ? (
                                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                ) : null}
                                {t(($) => $.credentials.save_action)}
                              </Button>
                              <Button
                                size="sm"
                                variant="ghost"
                                disabled={busy}
                                onClick={() => cancelEdit(row.key)}
                              >
                                {t(($) => $.credentials.cancel_action)}
                              </Button>
                            </>
                          ) : (
                            <>
                              <IconButton
                                variant="ghost"
                                size="icon-sm"
                                disabled={busy || showing || !row.has_value}
                                onClick={() => toggleReveal(row.key)}
                                label={
                                  plaintext !== undefined
                                    ? t(($) => $.credentials.hide_action)
                                    : t(($) => $.credentials.show_action)
                                }
                              >
                                {showing ? (
                                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                ) : plaintext !== undefined ? (
                                  <EyeOff className="h-3.5 w-3.5" />
                                ) : (
                                  <Eye className="h-3.5 w-3.5" />
                                )}
                              </IconButton>
                              <IconButton
                                variant="ghost"
                                size="icon-sm"
                                disabled={busy}
                                onClick={() => startEdit(row.key)}
                                label={t(($) => $.credentials.edit_action)}
                              >
                                <Pencil className="h-3.5 w-3.5" />
                              </IconButton>
                              <IconButton
                                variant="ghost"
                                size="icon-sm"
                                disabled={busy}
                                onClick={() => handleDelete(row.key)}
                                className="text-muted-foreground hover:text-destructive"
                                label={t(($) => $.credentials.remove_action)}
                              >
                                {busy ? (
                                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                ) : (
                                  <Trash2 className="h-3.5 w-3.5" />
                                )}
                              </IconButton>
                            </>
                          )}
                        </div>
                      </div>
                      {editErrors[row.key] ? (
                        <p className="mt-1 text-caption text-destructive">
                          {editErrors[row.key]}
                        </p>
                      ) : null}
                    </li>
                  );
                })}
                {adding ? (
                  <li className="px-4 py-3.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <Input
                        value={draftKey}
                        onChange={(event) => {
                          setDraftKey(event.target.value);
                          setDraftError("");
                        }}
                        placeholder={t(($) => $.credentials.key_placeholder)}
                        aria-label={t(($) => $.credentials.key_label)}
                        disabled={!!pending[DRAFT_ROW]}
                        className="basis-full font-mono text-caption sm:basis-64 sm:shrink-0"
                      />
                      <Input
                        type="password"
                        value={draftValue}
                        onChange={(event) => {
                          setDraftValue(event.target.value);
                          setDraftError("");
                        }}
                        placeholder={t(($) => $.credentials.value_placeholder)}
                        aria-label={t(($) => $.credentials.value_label)}
                        disabled={!!pending[DRAFT_ROW]}
                        className="min-w-0 flex-1 font-mono text-caption"
                      />
                      <div className="flex shrink-0 items-center gap-1">
                        <Button
                          size="sm"
                          disabled={!!pending[DRAFT_ROW]}
                          onClick={submitDraft}
                        >
                          {pending[DRAFT_ROW] ? (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" />
                          ) : null}
                          {t(($) => $.credentials.save_action)}
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={!!pending[DRAFT_ROW]}
                          onClick={cancelDraft}
                        >
                          {t(($) => $.credentials.cancel_action)}
                        </Button>
                      </div>
                    </div>
                    {draftError ? (
                      <p className="mt-1 text-caption text-destructive">{draftError}</p>
                    ) : null}
                  </li>
                ) : null}
              </ul>
            )}
          </SettingsCard>
          <p className="text-caption text-muted-foreground">
            {t(($) => $.credentials.reserved_note)}
          </p>
        </SettingsSection>
      ) : null}
    </SettingsTab>
  );
}
