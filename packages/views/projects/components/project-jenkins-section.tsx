"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import { AnimatePresence, motion, useIsPresent } from "motion/react";
import { Loader2, Plus, Trash2 } from "@multica/ui/icons";
import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import { Badge } from "@multica/ui/components/ui/badge";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { Label } from "@multica/ui/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@multica/ui/components/ui/select";
import { UI_EASE_OUT, UI_MOTION_DURATION } from "@multica/ui/lib/motion";
import { cn } from "@multica/ui/lib/utils";
import { useReducedMotion } from "@multica/core/appearance";
import type { ProjectJenkinsBuildParam } from "@multica/core/api/schemas";
import { useCurrentWorkspace } from "@multica/core/paths";
import { useCurrentMember } from "@multica/core/permissions";
import {
  jenkinsConnectionListOptions,
  jenkinsJobListOptions,
  projectJenkinsBindingOptions,
  useDeleteProjectJenkinsBinding,
  usePutProjectJenkinsBinding,
} from "@multica/core/jenkins/queries";
import { useT } from "../../i18n";
import { ObjectSection, ObjectSectionCard } from "../../layout/object-page";

// Build target section of the project page.
//
// The connection itself lives in the workspace's settings, so a project only
// names which one it builds through and which job to build. The job list is
// read from the instance through the stored connection, which is why an
// unreachable Jenkins shows up here as a failed query rather than an empty
// dropdown.

// The one placeholder a parameter value may carry: a run replaces it with
// that day's next build number, zero-padded to two digits.
const DAILY_SEQUENCE_TOKEN = "{{daily_seq}}";

const EMPTY_BUILD_PARAMS: ProjectJenkinsBuildParam[] = [];

// Rows are keyed by a local id, because two rows may hold the same name while
// the user is still typing.
type BuildParamDraft = { id: number; name: string; value: string };

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

