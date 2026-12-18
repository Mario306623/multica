"use client";

import { useState } from "react";
import { Check, Crown, Minus, Shield, User } from "@multica/ui/icons";
import { cn } from "@multica/ui/lib/utils";
import { EditorialUtility, useDemoCopy } from "./demo-kit";

type Role = "owner" | "admin" | "member";

const ROLES: Role[] = ["owner", "admin", "member"];
const ROLE_ICONS = { owner: Crown, admin: Shield, member: User } as const;

// Mirrors the server checks in server/internal/handler/workspace.go & invitation.go.
const CAN: Role[][] = [
  ["owner", "admin", "member"],
  ["owner", "admin"],
  ["owner", "admin"],
  ["owner", "admin"],
  ["owner"],
  ["owner"],
];

const copy = {
  en: {
    title: "Compare workspace roles",
    roles: {
      owner: { label: "Owner", desc: "Full control, including ownership transfer and deletion." },
      admin: { label: "Admin", desc: "Manage members, invitations, workflows, and settings." },
      member: { label: "Member", desc: "Create and collaborate on issues, projects, and agents." },
    } as Record<Role, { label: string; desc: string }>,
    abilities: [
      "View workspace, create issues, comment, and run permitted agents",
      "Edit workspace settings, repositories, and workflows",
      "Invite new admins, members, or project guests",
      "Change or remove an admin or member",
      "Grant, revoke, or remove Owner",
      "Delete the workspace",
    ],
    note: "A workspace always keeps at least one Owner. Guests are scoped strictly to the projects shared with them.",
  },
  zh: {
    title: "工作区角色权限对照",
    roles: {
      owner: { label: "所有者 (Owner)", desc: "完全权限，包含授予/收回所有者与删除工作区。" },
      admin: { label: "管理员 (Admin)", desc: "管理成员、邀请、工作流与工作区设置。" },
      member: { label: "成员 (Member)", desc: "参与日常协作，创建任务、评论与运行有权限的智能体。" },
    } as Record<Role, { label: string; desc: string }>,
    abilities: [
      "查看工作区、创建任务、评论并调用有权限的智能体",
      "修改工作区设置、仓库连接与工作流",
      "邀请管理员、成员或项目访客（Guest）",
      "调整或移除管理员与成员",
      "授予、收回或移除所有者角色",
      "删除工作区",
    ],
    note: "工作区至少保留一位所有者；访客（Guest）仅可访问被明确共享的项目。",
  },
};

export function RolesDemo() {
  const t = useDemoCopy(copy);
  const [role, setRole] = useState<Role>("admin");

  return (
    <EditorialUtility title={t.title}>
      <div className="flex flex-col gap-4">
        <div role="tablist" aria-label={t.title} className="grid gap-2 sm:grid-cols-3">
          {ROLES.map((r) => {
            const Icon = ROLE_ICONS[r];
            const active = role === r;
            return (
              <button
                key={r}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setRole(r)}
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
                  {t.roles[r].label}
                </span>
                <span className="text-[0.75rem] leading-[1.45] text-muted-foreground">
                  {t.roles[r].desc}
                </span>
              </button>
            );
          })}
        </div>

        <ul className="m-0 flex list-none flex-col border-t border-border p-0">
          {t.abilities.map((ability, i) => {
            const allowed = CAN[i]!.includes(role);
            return (
              <li
                key={ability}
                className="m-0 flex items-center justify-between gap-4 border-b border-border py-2 text-[0.84375rem]"
              >
                <span className={allowed ? "text-foreground" : "text-muted-foreground/70"}>
                  {ability}
                </span>
                {allowed ? (
                  <Check aria-hidden className="size-4 shrink-0 text-success" />
                ) : (
                  <Minus aria-hidden className="size-4 shrink-0 text-muted-foreground/40" />
                )}
              </li>
            );
          })}
        </ul>

        <p className="text-[0.8125rem] leading-[1.5] text-muted-foreground">{t.note}</p>
      </div>
    </EditorialUtility>
  );
}
