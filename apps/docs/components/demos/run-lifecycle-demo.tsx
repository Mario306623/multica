"use client";

import { useState } from "react";
import { EditorialFigure, useDemoCopy } from "./demo-kit";

type StateId = "queued" | "dispatched" | "running" | "completed" | "failed" | "cancelled";

const copy = {
  en: {
    kicker: "STATE MACHINE",
    title: "Run lifecycle and retry paths",
    retryLabel: "Manual retry → new run",
    stopLabel: "Stop run",
    states: {
      queued: { label: "Queued", detail: "Created by an assignment, @mention, chat, or autopilot. Waits until the agent's bound runtime is online and free." },
      dispatched: { label: "Starting", detail: "The online runtime claimed the run, prepared the working directory, and is launching the local AI coding tool." },
      running: { label: "Working", detail: "The tool is actively executing. Live steps stream into the Execution log; you can steer mid-run or stop it." },
      completed: { label: "Completed", detail: "This run finished cleanly. A completed run does not automatically mark the issue Done — status stays with the workflow." },
      failed: { label: "Failed", detail: "Stopped with an error (e.g. provider rate limit or auth error). The failed record stays in Latest; Retry creates a fresh run." },
      cancelled: { label: "Cancelled", detail: "Stopped manually by a member. Cancelling leaves the issue status untouched and can be retried anytime." },
    } as Record<StateId, { label: string; detail: string }>,
  },
  zh: {
    kicker: "状态机",
    title: "运行的生命周期与重试路径",
    retryLabel: "手动重试 → 创建新运行",
    stopLabel: "手动停止",
    states: {
      queued: { label: "排队中", detail: "由分配、@提及、对话或自动化创建，等待智能体绑定的运行时在线并空闲后领取。" },
      dispatched: { label: "启动中", detail: "在线运行时已领取运行，正在准备本地工作目录并启动 AI 编程工具。" },
      running: { label: "正在工作", detail: "工具正在执行，步骤实时写入执行日志；期间可以插话纠偏，也可以随时停止。" },
      completed: { label: "已完成", detail: "本次运行正常结束。运行完成不等于任务完成，任务状态由工作流或人工验收决定。" },
      failed: { label: "失败", detail: "因限流、凭据失效等原因中止；失败记录保留在「最近」中，点击重试会创建新运行。" },
      cancelled: { label: "已取消", detail: "由成员手动停止；停止运行不会修改任务状态，已取消的运行同样支持重试。" },
    } as Record<StateId, { label: string; detail: string }>,
  },
};

export function RunLifecycleDemo() {
  const t = useDemoCopy(copy);
  const [selected, setSelected] = useState<StateId>("running");

  const accentFor = (id: StateId) => {
    if (id === "completed") return "var(--success)";
    if (id === "failed") return "var(--destructive)";
    if (id === "cancelled") return "var(--muted-foreground)";
    return "var(--primary)";
  };

  const box = (id: StateId, x: number, y: number, w: number, h: number) => {
    const active = selected === id;
    const tone = accentFor(id);
    return (
      <g key={id} style={{ cursor: "pointer" }} onClick={() => setSelected(id)}>
        <rect
          x={x}
          y={y}
          width={w}
          height={h}
          rx="4"
          fill={active ? "var(--accent)" : "var(--card)"}
          stroke={active ? tone : "var(--border)"}
          strokeWidth={active ? 1.6 : 1}
        />
        <circle cx={x + 15} cy={y + h / 2} r="3.5" fill={tone} />
        <text
          x={x + 26}
          y={y + h / 2 + 4}
          fill="var(--foreground)"
          fontSize="12"
          fontWeight={active ? "600" : "500"}
        >
          {t.states[id].label}
        </text>
      </g>
    );
  };

  return (
    <EditorialFigure
      kicker={t.kicker}
      title={t.title}
      caption={
        <span>
          <strong className="font-semibold text-foreground">{t.states[selected].label}</strong>
          {" — "}
          {t.states[selected].detail}
        </span>
      }
    >
      <svg viewBox="0 0 640 218" className="block h-auto w-full select-none" role="img" aria-label={t.title}>
        <defs>
          <marker id="rl-arr" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0 1 L7 4 L0 7" fill="none" stroke="var(--docs-faint)" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" />
          </marker>
          <marker id="rl-arr-p" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0 1 L7 4 L0 7" fill="none" stroke="var(--primary)" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" />
          </marker>
        </defs>

        {/* Main forward spine */}
        <path d="M120 96 H162" fill="none" stroke="var(--primary)" strokeWidth="1.5" markerEnd="url(#rl-arr-p)" />
        <path d="M270 96 H312" fill="none" stroke="var(--primary)" strokeWidth="1.5" markerEnd="url(#rl-arr-p)" />

        {/* Fan-out from Working to Completed / Failed / Cancelled */}
        <path d="M424 84 H456 V40 H492" fill="none" stroke="var(--docs-faint)" strokeWidth="1.3" markerEnd="url(#rl-arr)" />
        <path d="M424 96 H492" fill="none" stroke="var(--docs-faint)" strokeWidth="1.3" markerEnd="url(#rl-arr)" />
        <path d="M424 108 H456 V152 H492" fill="none" stroke="var(--docs-faint)" strokeWidth="1.3" markerEnd="url(#rl-arr)" />
        <text x="456" y="145" textAnchor="middle" fill="var(--muted-foreground)" fontSize="9.5">
          {t.stopLabel}
        </text>

        {/* Manual retry loop from Failed & Cancelled back to Queued */}
        <path
          d="M558 116 V136 M614 96 H626 V196 H68 V118"
          fill="none"
          stroke={selected === "failed" || selected === "cancelled" ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={selected === "failed" || selected === "cancelled" ? 1.5 : 1.2}
          strokeDasharray="4 3"
          markerEnd={selected === "failed" || selected === "cancelled" ? "url(#rl-arr-p)" : "url(#rl-arr)"}
        />
        <path
          d="M614 152 H626"
          fill="none"
          stroke={selected === "cancelled" ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth="1.2"
          strokeDasharray="4 3"
        />
        <rect x="244" y="186" width="176" height="20" rx="3" fill="var(--card)" />
        <text x="332" y="199" textAnchor="middle" fill="var(--muted-foreground)" fontSize="10" fontWeight="500">
          {t.retryLabel}
        </text>

        {box("queued", 16, 76, 104, 40)}
        {box("dispatched", 164, 76, 106, 40)}
        {box("running", 314, 76, 110, 40)}
        {box("completed", 494, 20, 120, 40)}
        {box("failed", 494, 76, 120, 40)}
        {box("cancelled", 494, 132, 120, 40)}
      </svg>
    </EditorialFigure>
  );
}
