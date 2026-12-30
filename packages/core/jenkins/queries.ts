import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import type { JenkinsConnectionInput, ProjectJenkinsBuildParam } from "../api/schemas";

export const jenkinsConnectionKeys = {
  all: (wsId: string) => ["workspaces", wsId, "jenkins-connections"] as const,
  list: (wsId: string) => [...jenkinsConnectionKeys.all(wsId), "list"] as const,
  jobs: (wsId: string, connectionId: string) =>
    [...jenkinsConnectionKeys.all(wsId), connectionId, "jobs"] as const,
};

export const projectJenkinsKeys = {
  all: (projectId: string) => ["projects", projectId, "jenkins"] as const,
  binding: (projectId: string) => [...projectJenkinsKeys.all(projectId), "binding"] as const,
};

/**
 * The workspace's Jenkins connections. The payload never carries the API token —
 * `has_token` only says whether one is stored — so listing is not a reveal.
 */
export function jenkinsConnectionListOptions(wsId: string) {
  return queryOptions({
    queryKey: jenkinsConnectionKeys.list(wsId),
    queryFn: () => api.listJenkinsConnections(wsId),
    enabled: wsId !== "",
  });
}

/**
 * The jobs one connection can build, as Jenkins full names ("folder/job"). The
 * server spends the stored token to ask the instance, so an unreachable or
 * misconfigured connection surfaces as a query error the caller can show; it is
 * never retried, because each attempt is another outbound call to that host.
 */
export function jenkinsJobListOptions(wsId: string, connectionId: string) {
  return queryOptions({
    queryKey: jenkinsConnectionKeys.jobs(wsId, connectionId),
    queryFn: () => api.listJenkinsConnectionJobs(wsId, connectionId),
    enabled: wsId !== "" && connectionId !== "",
    retry: false,
  });
}

/** One project's build target, or `null` when it builds through no connection. */
export function projectJenkinsBindingOptions(projectId: string) {
  return queryOptions({
    queryKey: projectJenkinsKeys.binding(projectId),
    queryFn: () => api.getProjectJenkinsBinding(projectId),
    enabled: projectId !== "",
  });
}

/**
 * Adds one connection. The list is invalidated rather than patched: the server
 * decides whether the name is taken and what the row looks like.
 */
export function useCreateJenkinsConnection(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: JenkinsConnectionInput) => api.createJenkinsConnection(wsId, input),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: jenkinsConnectionKeys.all(wsId) });
    },
  });
}

/**
 * Edits one connection. A blank token keeps the stored one, which is never read
 * back, so the request is sent as typed.
 */
export function useUpdateJenkinsConnection(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ connectionId, input }: { connectionId: string; input: JenkinsConnectionInput }) =>
      api.updateJenkinsConnection(wsId, connectionId, input),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: jenkinsConnectionKeys.all(wsId) });
    },
  });
}

/**
 * Removes one connection together with the project bindings that point at it.
 * A project page re-reads its binding when it mounts, so nothing is patched
 * here: a binding disappears only once the server has deleted it.
 */
export function useDeleteJenkinsConnection(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (connectionId: string) => api.deleteJenkinsConnection(wsId, connectionId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: jenkinsConnectionKeys.all(wsId) });
    },
  });
}

/** Points the project at one job of one workspace connection, with the parameters its builds are triggered with. */
export function usePutProjectJenkinsBinding(projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      connectionId,
      job,
      buildParams,
    }: {
      connectionId: string;
      job: string;
      buildParams: ProjectJenkinsBuildParam[];
    }) => api.putProjectJenkinsBinding(projectId, connectionId, job, buildParams),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: projectJenkinsKeys.all(projectId) });
    },
  });
}

/** Unbinds the project, so its runs start without the connection's settings. */
export function useDeleteProjectJenkinsBinding(projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteProjectJenkinsBinding(projectId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: projectJenkinsKeys.all(projectId) });
    },
  });
}
