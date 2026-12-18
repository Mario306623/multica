"use client";

import { useState } from "react";
import { ArrowRight } from "@multica/ui/icons";
import { cn } from "@multica/ui/lib/utils";
import { LocaleLink } from "@/components/locale-link";
import { EditorialUtility, useDemoCopy } from "./demo-kit";

type Choice = {
  need: string;
  method: string;
  how: string;
  why: string;
  page: string;
  href: string;
};

const copy = {
  en: {
    title: "Which way should I start the work?",
    howLabel: "How",
    whyLabel: "Why",
    choices: [
      {
        need: "Have an agent own an issue",
        method: "Assign",
        how: "Open the issue, click Assignee, and choose an agent or squad.",
        why: "The agent reads the issue's description and discussion and writes progress and results back to the same issue.",
        page: "Assign issues to agents",
        href: "/assigning-issues",
      },
      {
        need: "Ask for help without changing the assignee",
        method: "@mention",
        how: "@mention the agent in a comment, or reply to its comment to continue.",
        why: "The comment becomes the starting point for the run; the issue's assignee and status stay unchanged.",
        page: "@-mention agents in comments",
        href: "/mentioning-agents",
      },
      {
        need: "Send the same kind of request often",
        method: "Quick action",
        how: "Save the request as a quick action and use it from the issue.",
        why: "Save who to ask and what to say once, then reuse the same request on other issues.",
        page: "Quick Actions",
        href: "/quick-actions",
      },
      {
        need: "Pass work through a repeatable set of steps",
        method: "Workflow",
        how: "Choose a project workflow and who takes over at each step.",
        why: "The description, discussion, and earlier results stay on the same issue so the next handler picks up in place.",
        page: "Workflows",
        href: "/workflows",
      },
      {
        need: "Ask a question without creating an issue",
        method: "Chat",
        how: "Start a chat with the agent.",
        why: "A chat is not bound to any issue, and the entire conversation stays private to you.",
        page: "Chat with agents",
        href: "/chat",
      },
      {
        need: "Start recurring work by time or an outside event",
        method: "Autopilot",
        how: "Create an autopilot with an assignee and one or more triggers.",
        why: "When triggered, Multica creates an issue or runs the agent directly and records every run.",
        page: "Autopilots",
        href: "/autopilots",
      },
      {
        need: "Have an agent come back to an issue later",
        method: "Wakeup",
        how: "In the issue sidebar, add a wakeup with a time or event condition.",
        why: "When the condition holds, the agent starts a new run on the same issue from where things stand.",
        page: "Issue wakeups",
        href: "/issue-wakeups",
      },
    ] as Choice[],
    readMore: (page: string) => `Read: ${page}`,
  },
  zh: {
    title: "该用哪种方式让智能体开始工作？",
    howLabel: "怎么做",
    whyLabel: "为什么",
    choices: [
      {
        need: "让智能体负责一条任务",
        method: "分配任务",
        how: "打开任务，点击负责人，选择智能体或小队。",
        why: "智能体会读取任务的说明和讨论，并把进展和结果写回原来的任务。",
        page: "分配任务给智能体",
        href: "/assigning-issues",
      },
      {
        need: "请求帮助，保留原来的负责人",
        method: "@提及",
        how: "在评论中 @智能体，或回复它的评论继续讨论。",
        why: "评论会成为这次执行的起点，任务的负责人和状态都不会改变。",
        page: "在评论中 @智能体",
        href: "/mentioning-agents",
      },
      {
        need: "经常发送同一类请求",
        method: "快捷操作",
        how: "把请求保存成快捷操作，在任务中直接使用。",
        why: "保存一次「请谁来做、做什么」，之后就能在其他任务上重复使用。",
        page: "快捷操作",
        href: "/quick-actions",
      },
      {
        need: "让任务按固定步骤交给不同处理人",
        method: "工作流",
        how: "为项目选择工作流，安排每一步由谁接手。",
        why: "任务的描述、讨论和之前的结果都留在原处，下一位处理人可以接着做。",
        page: "工作流",
        href: "/workflows",
      },
      {
        need: "问一个问题，不需要新建任务",
        method: "对话",
        how: "与智能体开始对话。",
        why: "对话不绑定某一条任务，整段对话完全私人。",
        page: "与智能体对话",
        href: "/chat",
      },
      {
        need: "按时间或外部事件开展重复性工作",
        method: "自动化",
        how: "创建自动化，选好执行方和触发器。",
        why: "触发后，Multica 会创建任务或直接运行智能体，并保留每一次运行记录。",
        page: "自动化",
        href: "/autopilots",
      },
      {
        need: "让智能体之后再回到某条任务",
        method: "任务唤醒",
        how: "在任务侧栏添加唤醒，设好要等的时间或事件。",
        why: "时间到了或事件发生后，智能体在同一条任务上开始新的运行，接着现在的进度做。",
        page: "任务唤醒",
        href: "/issue-wakeups",
      },
    ] as Choice[],
    readMore: (page: string) => `详见${page}`,
  },
};

export function TriggerChooserDemo() {
  const t = useDemoCopy(copy);
  const [picked, setPicked] = useState(0);
  const choice = t.choices[picked] ?? t.choices[0]!;

  return (
    <EditorialUtility title={t.title}>
      <div className="grid gap-5 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
        <div role="tablist" aria-label={t.title} className="flex flex-col border-t border-border">
          {t.choices.map((c, i) => {
            const active = picked === i;
            return (
              <button
                key={c.href}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setPicked(i)}
                className={cn(
                  "flex items-center justify-between gap-3 border-b border-border px-2.5 py-2 text-left text-[0.84375rem] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  active
                    ? "bg-accent font-medium text-foreground"
                    : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
                )}
              >
                <span className="min-w-0 flex-1">{c.need}</span>
                <span className="shrink-0 font-mono text-[0.7rem] text-[var(--primary)]">
                  → {c.method}
                </span>
              </button>
            );
          })}
        </div>

        <div
          role="tabpanel"
          className="flex flex-col justify-between gap-4 rounded-r-[4px] border border-border border-l-2 border-l-[var(--primary)] bg-card px-4 py-4"
        >
          <div className="flex flex-col gap-3">
            <div>
              <div className="font-mono text-[0.6875rem] font-semibold uppercase tracking-[0.08em] text-[var(--primary)]">
                {choice.method}
              </div>
              <div className="mt-1 font-[family-name:var(--font-serif)] text-[1.125rem] leading-[1.35] text-foreground">
                {choice.need}
              </div>
            </div>
            <div>
              <div className="font-mono text-[0.6875rem] uppercase tracking-[0.06em] text-muted-foreground">
                {t.howLabel}
              </div>
              <p className="mt-0.5 text-[0.875rem] leading-[1.55] text-foreground">{choice.how}</p>
            </div>
            <div>
              <div className="font-mono text-[0.6875rem] uppercase tracking-[0.06em] text-muted-foreground">
                {t.whyLabel}
              </div>
              <p className="mt-0.5 text-[0.84375rem] leading-[1.55] text-muted-foreground">
                {choice.why}
              </p>
            </div>
          </div>
          <LocaleLink
            href={choice.href}
            className="inline-flex w-fit items-center gap-1.5 text-[0.8125rem] font-medium text-[var(--primary)] hover:underline"
          >
            {t.readMore(choice.page)}
            <ArrowRight aria-hidden className="size-3.5" />
          </LocaleLink>
        </div>
      </div>
    </EditorialUtility>
  );
}