export function ProjectJenkinsSection({ projectId }: { projectId: string }) {
  const { t } = useT("projects");
  const workspace = useCurrentWorkspace();
  const wsId = workspace?.id ?? "";
  const currentMember = useCurrentMember(wsId);
  const canManage =
    !currentMember.isLoading &&
    (currentMember.role === "owner" || currentMember.role === "admin");

  const connectionsQuery = useQuery({
    ...jenkinsConnectionListOptions(wsId),
    // A member would only collect a 403; the section stays hidden for them.
    enabled: canManage && wsId !== "",
  });
  const bindingQuery = useQuery({
    ...projectJenkinsBindingOptions(projectId),
    enabled: canManage && projectId !== "",
  });
  const put = usePutProjectJenkinsBinding(projectId);
  const remove = useDeleteProjectJenkinsBinding(projectId);

  const connections = useMemo(
    () => connectionsQuery.data ?? [],
    [connectionsQuery.data],
  );
  const binding = bindingQuery.data ?? null;

  // Local selection, re-seeded whenever the server reports a different target
  // so an edit made elsewhere wins, while a refetch of the same target leaves
  // what the user picked alone.
  const [connectionId, setConnectionId] = useState("");
  const [job, setJob] = useState("");
  const [params, setParams] = useState<BuildParamDraft[]>([]);
  const nextParamId = useRef(0);
  const serverParams = binding?.build_params ?? EMPTY_BUILD_PARAMS;
  const serverKey = [
    binding?.connection_id ?? "",
    binding?.job ?? "",
    JSON.stringify(serverParams),
    binding?.updated_at ?? "",
  ].join("\u0001");
  const seeded = useRef<string | null>(null);
  useEffect(() => {
    if (seeded.current === serverKey) return;
    seeded.current = serverKey;
    setConnectionId(binding?.connection_id ?? "");
    setJob(binding?.job ?? "");
    setParams(
      (binding?.build_params ?? []).map((param) => ({
        id: nextParamId.current++,
        name: param.name,
        value: param.value,
      })),
    );
  }, [serverKey, binding]);

  const jobsQuery = useQuery({
    ...jenkinsJobListOptions(wsId, connectionId),
    enabled: canManage && wsId !== "" && connectionId !== "",
  });

  const connectionItems = useMemo(
    () => connections.map((row) => ({ value: row.id, label: row.name })),
    [connections],
  );
  const jobItems = useMemo(() => {
    const names = jobsQuery.data ?? [];
    const items = names.map((name) => ({ value: name, label: name }));
    // A stored job the instance no longer lists stays selectable, so a binding
    // that predates a rename is shown rather than silently dropped.
    if (job !== "" && !names.includes(job)) items.unshift({ value: job, label: job });
    return items;
  }, [jobsQuery.data, job]);

  const [pending, setPending] = useState(false);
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

  const serverConnectionId = binding?.connection_id ?? "";
  const serverJob = binding?.job ?? "";
  // A row added and left empty is not a parameter. A row with a value but no
  // name is, and the server rejects it, so Save waits until it is named.
  const filledParams = params.filter(
    (param) => param.name.trim() !== "" || param.value.trim() !== "",
  );
  const hasUnnamedParam = filledParams.some((param) => param.name.trim() === "");
  const paramsDirty =
    filledParams.length !== serverParams.length ||
    filledParams.some(
      (param, index) =>
        param.name.trim() !== serverParams[index]?.name ||
        param.value !== serverParams[index]?.value,
    );
  const dirty =
    connectionId !== serverConnectionId || job !== serverJob || paramsDirty;
  const canSave =
    dirty && connectionId !== "" && job.trim() !== "" && !hasUnnamedParam;

  const save = () => {
    if (pending || !canSave) return;
    setPending(true);
    const buildParams = filledParams.map((param) => ({
      name: param.name.trim(),
      value: param.value,
    }));
    void put.mutateAsync({ connectionId, job: job.trim(), buildParams }).then(
      () => {
        toast.success(t(($) => $.jenkins.saved_toast));
        if (!mounted.current) return;
        setPending(false);
      },
      (writeError: unknown) => {
        toast.error(errorMessage(writeError, t(($) => $.jenkins.save_failed_toast)));
        if (!mounted.current) return;
        setPending(false);
      },
    );
  };

  const clear = () => {
    if (pending || !binding) return;
    setPending(true);
    void remove.mutateAsync().then(
      () => {
        toast.success(t(($) => $.jenkins.removed_toast));
        if (!mounted.current) return;
        setPending(false);
      },
      (deleteError: unknown) => {
        toast.error(errorMessage(deleteError, t(($) => $.jenkins.remove_failed_toast)));
        if (!mounted.current) return;
        setPending(false);
      },
    );
  };

  if (!canManage) return null;

  const loading = connectionsQuery.isLoading || bindingQuery.isLoading;

  return (
    <ObjectSection
      title={t(($) => $.jenkins.section_title)}
      action={
        loading ? undefined : (
          <Badge variant={binding ? "secondary" : "outline"}>
            {binding ? t(($) => $.jenkins.bound) : t(($) => $.jenkins.not_bound)}
          </Badge>
        )
      }
    >
      <div className="space-y-2">
        <ObjectSectionCard>
          {bindingQuery.isError || connectionsQuery.isError ? (
            <p className="px-4 py-6 text-caption text-destructive">
              {t(($) => $.jenkins.load_failed)}
            </p>
          ) : loading ? (
            <div className="flex items-center justify-center py-8 text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" />
            </div>
          ) : connections.length === 0 ? (
            <p className="px-4 py-6 text-caption text-muted-foreground">
              {t(($) => $.jenkins.no_connections)}
            </p>
          ) : (
            <>
              <div className="grid gap-3 px-4 py-3.5 sm:grid-cols-2">
                <div className="min-w-0">
                  <Label htmlFor={`${idPrefix}-connection`}>
                    {t(($) => $.jenkins.connection_label)}
                  </Label>
                  <Select
                    items={connectionItems}
                    value={connectionId === "" ? null : connectionId}
                    onValueChange={(next) => {
                      // A job belongs to the connection it was listed under.
                      setConnectionId(next ?? "");
                      setJob("");
                    }}
                    disabled={pending}
                  >
                    <SelectTrigger
                      id={`${idPrefix}-connection`}
                      size="sm"
                      className="mt-1.5 w-full"
                      aria-label={t(($) => $.jenkins.connection_label)}
                    >
                      <SelectValue
                        placeholder={t(($) => $.jenkins.connection_placeholder)}
                      />
                    </SelectTrigger>
                    <SelectContent align="start">
                      {connectionItems.map((item) => (
                        <SelectItem key={item.value} value={item.value}>
                          {item.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <Label htmlFor={`${idPrefix}-job`}>
                      {t(($) => $.jenkins.job_label)}
                    </Label>
                    {jobsQuery.isLoading ? (
                      <Loader2
                        className="h-3 w-3 animate-spin text-muted-foreground"
                        aria-hidden="true"
                      />
                    ) : null}
                  </div>
                  <Select
                    items={jobItems}
                    value={job === "" ? null : job}
                    onValueChange={(next) => setJob(next ?? "")}
                    disabled={pending || connectionId === "" || jobsQuery.isLoading}
                  >
                    <SelectTrigger
                      id={`${idPrefix}-job`}
                      size="sm"
                      className="mt-1.5 w-full"
                      aria-label={t(($) => $.jenkins.job_label)}
                    >
                      <SelectValue placeholder={t(($) => $.jenkins.job_placeholder)} />
                    </SelectTrigger>
                    <SelectContent align="start">
                      {jobItems.map((item) => (
                        <SelectItem key={item.value} value={item.value}>
                          {item.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {jobsQuery.isError ? (
                    <p className="mt-1.5 text-caption text-destructive">
                      {t(($) => $.jenkins.jobs_load_failed)}
                    </p>
                  ) : null}
                </div>
              </div>
              <div className="px-4 pb-3.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-body leading-none font-medium">
                    {t(($) => $.jenkins.params_label)}
                  </span>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={pending}
                    onClick={() =>
                      setParams((rows) => [
                        ...rows,
                        { id: nextParamId.current++, name: "", value: "" },
                      ])
                    }
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {t(($) => $.jenkins.param_add_action)}
                  </Button>
                </div>
                {params.length > 0 ? (
                  <ul className="mt-2 space-y-2">
                    <AnimatePresence initial={false}>
                      {params.map((param) => (
                        <BuildParamRow
                          key={param.id}
                          param={param}
                          disabled={pending}
                          nameLabel={t(($) => $.jenkins.param_name_label)}
                          valueLabel={t(($) => $.jenkins.param_value_label)}
                          removeLabel={t(($) => $.jenkins.param_remove_action)}
                          onChange={(next) =>
                            setParams((rows) =>
                              rows.map((row) => (row.id === param.id ? next : row)),
                            )
                          }
                          onRemove={() =>
                            setParams((rows) => rows.filter((row) => row.id !== param.id))
                          }
                        />
                      ))}
                    </AnimatePresence>
                  </ul>
                ) : null}
                <p className="mt-2 text-caption text-muted-foreground">
                  <code className="font-mono text-foreground">{DAILY_SEQUENCE_TOKEN}</code>
                  {t(($) => $.jenkins.params_hint)}
                </p>
              </div>
              <div className="flex items-center justify-end gap-1 px-4 py-3">
                <Button size="sm" disabled={pending || !canSave} onClick={save}>
                  {pending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}
                  {t(($) => $.jenkins.save_action)}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={pending || !binding}
                  onClick={clear}
                >
                  {t(($) => $.jenkins.clear_action)}
                </Button>
              </div>
            </>
          )}
        </ObjectSectionCard>
        <p className="text-caption text-muted-foreground">
          {t(($) => $.jenkins.section_description)}
        </p>
      </div>
    </ObjectSection>
  );
}

/**
 * One editable parameter row. A row the user just added fades in, and a removed
 * one collapses so the rows below close the gap instead of jumping; rows that
 * were there on first render never animate.
 */
function BuildParamRow({
  param,
  disabled,
  nameLabel,
  valueLabel,
  removeLabel,
  onChange,
  onRemove,
}: {
  param: BuildParamDraft;
  disabled: boolean;
  nameLabel: string;
  valueLabel: string;
  removeLabel: string;
  onChange: (next: BuildParamDraft) => void;
  onRemove: () => void;
}) {
  const isPresent = useIsPresent();
  const reduceMotion = useReducedMotion();
  const duration = reduceMotion ? 0 : UI_MOTION_DURATION.fast;
  return (
    <motion.li
      inert={!isPresent}
      initial={{ opacity: 0, y: 4 }}
      animate={{ opacity: 1, y: 0, transition: { duration, ease: UI_EASE_OUT } }}
      exit={{
        opacity: 0,
        height: 0,
        marginTop: 0,
        overflow: "hidden",
        transition: { duration, ease: UI_EASE_OUT },
      }}
      className={cn("flex items-start gap-2", !isPresent && "pointer-events-none")}
    >
      <div className="grid min-w-0 flex-1 gap-2 sm:grid-cols-[10rem_minmax(0,1fr)]">
        <Input
          value={param.name}
          aria-label={nameLabel}
          disabled={disabled}
          onChange={(event) => onChange({ ...param, name: event.target.value })}
        />
        <Input
          value={param.value}
          aria-label={valueLabel}
          disabled={disabled}
          onChange={(event) => onChange({ ...param, value: event.target.value })}
        />
      </div>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={removeLabel}
        disabled={disabled}
        onClick={onRemove}
      >
        <Trash2 className="h-3.5 w-3.5" />
      </Button>
    </motion.li>
  );
}
