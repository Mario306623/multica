"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import { Loader2, Pencil, Plus, Server, Trash2 } from "@multica/ui/icons";
import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import { Button } from "@multica/ui/components/ui/button";
import { IconButton } from "@multica/ui/components/common/icon-button";
import { Input } from "@multica/ui/components/ui/input";
import { Label } from "@multica/ui/components/ui/label";
import { useCurrentWorkspace } from "@multica/core/paths";
import { useCurrentMember } from "@multica/core/permissions";
import type { JenkinsConnectionInput } from "@multica/core/api/schemas";
import {
  jenkinsConnectionListOptions,
  useCreateJenkinsConnection,
  useDeleteJenkinsConnection,
  useUpdateJenkinsConnection,
} from "@multica/core/jenkins/queries";
import { useT } from "../../i18n";
import {
  SettingsCard,
  SettingsReadOnlyNotice,
  SettingsSection,
  SettingsTab,
} from "./settings-layout";

/**
 * The workspace's Jenkins connections: the instances an admin stores once, so a
 * project page only picks one and names the job to build.
 *
 * The API token is write-only. An edit that leaves it blank keeps the stored
 * one, because nothing here can read it back.
 */

// Mirror the server's limits so an obvious mistake costs no round trip; the
// server stays the authority on everything else.
const MAX_NAME_LENGTH = 120;
const MAX_URL_LENGTH = 512;
const MAX_USERNAME_LENGTH = 128;
const MAX_TOKEN_BYTES = 8 * 1024;

const EMPTY_INPUT: JenkinsConnectionInput = {
  name: "",
  url: "",
  username: "",
  token: "",
};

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

