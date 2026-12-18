"use client";

import { useState } from "react";
import { Check, Globe, Lock, Minus, Users } from "@multica/ui/icons";
import { cn } from "@multica/ui/lib/utils";
import { EditorialUtility, useDemoCopy } from "./demo-kit";

type Scope = "private" | "members" | "workspace";

const SCOPES: Scope[] = ["private", "members", "workspace"];
const SCOPE_ICON = { private: Lock, members: Users, workspace: Globe } as const;

const copy = {
  en: {
    title: "Agent Access scopes compared",
    scopes: {
      private: { title: "Only me", desc: "Only the agent owner can assign, @mention, or chat with it." },
      members: { title: "Specific people", desc: "The owner plus explicitly chosen workspace members." },
      workspace: { title: "Entire workspace", desc: "Every member of the workspace can invoke this agent." },
    } as Record<Scope, { title: string; desc: string }>,
    cols: { member: "Member", picker: "Assignee picker", mention: "@mention & Chat" },
    rows: [
      { name: "Agent owner", role: "Owner", allow: { private: true, members: true, workspace: true } },
      { name: "Selected teammate", role: "In allowlist", allow: { private: false, members: true, workspace: true } },
      { name: "Other workspace member", role: "Member", allow: { private: false, members: false, workspace: true } },
    ],
    canUse: "Available",
    canRun: "Starts run",
    hidden: "Not listed",
    note: "Workspace owners and admins can manage an agent's settings, but viewing never bypasses Access to start a run.",
  },
  zh: {
    title: "智能体 Access 三档权限对照",
    scopes: {
      private: { title: "仅自己", desc: "只有智能体 owner 可以分配、@提及或与之对话。" },
      members: { title: "指定成员", desc: "owner 和名单中的指定成员可以调用。" },
      workspace: { title: "整个工作区", desc: "工作区内所有成员均可调用该智能体。" },
    } as Record<Scope, { title: string; desc: string }>,
    cols: { member: "成员身份", picker: "负责人选择器", mention: "@提及与对话" },
    rows: [
      { name: "智能体 owner", role: "始终允许", allow: { private: true, members: true, workspace: true } },
      { name: "名单内成员", role: "已授权", allow: { private: false, members: true, workspace: true } },
      { name: "其他工作区成员", role: "普通成员", allow: { private: false, members: false, workspace: true } },
    ],
    canUse: "可选",
    canRun: "可启动运行",
    hidden: "不可见",
    note: "工作区 owner 和 admin 可以管理配置，但「看得到」不代表可以绕过 Access 启动运行。",
  },
};

export function AgentAccessDemo() {
  const t = useDemoCopy(copy);
  const [scope, setScope] = useState<Scope>("private");

  return (
    <EditorialUtility title={t.title}>
      <div className="flex flex-col gap-4">
        <div role="tablist" aria-label={t.title} className="grid gap-2 sm:grid-cols-3">
          {SCOPES.map((s) => {
            const Icon = SCOPE_ICON[s];
            const active = scope === s;
            return (
              <button
                key={s}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setScope(s)}
                className={cn(
                  "flex flex-col gap-1 rounded-[4px] border px-3 py-2.5 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  active
                    ? "border-[var(--primary)] bg-accent"
                    : "border-border bg-card hover:border-[var(--docs-rule)]",
                )}
              >
                <span className="flex items-center gap-1.5 text-[0.84375rem] font-medium text-foreground">
                  <Icon
                    aria-hidden
                    className={cn("size-3.5", active ? "text-[var(--primary)]" : "text-muted-foreground")}
                  />
                  {t.scopes[s].title}
                </span>
                <span className="text-[0.75rem] leading-[1.45] text-muted-foreground">
                  {t.scopes[s].desc}
                </span>
              </button>
            );
          })}
        </div>

        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-[0.84375rem]">
            <thead>
              <tr className="border-b border-border text-left font-mono text-[0.6875rem] uppercase tracking-[0.06em] text-muted-foreground">
                <th className="py-2 pr-4 font-semibold">{t.cols.member}</th>
                <th className="py-2 pr-4 font-semibold">{t.cols.picker}</th>
                <th className="py-2 font-semibold">{t.cols.mention}</th>
              </tr>
            </thead>
            <tbody>
              {t.rows.map((row) => {
                const ok = row.allow[scope];
                return (
                  <tr key={row.name} className="border-b border-border last:border-b-0">
                    <td className="py-2.5 pr-4">
                      <span className="font-medium text-foreground">{row.name}</span>
                      <span className="ml-2 font-mono text-[0.7rem] text-muted-foreground">{row.role}</span>
                    </td>
                    <td className="py-2.5 pr-4">
                      <span
                        className={cn(
                          "inline-flex items-center gap-1.5 text-[0.8125rem]",
                          ok ? "font-medium text-foreground" : "text-muted-foreground",
                        )}
                      >
                        {ok ? (
                          <Check aria-hidden className="size-3.5 text-success" />
                        ) : (
                          <Minus aria-hidden className="size-3.5 opacity-50" />
                        )}
                        {ok ? t.canUse : t.hidden}
                      </span>
                    </td>
                    <td className="py-2.5">
                      <span
                        className={cn(
                          "inline-flex items-center gap-1.5 text-[0.8125rem]",
                          ok ? "font-medium text-foreground" : "text-muted-foreground",
                        )}
                      >
                        {ok ? (
                          <Check aria-hidden className="size-3.5 text-success" />
                        ) : (
                          <Minus aria-hidden className="size-3.5 opacity-50" />
                        )}
                        {ok ? t.canRun : t.hidden}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>

        <p className="text-[0.8125rem] leading-[1.5] text-muted-foreground">{t.note}</p>
      </div>
    </EditorialUtility>
  );
}
