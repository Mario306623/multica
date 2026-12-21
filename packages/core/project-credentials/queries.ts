import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";

export const projectCredentialKeys = {
  all: (projectId: string) => ["projects", projectId, "credentials"] as const,
  list: (projectId: string) =>
    [...projectCredentialKeys.all(projectId), "list"] as const,
};

/**
 * The project's stored credential keys. The payload carries a value only for
 * the keys the server reports in the clear; every other key is written,
 * rotated or removed, never read back.
 */
export function projectCredentialListOptions(projectId: string) {
  return queryOptions({
    queryKey: projectCredentialKeys.list(projectId),
    queryFn: () => api.listProjectCredentials(projectId),
    enabled: projectId !== "",
  });
}

/**
 * Stores or rotates one credential. The list is invalidated rather than patched
 * optimistically: the server decides whether the key is new, whether the
 * project is at its limit, and what `updated_at` becomes.
 */
export function useUpsertProjectCredential(projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, value }: { key: string; value: string }) =>
      api.upsertProjectCredential(projectId, key, value),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: projectCredentialKeys.all(projectId) });
    },
  });
}

/**
 * Removes one credential. No optimistic removal: a key disappears only once the
 * server has deleted it and written its audit row.
 */
export function useDeleteProjectCredential(projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (key: string) => api.deleteProjectCredential(projectId, key),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: projectCredentialKeys.all(projectId) });
    },
  });
}
