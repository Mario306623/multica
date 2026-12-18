"use client";

import { useState } from "react";
import { Pin } from "@multica/ui/icons";
import { cn } from "@multica/ui/lib/utils";
import { EditorialFigure, useDemoCopy } from "./demo-kit";

type Ws = "acme" | "personal";

const copy = {
  en: {
    kicker: "DESKTOP TABS",
    title: "Each workspace keeps its own tab strip",
    workspaces: {
      acme: {
        name: "Acme Engineering",
        tabs: [
          { label: "Issues", pinned: true },
          { label: "ACM-142 · Rate limiting", active: true },
          { label: "ACM-151 · Safari checkout" },
        ],
        summary: "Pinned tabs stay anchored to their page; opening an issue spawns a new tab instead of overwriting the list.",
      },
      personal: {
        name: "Personal Site",
        tabs: [
          { label: "Inbox", pinned: true },
          { label: "SITE-1 · Portfolio build", active: true },
        ],
        summary: "Switching workspaces swaps the entire tab strip cleanly. When you return to Acme Engineering, every tab and scroll position is still right where you left it.",
      },
    } as Record<Ws, { name: string; tabs: { label: string; pinned?: boolean; active?: boolean }[]; summary: string }>,
    shortcuts: "⌘1–9 switch tabs · ⌘T new tab · ⌘W close",
  },
  zh: {
    kicker: "桌面端标签页",
    title: "每个工作区独立保留自己的标签栏",
    workspaces: {
      acme: {
        name: "Acme 研发团队",
        tabs: [
          { label: "任务列表", pinned: true },
          { label: "ACM-142 · API 限流", active: true },
          { label: "ACM-151 · Safari 结算测试" },
        ],
        summary: "固定后的标签页始终停留在原视图；从中打开具体任务时会自动在新标签页展开，不会顶掉列表。",
      },
      personal: {
        name: "个人作品集",
        tabs: [
          { label: "收件箱", pinned: true },
          { label: "SITE-1 · 搭建摄影师网站", active: true },
        ],
        summary: "切换工作区时整个标签栏随之切换；切回 Acme 研发团队后，原有标签与各自滚动位置原封不动保留。",
      },
    } as Record<Ws, { name: string; tabs: { label: string; pinned?: boolean; active?: boolean }[]; summary: string }>,
    shortcuts: "⌘1–9 切换标签 · ⌘T 新建标签 · ⌘W 关闭",
  },
};

export function DesktopTabsDemo() {
  const t = useDemoCopy(copy);
  const [ws, setWs] = useState<Ws>("acme");
  const cur = t.workspaces[ws];

  return (
    <EditorialFigure
      kicker={t.kicker}
      title={t.title}
      actions={
        <div className="flex items-center gap-3" role="tablist" aria-label={t.title}>
          {(["acme", "personal"] as Ws[]).map((key) => (
            <button
              key={key}
              type="button"
              role="tab"
              aria-selected={ws === key}
              onClick={() => setWs(key)}
              className={cn(
                "border-b-[1.5px] pb-1 text-[0.75rem] transition-colors",
                ws === key
                  ? "border-[var(--primary)] font-medium text-foreground"
                  : "border-transparent text-muted-foreground hover:text-foreground",
              )}
            >
              {t.workspaces[key].name}
            </button>
          ))}
        </div>
      }
      caption={cur.summary}
    >
      <div className="flex flex-col gap-3">
        {/* Stylized Desktop tab bar */}
        <div className="flex flex-wrap items-center gap-1.5 rounded-[4px] border border-border bg-background p-1.5">
          <span className="mr-1 inline-flex items-center gap-1.5 rounded-[3px] bg-muted px-2 py-1 font-mono text-[0.6875rem] font-medium text-foreground">
            {cur.name}
          </span>
          {cur.tabs.map((tab) => (
            <span
              key={tab.label}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-[3px] border px-2.5 py-1 text-[0.78125rem]",
                tab.active
                  ? "border-[var(--primary)]/50 bg-accent font-medium text-foreground"
                  : "border-border bg-card text-muted-foreground",
              )}
            >
              {tab.pinned && <Pin aria-hidden className="size-3 text-[var(--primary)]" />}
              {tab.label}
            </span>
          ))}
        </div>

        <div className="flex items-center justify-between text-[0.75rem] text-muted-foreground">
          <span className="font-mono">{t.shortcuts}</span>
        </div>
      </div>
    </EditorialFigure>
  );
}
