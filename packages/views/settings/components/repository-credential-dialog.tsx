"use client";

import { useEffect, useId, useRef, useState } from "react";
import { Eye, EyeOff, Loader2, Pencil, Trash2 } from "@multica/ui/icons";
import { Badge } from "@multica/ui/components/ui/badge";
import { Button } from "@multica/ui/components/ui/button";
import { IconButton } from "@multica/ui/components/common/icon-button";
import { Input } from "@multica/ui/components/ui/input";
import { Label } from "@multica/ui/components/ui/label";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@multica/ui/components/ui/dialog";
import { toast } from "sonner";
import {
  useDeleteWorkspaceRepoCredential,
  useRevealWorkspaceRepoCredential,
  useUpsertWorkspaceRepoCredential,
} from "@multica/core/repo-credentials/queries";
import { useT } from "../../i18n";

// Mirrors the server's limit so an obvious mistake costs no round trip. The
// server stays the authority.
const MAX_VALUE_BYTES = 8 * 1024;
const MASKED_VALUE = "••••••••";

function byteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

/**
 * One repository's git token: the credential git authenticates that repository's
 * clone, fetch and push with.
 *
 * A value is never prefilled. A plaintext reaches the browser only through the
 * reveal endpoint, one repository at a time, and only after the server has
 * written an audit row — so nothing here fetches on mount.
 *
 * `repoURL` is null while the dialog is closed, and the content stays mounted
 * through the exit animation: nothing below may read a null URL as "no data",
 * so the repository the dialog was opened for keeps describing the fields while
 * it fades out.
 */