export function JenkinsConnectionsTab() {
  const { t } = useT("settings");
  const workspace = useCurrentWorkspace();
  const wsId = workspace?.id ?? "";
  const currentMember = useCurrentMember(wsId);
  const canManage =
    !currentMember.isLoading &&
    (currentMember.role === "owner" || currentMember.role === "admin");

  const listQuery = useQuery({
    ...jenkinsConnectionListOptions(wsId),
    // A member would only collect a 403; the notice below says why instead.
    enabled: canManage,
  });
  const create = useCreateJenkinsConnection(wsId);
  const update = useUpdateJenkinsConnection(wsId);
  const remove = useDeleteJenkinsConnection(wsId);

  const rows = useMemo(() => listQuery.data ?? [], [listQuery.data]);
  const idPrefix = useId();

  const [adding, setAdding] = useState(false);
  const [draft, setDraft] = useState<JenkinsConnectionInput>(EMPTY_INPUT);
  const [draftError, setDraftError] = useState("");
  // One input per connection being edited. The token is never prefilled:
  // replacing it means typing a new one.
  const [edits, setEdits] = useState<Record<string, JenkinsConnectionInput>>({});
  const [editErrors, setEditErrors] = useState<Record<string, string>>({});
  const [confirming, setConfirming] = useState<string | null>(null);
  const [pending, setPending] = useState<Record<string, boolean>>({});

  // The tab can unmount while a write is in flight (a settings tab switch).
  // The toast is attached to the promise so the outcome still reaches the
  // user; local state is only touched while this component is still mounted.
  const mounted = useRef(true);
  useEffect(() => {
    // StrictMode runs the cleanup and then the effect again on mount, so the
    // flag has to be set here as well.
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

  const validate = (input: JenkinsConnectionInput, requireToken: boolean): string => {
    if (input.name.trim() === "") return t(($) => $.jenkins.name_required);
    if (input.name.length > MAX_NAME_LENGTH) return t(($) => $.jenkins.name_too_long);
    const url = input.url.trim();
    if (url === "") return t(($) => $.jenkins.url_required);
    if (url.length > MAX_URL_LENGTH) return t(($) => $.jenkins.url_too_long);
    let parsed: URL;
    try {
      parsed = new URL(url);
    } catch {
      return t(($) => $.jenkins.url_invalid);
    }
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return t(($) => $.jenkins.url_invalid);
    }
    if (input.username.trim() === "") return t(($) => $.jenkins.username_required);
    if (input.username.length > MAX_USERNAME_LENGTH) {
      return t(($) => $.jenkins.username_too_long);
    }
    if (requireToken && input.token.trim() === "") return t(($) => $.jenkins.token_required);
    if (byteLength(input.token) > MAX_TOKEN_BYTES) return t(($) => $.jenkins.token_too_long);
    return "";
  };

  const openDraft = () => {
    setAdding(true);
    setDraft(EMPTY_INPUT);
    setDraftError("");
  };

  const cancelDraft = () => {
    if (pending.draft) return;
    setAdding(false);
    setDraft(EMPTY_INPUT);
    setDraftError("");
  };

  const submitDraft = () => {
    if (pending.draft) return;
    const input = {
      name: draft.name.trim(),
      url: draft.url.trim(),
      username: draft.username.trim(),
      token: draft.token.trim(),
    };
    const invalid = validate(input, true);
    if (invalid) {
      setDraftError(invalid);
      return;
    }
    setDraftError("");
    runWrite(
      "draft",
      create.mutateAsync(input),
      t(($) => $.jenkins.created_toast),
      t(($) => $.jenkins.save_failed_toast),
      () => {
        setAdding(false);
        setDraft(EMPTY_INPUT);
      },
    );
  };

  const startEdit = (id: string, row: JenkinsConnectionInput) => {
    if (pending[id]) return;
    setConfirming(null);
    setEdits((current) => ({ ...current, [id]: { ...row, token: "" } }));
    setEditErrors((current) => without(current, id));
  };

  const cancelEdit = (id: string) => {
    if (pending[id]) return;
    setEdits((current) => without(current, id));
    setEditErrors((current) => without(current, id));
  };

  const submitEdit = (id: string) => {
    if (pending[id]) return;
    const current = edits[id];
    if (!current) return;
    const input = {
      name: current.name.trim(),
      url: current.url.trim(),
      username: current.username.trim(),
      token: current.token.trim(),
    };
    const invalid = validate(input, false);
    if (invalid) {
      setEditErrors((errors) => ({ ...errors, [id]: invalid }));
      return;
    }
    setEditErrors((errors) => without(errors, id));
    runWrite(
      id,
      update.mutateAsync({ connectionId: id, input }),
      t(($) => $.jenkins.saved_toast),
      t(($) => $.jenkins.save_failed_toast),
      () => {
        setEdits((drafts) => without(drafts, id));
      },
    );
  };

  const submitDelete = (id: string) => {
    if (pending[id]) return;
    runWrite(
      id,
      remove.mutateAsync(id),
      t(($) => $.jenkins.removed_toast),
      t(($) => $.jenkins.remove_failed_toast),
      () => setConfirming(null),
    );
  };

  const inputFields = (
    input: JenkinsConnectionInput,
    onChange: (next: JenkinsConnectionInput) => void,
    idBase: string,
    editing: boolean,
    disabled: boolean,
  ) => (
    <div className="grid gap-3 sm:grid-cols-2">
      <div className="min-w-0">
        <Label htmlFor={`${idBase}-name`}>{t(($) => $.jenkins.name_label)}</Label>
        <Input
          id={`${idBase}-name`}
          value={input.name}
          onChange={(event) => onChange({ ...input, name: event.target.value })}
          placeholder={t(($) => $.jenkins.name_placeholder)}
          autoComplete="off"
          disabled={disabled}
          className="mt-1.5"
        />
      </div>
      <div className="min-w-0">
        <Label htmlFor={`${idBase}-url`}>{t(($) => $.jenkins.url_label)}</Label>
        <Input
          id={`${idBase}-url`}
          value={input.url}
          onChange={(event) => onChange({ ...input, url: event.target.value })}
          placeholder={t(($) => $.jenkins.url_placeholder)}
          autoComplete="off"
          disabled={disabled}
          className="mt-1.5"
        />
      </div>
      <div className="min-w-0">
        <Label htmlFor={`${idBase}-username`}>{t(($) => $.jenkins.username_label)}</Label>
        <Input
          id={`${idBase}-username`}
          value={input.username}
          onChange={(event) => onChange({ ...input, username: event.target.value })}
          autoComplete="off"
          disabled={disabled}
          className="mt-1.5"
        />
      </div>
      <div className="min-w-0">
        <Label htmlFor={`${idBase}-token`}>{t(($) => $.jenkins.token_label)}</Label>
        <Input
          id={`${idBase}-token`}
          type="password"
          value={input.token}
          onChange={(event) => onChange({ ...input, token: event.target.value })}
          placeholder={
            editing
              ? t(($) => $.jenkins.token_keep_placeholder)
              : t(($) => $.jenkins.token_placeholder)
          }
          autoComplete="off"
          disabled={disabled}
          className="mt-1.5"
        />
      </div>
    </div>
  );

  return (
    <SettingsTab
      title={t(($) => $.page.tabs.jenkins)}
      description={t(($) => $.jenkins.description)}
      scope="workspace"
    >
      {!canManage && !currentMember.isLoading ? (
        <SettingsReadOnlyNotice wsId={wsId} />
      ) : null}
      {canManage ? (
        <SettingsSection
          title={t(($) => $.jenkins.section_title)}
          description={t(($) => $.jenkins.section_description)}
          action={
            <Button size="sm" disabled={adding} onClick={openDraft}>
              <Plus className="h-4 w-4" />
              {t(($) => $.jenkins.add_action)}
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
                {t(($) => $.jenkins.load_failed)}
              </p>
            ) : rows.length === 0 && !adding ? (
              <div className="px-4 py-8 text-center">
                <Server className="mx-auto h-5 w-5 text-muted-foreground" />
                <p className="mt-3 text-body font-medium">
                  {t(($) => $.jenkins.empty_title)}
                </p>
                <p className="mt-1 text-caption text-muted-foreground">
                  {t(($) => $.jenkins.empty_description)}
                </p>
              </div>
            ) : (
              <ul className="divide-y divide-surface-border">
                {rows.map((row) => {
                  const editing = edits[row.id];
                  const busy = !!pending[row.id];
                  return (
                    <li key={row.id} className="px-4 py-3.5">
                      {editing ? (
                        <>
                          {inputFields(
                            editing,
                            (next) => {
                              setEdits((current) => ({ ...current, [row.id]: next }));
                              setEditErrors((errors) => without(errors, row.id));
                            },
                            `${idPrefix}-${row.id}`,
                            true,
                            busy,
                          )}
                          <div className="mt-3 flex items-center justify-end gap-1">
                            <Button size="sm" disabled={busy} onClick={() => submitEdit(row.id)}>
                              {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}
                              {t(($) => $.jenkins.save_action)}
                            </Button>
                            <Button
                              size="sm"
                              variant="ghost"
                              disabled={busy}
                              onClick={() => cancelEdit(row.id)}
                            >
                              {t(($) => $.jenkins.cancel_action)}
                            </Button>
                          </div>
                          {editErrors[row.id] ? (
                            <p className="mt-1 text-caption text-destructive">
                              {editErrors[row.id]}
                            </p>
                          ) : null}
                        </>
                      ) : confirming === row.id ? (
                        <div className="flex flex-wrap items-center gap-2">
                          <p className="min-w-0 flex-1 text-body">
                            {t(($) => $.jenkins.remove_confirm)}
                          </p>
                          <div className="flex shrink-0 items-center gap-1">
                            <Button
                              size="sm"
                              variant="destructive"
                              disabled={busy}
                              onClick={() => submitDelete(row.id)}
                            >
                              {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}
                              {t(($) => $.jenkins.confirm_delete_action)}
                            </Button>
                            <Button
                              size="sm"
                              variant="ghost"
                              disabled={busy}
                              onClick={() => setConfirming(null)}
                            >
                              {t(($) => $.jenkins.cancel_action)}
                            </Button>
                          </div>
                        </div>
                      ) : (
                        <div className="flex flex-wrap items-center gap-2">
                          <div className="min-w-0 flex-1">
                            <p className="truncate text-body font-medium">{row.name}</p>
                            <p className="truncate text-caption text-muted-foreground">
                              {row.url} · {row.username}
                            </p>
                          </div>
                          <span className="shrink-0 text-caption text-muted-foreground">
                            {t(($) => $.jenkins.bound_projects, { count: row.projects })}
                          </span>
                          <div className="flex shrink-0 items-center gap-1">
                            <IconButton
                              variant="ghost"
                              size="icon-sm"
                              disabled={busy}
                              onClick={() =>
                                startEdit(row.id, {
                                  name: row.name,
                                  url: row.url,
                                  username: row.username,
                                  token: "",
                                })
                              }
                              label={t(($) => $.jenkins.edit_action)}
                            >
                              <Pencil className="h-3.5 w-3.5" />
                            </IconButton>
                            <IconButton
                              variant="ghost"
                              size="icon-sm"
                              disabled={busy}
                              onClick={() => setConfirming(row.id)}
                              className="text-muted-foreground hover:text-destructive"
                              label={t(($) => $.jenkins.remove_action)}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </IconButton>
                          </div>
                        </div>
                      )}
                    </li>
                  );
                })}
                {adding ? (
                  <li className="px-4 py-3.5">
                    {inputFields(
                      draft,
                      (next) => {
                        setDraft(next);
                        setDraftError("");
                      },
                      `${idPrefix}-draft`,
                      false,
                      !!pending.draft,
                    )}
                    <div className="mt-3 flex items-center justify-end gap-1">
                      <Button size="sm" disabled={!!pending.draft} onClick={submitDraft}>
                        {pending.draft ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : null}
                        {t(($) => $.jenkins.save_action)}
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={!!pending.draft}
                        onClick={cancelDraft}
                      >
                        {t(($) => $.jenkins.cancel_action)}
                      </Button>
                    </div>
                    {draftError ? (
                      <p className="mt-1 text-caption text-destructive">{draftError}</p>
                    ) : null}
                  </li>
                ) : null}
              </ul>
            )}
          </SettingsCard>
        </SettingsSection>
      ) : null}
    </SettingsTab>
  );
}
