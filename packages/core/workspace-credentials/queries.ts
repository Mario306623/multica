import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";

export const workspaceCredentialKeys = {
  all: (wsId: string) => ["workspaces", wsId, "credentials"] as const,
  list: (wsId: string) => [...workspaceCredentialKeys.all(wsId), "list"] as const,
};

/**
 * The workspace's stored credential keys. Values are never part of this
 * payload — the UI asks the reveal endpoint for one plaintext at a time, which
 * the server audits.
 */
export function workspaceCredentialListOptions(wsId: string) {
  return queryOptions({
    queryKey: workspaceCredentialKeys.list(wsId),
    queryFn: () => api.listWorkspaceCredentials(wsId),
    enabled: wsId !== "",
  });
}

/**
 * Stores or rotates one credential. The list is invalidated rather than patched
 * optimistically: the server decides whether the key is new, whether the
 * workspace is at its limit, and what `updated_at` becomes.
 */
export function useUpsertWorkspaceCredential(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, value }: { key: string; value: string }) =>
      api.upsertWorkspaceCredential(wsId, key, value),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: workspaceCredentialKeys.all(wsId) });
    },
  });
}

/**
 * Removes one credential. No optimistic removal: a row disappears only once the
 * server has deleted it and written its audit row.
 */
export function useDeleteWorkspaceCredential(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (key: string) => api.deleteWorkspaceCredential(wsId, key),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: workspaceCredentialKeys.all(wsId) });
    },
  });
}

/**
 * Reads one credential's plaintext. Nothing is cached: the value lives in the
 * component that asked for it and disappears with it.
 */
export function useRevealWorkspaceCredential(wsId: string) {
  return useMutation({
    mutationFn: (key: string) => api.revealWorkspaceCredential(wsId, key),
  });
}