export function RepositoryCredentialDialog({
  wsId,
  repoURL,
  stored,
  onClose,
}: {
  wsId: string;
  repoURL: string | null;
  stored: boolean;
  onClose: () => void;
}) {
  const { t } = useT("settings");
  const upsert = useUpsertWorkspaceRepoCredential(wsId);
  const remove = useDeleteWorkspaceRepoCredential(wsId);
  const reveal = useRevealWorkspaceRepoCredential(wsId);
  const valueId = useId();

  const [editing, setEditing] = useState(!stored);
  const [typed, setTyped] = useState("");
  const [error, setError] = useState("");
  const [plaintext, setPlaintext] = useState<string | undefined>(undefined);
  const [revealing, setRevealing] = useState(false);
  const [pending, setPending] = useState(false);

  // Opening the dialog for another repository starts from a clean form, so a
  // token typed for one repository never survives into the next.
  useEffect(() => {
    setEditing(!stored);
    setTyped("");
    setError("");
    setPlaintext(undefined);
    setRevealing(false);
    setPending(false);
    // `stored` is read for the repository the dialog just opened for; a later
    // refetch must not wipe what the admin is typing.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [repoURL]);

  // The dialog can unmount while a write is in flight (a settings tab switch).
  // The toast is attached to the request promise so the outcome still reaches
  // the user; local state is only touched while this component is mounted.
  const mounted = useRef(true);
  useEffect(() => {
    // StrictMode runs the cleanup and then the effect again on mount, so the
    // flag has to be set here as well.
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const save = () => {
    if (!repoURL || pending) return;
    if (typed === "") {
      setError(t(($) => $.repositories.credential.value_required));
      return;
    }
    if (byteLength(typed) > MAX_VALUE_BYTES) {
      setError(t(($) => $.repositories.credential.value_too_long));
      return;
    }
    setError("");
    setPending(true);
    void upsert.mutateAsync({ repoURL, value: typed }).then(
      () => {
        toast.success(t(($) => $.repositories.credential.saved_toast));
        if (!mounted.current) return;
        setPending(false);
        setTyped("");
        setPlaintext(undefined);
        onClose();
      },
      (writeError: unknown) => {
        if (mounted.current) setPending(false);
        toast.error(
          errorMessage(
            writeError,
            t(($) => $.repositories.credential.save_failed_toast),
          ),
        );
      },
    );
  };

  const destroy = () => {
    if (!repoURL || pending) return;
    setPending(true);
    void remove.mutateAsync(repoURL).then(
      () => {
        toast.success(t(($) => $.repositories.credential.removed_toast));
        if (!mounted.current) return;
        setPending(false);
        setPlaintext(undefined);
        onClose();
      },
      (deleteError: unknown) => {
        if (mounted.current) setPending(false);
        toast.error(
          errorMessage(
            deleteError,
            t(($) => $.repositories.credential.remove_failed_toast),
          ),
        );
      },
    );
  };

  const toggleReveal = () => {
    if (!repoURL) return;
    if (plaintext !== undefined) {
      setPlaintext(undefined);
      return;
    }
    if (revealing) return;
    setRevealing(true);
    void reveal.mutateAsync(repoURL).then(
      (value) => {
        if (!mounted.current) return;
        setRevealing(false);
        setPlaintext(value.value);
      },
      (revealError: unknown) => {
        if (mounted.current) setRevealing(false);
        toast.error(
          errorMessage(
            revealError,
            t(($) => $.repositories.credential.reveal_failed_toast),
          ),
        );
      },
    );
  };

  const startEdit = () => {
    if (pending) return;
    setEditing(true);
    setTyped("");
    setError("");
    // The plaintext on screen is the value being replaced; keep it out of sight
    // next to an empty replacement field.
    setPlaintext(undefined);
  };

  const cancelEdit = () => {
    if (pending) return;
    setEditing(!stored);
    setTyped("");
    setError("");
  };

  return (
    <Dialog
      open={repoURL !== null}
      onOpenChange={(open) => {
        if (!open && !pending) onClose();
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {t(($) => $.repositories.credential.title)}
          </DialogTitle>
          <DialogDescription>
            {t(($) => $.repositories.credential.description)}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            save();
          }}
        >
          <div className="space-y-1.5">
            <div className="flex items-center gap-2">
              <p className="min-w-0 flex-1 truncate font-mono text-caption text-muted-foreground">
                {repoURL}
              </p>
              <Badge variant={stored ? "secondary" : "outline"}>
                {stored
                  ? t(($) => $.repositories.credential.stored)
                  : t(($) => $.repositories.credential.not_stored)}
              </Badge>
            </div>
            {editing ? (
              <>
                <Label htmlFor={valueId}>
                  {t(($) => $.repositories.credential.value_label)}
                </Label>
                <Input
                  id={valueId}
                  type="password"
                  value={typed}
                  onChange={(event) => {
                    setTyped(event.target.value);
                    setError("");
                  }}
                  autoComplete="new-password"
                  placeholder={t(($) => $.repositories.credential.value_placeholder)}
                  disabled={pending}
                  className="font-mono text-caption"
                />
              </>
            ) : plaintext !== undefined ? (
              <>
                <Label htmlFor={valueId}>
                  {t(($) => $.repositories.credential.value_label)}
                </Label>
                <Input
                  id={valueId}
                  readOnly
                  value={plaintext}
                  className="font-mono text-caption"
                />
              </>
            ) : (
              <div className="flex h-8 min-w-0 items-center rounded-input border border-input bg-muted/40 px-2.5 font-mono text-caption text-muted-foreground">
                {MASKED_VALUE}
              </div>
            )}
            {error ? (
              <p className="text-caption text-destructive">{error}</p>
            ) : null}
          </div>
          {editing ? null : (
            <div className="flex items-center gap-1">
              <IconButton
                variant="ghost"
                size="icon-sm"
                disabled={pending || revealing}
                onClick={toggleReveal}
                label={
                  plaintext !== undefined
                    ? t(($) => $.repositories.credential.hide_action)
                    : t(($) => $.repositories.credential.show_action)
                }
              >
                {revealing ? (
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
                disabled={pending}
                onClick={startEdit}
                label={t(($) => $.repositories.credential.replace_action)}
              >
                <Pencil className="h-3.5 w-3.5" />
              </IconButton>
              <IconButton
                variant="ghost"
                size="icon-sm"
                disabled={pending}
                onClick={destroy}
                className="text-muted-foreground hover:text-destructive"
                label={t(($) => $.repositories.credential.delete_action)}
              >
                {pending ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <Trash2 className="h-3.5 w-3.5" />
                )}
              </IconButton>
            </div>
          )}
          <DialogFooter>
            {editing ? (
              <>
                <Button
                  type="button"
                  variant="outline"
                  onClick={stored ? cancelEdit : onClose}
                  disabled={pending}
                >
                  {stored
                    ? t(($) => $.repositories.credential.cancel_action)
                    : t(($) => $.repositories.credential.close_action)}
                </Button>
                <Button
                  type="submit"
                  disabled={pending || typed === ""}
                  aria-busy={pending || undefined}
                >
                  {pending ? (
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  ) : null}
                  {t(($) => $.repositories.credential.save_action)}
                </Button>
              </>
            ) : (
              <Button
                type="button"
                variant="outline"
                onClick={onClose}
                disabled={pending}
              >
                {t(($) => $.repositories.credential.close_action)}
              </Button>
            )}
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
