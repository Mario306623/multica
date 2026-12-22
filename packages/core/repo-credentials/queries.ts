import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";

export const workspaceRepoCredentialKeys = {
  all: (wsId: string) => ["workspaces", wsId, "repo-credentials"] as const,
  list: (wsId: string) => [...workspaceRepoCredentialKeys.all(wsId), "list"] as const,
};

/**
 * The repositories that have a stored credential, and whether each has a value.
 * Values are never part of this payload — the UI asks the reveal endpoint for
 * one plaintext at a time, which the server audits.
 *
 * The payload also lists a repository the workspace no longer keeps in its
 * repository list, so an admin can still see and delete its credential.
 */
export function workspaceRepoCredentialListOptions(wsId: string) {
  return queryOptions({
    queryKey: workspaceRepoCredentialKeys.list(wsId),
    queryFn: () => api.listWorkspaceRepoCredentials(wsId),
    enabled: wsId !== "",
  });
}

/**
 * Stores or rotates one repository's token. The list is invalidated rather than
 * patched optimistically: the server decides what the row looks like, and a
 * stored value must never be shown as saved before the server has it.
 */
export function useUpsertWorkspaceRepoCredential(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ repoURL, value }: { repoURL: string; value: string }) =>
      api.upsertWorkspaceRepoCredential(wsId, repoURL, value),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: workspaceRepoCredentialKeys.all(wsId) });
    },
  });
}

/**
 * Removes one repository's token. No optimistic removal: the row disappears
 * only once the server has deleted it and written its audit row.
 */
export function useDeleteWorkspaceRepoCredential(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (repoURL: string) => api.deleteWorkspaceRepoCredential(wsId, repoURL),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: workspaceRepoCredentialKeys.all(wsId) });
    },
  });
}

/**
 * Reads one repository token's plaintext. Nothing is cached: the value lives in
 * the component that asked for it and disappears with it.
 */
export function useRevealWorkspaceRepoCredential(wsId: string) {
  return useMutation({
    mutationFn: (repoURL: string) => api.revealWorkspaceRepoCredential(wsId, repoURL),
  });
}
