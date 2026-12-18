"use client";

import { useState } from "react";
import { cn } from "@multica/ui/lib/utils";
import { EditorialFigure, useDemoCopy } from "./demo-kit";

type Command = "mention" | "issue";

const copy = {
  en: {
    kicker: "CHANNEL BRIDGE",
    title: "How messages flow between your chat app and Multica",
    tabs: { mention: "@mention → Quick reply", issue: "/issue → Tracked issue" } as Record<Command, string>,
    channelZone: "SLACK / LARK / TELEGRAM / WECOM / DISCORD",
    multicaZone: "MULTICA WORKSPACE",
    msgMention: "@Engineer Summarize today's failed CI checks",
    msgIssue: "/issue Fix flaky checkout test on Safari",
    bridgeTitle: "Connected Bot",
    bridgeSub: "Routes group @mentions & commands",
    chatResultTitle: "Multica Chat Run",
    chatResultSub: "Replies directly back in the same thread",
    issueResultTitle: "Issue ENG-48 created",
    issueResultSub: "Assigned to Engineer · Run starts immediately",
    replyLoop: "Reply / Issue link posted back to channel",
    captions: {
      mention: "In a group chat, only messages that @mention the connected Bot trigger a run. The reply streams back into the same chat thread.",
      issue: "Prefix a message with `/issue` to create a tracked Multica issue straight from chat (first line = title, rest = description) and start the agent.",
    },
  },
  zh: {
    kicker: "渠道桥接",
    title: "外部聊天工具与 Multica 之间的消息流转",
    tabs: { mention: "@提及 → 群内直接回复", issue: "/issue → 建单并启动运行" } as Record<Command, string>,
    channelZone: "SLACK / 飞书 / 钉钉 / 企业微信 / TELEGRAM",
    multicaZone: "MULTICA 工作区",
    msgMention: "@Engineer 汇总今天失败的 CI 检查",
    msgIssue: "/issue 修复 Safari 结算页偶发测试失败",
    bridgeTitle: "已接入的智能体 Bot",
    bridgeSub: "仅响应群内 @提及 与斜杠命令",
    chatResultTitle: "进入 Multica 对话运行",
    chatResultSub: "完成后直接把回复发回当前群聊",
    issueResultTitle: "创建任务 ENG-48",
    issueResultSub: "自动指派给 Engineer 并立即开始执行",
    replyLoop: "结果回复 / 任务链接回传至原群聊",
    captions: {
      mention: "群聊中只有明确 @Bot 的消息才会触发智能体，普通聊天不会打扰它；结果直接回复在原群聊中。",
      issue: "使用 /issue 命令可直接把消息转为正式任务（首行为标题，其余为描述），自动分配给绑定的智能体并启动运行。",
    },
  },
};

export function ChannelChatDemo() {
  const t = useDemoCopy(copy);
  const [cmd, setCmd] = useState<Command>("mention");
  const isIssue = cmd === "issue";

  return (
    <EditorialFigure
      kicker={t.kicker}
      title={t.title}
      actions={
        <div className="flex items-center gap-3" role="tablist" aria-label={t.title}>
          {(["mention", "issue"] as Command[]).map((m) => (
            <button
              key={m}
              type="button"
              role="tab"
              aria-selected={cmd === m}
              onClick={() => setCmd(m)}
              className={cn(
                "border-b-[1.5px] pb-1 text-[0.75rem] transition-colors",
                cmd === m
                  ? "border-[var(--primary)] font-medium text-foreground"
                  : "border-transparent text-muted-foreground hover:text-foreground",
              )}
            >
              {t.tabs[m]}
            </button>
          ))}
        </div>
      }
      caption={t.captions[cmd]}
    >
      <svg viewBox="0 0 640 212" className="block h-auto w-full select-none" role="img" aria-label={t.title}>
        <defs>
          <marker id="cc-hi" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0 1 L7 4 L0 7" fill="none" stroke="var(--primary)" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" />
          </marker>
        </defs>

        {/* Left: External Chat Channel */}
        <rect x="12" y="14" width="218" height="134" rx="5" fill="var(--background)" stroke="var(--border)" />
        <text x="24" y="33" fill="var(--muted-foreground)" fontFamily="var(--font-mono)" fontSize="8.5" letterSpacing="0.5">
          {t.channelZone}
        </text>
        <rect x="24" y="48" width="194" height="68" rx="4" fill="var(--accent)" stroke="var(--primary)" strokeWidth="1.4" />
        <text x="34" y="70" fill="var(--primary)" fontFamily="var(--font-mono)" fontSize="10" fontWeight="600">
          {isIssue ? "/issue" : "@mention"}
        </text>
        <text x="34" y="92" fill="var(--foreground)" fontSize="11" fontWeight="500">
          {(isIssue ? t.msgIssue : t.msgMention).slice(0, 28)}
        </text>

        {/* Middle: Bridge */}
        <path d="M230 82 H268" fill="none" stroke="var(--primary)" strokeWidth="1.6" markerEnd="url(#cc-hi)" />
        <rect x="270" y="50" width="126" height="64" rx="4" fill="var(--card)" stroke="var(--border)" />
        <text x="333" y="76" textAnchor="middle" fill="var(--foreground)" fontSize="12" fontWeight="600">
          {t.bridgeTitle}
        </text>
        <text x="333" y="96" textAnchor="middle" fill="var(--muted-foreground)" fontSize="9.5">
          {t.bridgeSub}
        </text>
        <path d="M396 82 H432" fill="none" stroke="var(--primary)" strokeWidth="1.6" markerEnd="url(#cc-hi)" />

        {/* Right: Multica Workspace Result */}
        <rect x="434" y="14" width="194" height="134" rx="5" fill="var(--background)" stroke="var(--border)" />
        <text x="446" y="33" fill="var(--muted-foreground)" fontFamily="var(--font-mono)" fontSize="9" letterSpacing="0.7">
          {t.multicaZone}
        </text>
        <rect x="446" y="48" width="170" height="68" rx="4" fill="var(--accent)" stroke="var(--primary)" strokeWidth="1.4" />
        <text x="456" y="72" fill="var(--foreground)" fontSize="12" fontWeight="600">
          {isIssue ? t.issueResultTitle : t.chatResultTitle}
        </text>
        <text x="456" y="94" fill="var(--muted-foreground)" fontSize="10">
          {(isIssue ? t.issueResultSub : t.chatResultSub).slice(0, 26)}
        </text>

        {/* Return loop */}
        <path
          d="M530 148 V186 H120 V150"
          fill="none"
          stroke="var(--primary)"
          strokeWidth="1.4"
          strokeDasharray="4 3"
          markerEnd="url(#cc-hi)"
        />
        <rect x="208" y="176" width="224" height="20" rx="3" fill="var(--card)" />
        <text x="320" y="189" textAnchor="middle" fill="var(--primary)" fontSize="10.5" fontWeight="500">
          {t.replyLoop}
        </text>
      </svg>
    </EditorialFigure>
  );
}
