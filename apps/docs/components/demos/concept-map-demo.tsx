"use client";

import { useState } from "react";
import { ArrowRight } from "@multica/ui/icons";
import { LocaleLink } from "@/components/locale-link";
import { EditorialFigure, useDemoCopy } from "./demo-kit";

type NodeId =
  | "project"
  | "issue"
  | "triggers"
  | "skills"
  | "squad"
  | "agent"
  | "run"
  | "runtime"
  | "inbox";

type NodeCopy = {
  code: string;
  name: string;
  desc: string;
  page: string;
  href: string;
};

const EDGES: { from: NodeId; to: NodeId; main?: boolean }[] = [
  { from: "project", to: "issue" },
  { from: "triggers", to: "agent" },
  { from: "skills", to: "agent" },
  { from: "squad", to: "agent" },
  { from: "issue", to: "agent", main: true },
  { from: "agent", to: "run", main: true },
  { from: "run", to: "runtime", main: true },
  { from: "runtime", to: "issue", main: true },
  { from: "issue", to: "inbox" },
];

const MAIN_PATH = new Set<NodeId>(["issue", "agent", "run", "runtime"]);

const copy = {
  en: {
    kicker: "ARCHITECTURE",
    title: "Core objects and execution flow",
    cols: ["01 · WORK & TRIGGERS", "02 · ORCHESTRATION", "03 · LOCAL EXECUTION"],
    edgeLabels: {
      trigger: "assign / @",
      create: "creates",
      claim: "claims",
      writeback: "logs, comments & PRs written back",
      notify: "notifies",
    },
    hint: "Click any object to inspect its role and connected paths.",
    seeDoc: "Read",
    nodes: {
      project: { code: "PROJECT", name: "Project", desc: "Groups related issues under one goal and binds shared repos, directories, and workflows.", page: "Projects", href: "/projects" },
      issue: { code: "ISSUE", name: "Issue", desc: "A unit of work holding description, status, comments, PRs, and execution history.", page: "Issues", href: "/issues" },
      triggers: { code: "TRIGGER", name: "Chat / Autopilot", desc: "Alternative triggers outside an issue: 1:1 chats, schedules, and external webhooks.", page: "Triggering agents", href: "/triggering-agents" },
      skills: { code: "SKILL", name: "Skills", desc: "Reusable capability packages synced to runtimes so proven methods scale across agents.", page: "Skills", href: "/skills" },
      squad: { code: "SQUAD", name: "Squad", desc: "A leader-coordinated group of agents and humans assignable as a single owner.", page: "Squads", href: "/squads" },
      agent: { code: "AGENT", name: "Agent", desc: "Reusable AI collaborator configuration: instructions, model, skills, Access, and runtime.", page: "Agents", href: "/agents" },
      run: { code: "RUN", name: "Run", desc: "One concrete execution attempt for an agent. One issue can produce many runs over time.", page: "Runs", href: "/tasks" },
      runtime: { code: "DAEMON", name: "Runtime", desc: "A connected computer and its local AI coding tools where execution actually runs.", page: "Daemon & runtimes", href: "/daemon-runtimes" },
      inbox: { code: "INBOX", name: "Inbox", desc: "Member notification center for mentions, assignments, and subscribed issue activity.", page: "Inbox", href: "/inbox" },
    } as Record<NodeId, NodeCopy>,
  },
  zh: {
    kicker: "架构总览",
    title: "核心对象与执行链路",
    cols: ["01 · 工作与触发", "02 · 智能体编排", "03 · 运行与本机执行"],
    edgeLabels: {
      trigger: "指派 / @",
      create: "创建",
      claim: "领取",
      writeback: "执行日志、评论与 PR 回写",
      notify: "通知",
    },
    hint: "点击任一对象查看职责与关联路径。",
    seeDoc: "详见",
    nodes: {
      project: { code: "PROJECT", name: "项目", desc: "把相关任务组织在一个目标下，绑定共享代码仓库、本地目录与工作流。", page: "项目", href: "/projects" },
      issue: { code: "ISSUE", name: "任务", desc: "日常工作的基本单位，沉淀需求描述、状态、讨论、关联 PR 与全部执行历史。", page: "任务", href: "/issues" },
      triggers: { code: "TRIGGER", name: "对话 / 自动化", desc: "任务之外的触发入口：一对一对话、定时计划或外部 Webhook 事件。", page: "让智能体开始工作", href: "/triggering-agents" },
      skills: { code: "SKILL", name: "Skills", desc: "可复用的能力包，执行时自动同步到运行时，让成熟做法跨智能体复用。", page: "Skills", href: "/skills" },
      squad: { code: "SQUAD", name: "小队", desc: "由队长智能体统筹的协作组，可直接作为任务负责人自动拆解与协调。", page: "小队", href: "/squads" },
      agent: { code: "AGENT", name: "智能体", desc: "工作区内的可复用 AI 协作者配置：指令、模型、Skills、Access 与运行时。", page: "智能体", href: "/agents" },
      run: { code: "RUN", name: "运行", desc: "智能体的一次具体执行记录；同一条任务可先后产生多次运行。", page: "运行", href: "/tasks" },
      runtime: { code: "DAEMON", name: "运行时", desc: "连接到 Multica 的电脑及其本地 AI 编程工具，实际执行发生在这里。", page: "守护进程与运行时", href: "/daemon-runtimes" },
      inbox: { code: "INBOX", name: "收件箱", desc: "成员的通知中心，汇聚被分配、@提及与订阅任务的最新动态。", page: "收件箱与订阅", href: "/inbox" },
    } as Record<NodeId, NodeCopy>,
  },
};

export function ConceptMapDemo() {
  const t = useDemoCopy(copy);
  const [active, setActive] = useState<NodeId | null>(null);

  const isEdgeLit = (from: NodeId, to: NodeId, main?: boolean) => {
    if (!active) return Boolean(main);
    return from === active || to === active;
  };

  const isNodeLit = (id: NodeId) => {
    if (!active) return MAIN_PATH.has(id);
    if (id === active) return true;
    return EDGES.some((e) => (e.from === active && e.to === id) || (e.to === active && e.from === id));
  };

  const nodeFill = (id: NodeId) => {
    if (active === id) return "var(--accent)";
    if (!active && MAIN_PATH.has(id)) return "var(--accent)";
    return "var(--card)";
  };

  const nodeStroke = (id: NodeId) => {
    if (active === id || (!active && MAIN_PATH.has(id))) return "var(--primary)";
    if (active && isNodeLit(id)) return "var(--primary)";
    return "var(--border)";
  };

  const nodeOpacity = (id: NodeId) => (active && !isNodeLit(id) ? 0.42 : 1);

  const selectedNode = active ? t.nodes[active] : null;

  return (
    <EditorialFigure
      kicker={t.kicker}
      title={t.title}
      caption={
        selectedNode ? (
          <span className="flex flex-wrap items-baseline justify-between gap-2">
            <span>
              <strong className="font-semibold text-foreground">{selectedNode.name}</strong>
              {" — "}
              {selectedNode.desc}
            </span>
            <LocaleLink
              href={selectedNode.href}
              className="inline-flex shrink-0 items-center gap-1 font-medium text-[var(--primary)] hover:underline"
            >
              {t.seeDoc} {selectedNode.page}
              <ArrowRight aria-hidden className="size-3" />
            </LocaleLink>
          </span>
        ) : (
          t.hint
        )
      }
    >
      <svg
        viewBox="0 0 640 276"
        className="block h-auto w-full select-none"
        role="img"
        aria-label={t.title}
      >
        <defs>
          <marker id="cm-arr-hi" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0 1 L7 4 L0 7" fill="none" stroke="var(--primary)" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" />
          </marker>
          <marker id="cm-arr-lo" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="5.5" markerHeight="5.5" orient="auto">
            <path d="M0 1 L7 4 L0 7" fill="none" stroke="var(--docs-faint)" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" />
          </marker>
        </defs>

        {/* Column headers */}
        <text x="16" y="18" fill="var(--muted-foreground)" fontFamily="var(--font-mono)" fontSize="9.5" letterSpacing="1">
          {t.cols[0]}
        </text>
        <text x="220" y="18" fill="var(--muted-foreground)" fontFamily="var(--font-mono)" fontSize="9.5" letterSpacing="1">
          {t.cols[1]}
        </text>
        <text x="434" y="18" fill="var(--muted-foreground)" fontFamily="var(--font-mono)" fontSize="9.5" letterSpacing="1">
          {t.cols[2]}
        </text>
        <line x1="16" y1="26" x2="624" y2="26" stroke="var(--border)" strokeWidth="1" />

        {/* Top supporting connectors */}
        <path
          d="M72 76 V112"
          fill="none"
          stroke={isEdgeLit("project", "issue") ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("project", "issue") ? 1.5 : 1.15}
          markerEnd={isEdgeLit("project", "issue") ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />
        <path
          d="M178 76 V96 H262 V112"
          fill="none"
          stroke={isEdgeLit("triggers", "agent") ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("triggers", "agent") ? 1.5 : 1.15}
          markerEnd={isEdgeLit("triggers", "agent") ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />
        <path
          d="M276 76 V112"
          fill="none"
          stroke={isEdgeLit("skills", "agent") ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("skills", "agent") ? 1.5 : 1.15}
          strokeDasharray="3 3"
          markerEnd={isEdgeLit("skills", "agent") ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />
        <path
          d="M358 76 V96 H312 V112"
          fill="none"
          stroke={isEdgeLit("squad", "agent") ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("squad", "agent") ? 1.5 : 1.15}
          strokeDasharray="3 3"
          markerEnd={isEdgeLit("squad", "agent") ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />

        {/* Inbox connector (bottom-left) */}
        <path
          d="M46 164 V216"
          fill="none"
          stroke={isEdgeLit("issue", "inbox") ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("issue", "inbox") ? 1.5 : 1.15}
          markerEnd={isEdgeLit("issue", "inbox") ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />
        <text x="53" y="194" fill="var(--muted-foreground)" fontSize="9.5">
          {t.edgeLabels.notify}
        </text>

        {/* Main horizontal spine */}
        <path
          d="M132 138 H216"
          fill="none"
          stroke={isEdgeLit("issue", "agent", true) ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("issue", "agent", true) ? 1.75 : 1.2}
          markerEnd={isEdgeLit("issue", "agent", true) ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />
        <path
          d="M350 138 H430"
          fill="none"
          stroke={isEdgeLit("agent", "run", true) ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("agent", "run", true) ? 1.75 : 1.2}
          markerEnd={isEdgeLit("agent", "run", true) ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />
        <path
          d="M512 138 H540"
          fill="none"
          stroke={isEdgeLit("run", "runtime", true) ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("run", "runtime", true) ? 1.75 : 1.2}
          markerEnd={isEdgeLit("run", "runtime", true) ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />

        {/* Unobstructed write-back loop */}
        <path
          d="M582 164 V232 H112 V166"
          fill="none"
          stroke={isEdgeLit("runtime", "issue", true) ? "var(--primary)" : "var(--docs-faint)"}
          strokeWidth={isEdgeLit("runtime", "issue", true) ? 1.5 : 1.15}
          strokeDasharray="4 3"
          markerEnd={isEdgeLit("runtime", "issue", true) ? "url(#cm-arr-hi)" : "url(#cm-arr-lo)"}
        />

        {/* Edge verb labels */}
        <text x="174" y="130" textAnchor="middle" fill={isEdgeLit("issue", "agent", true) ? "var(--primary)" : "var(--muted-foreground)"} fontSize="10" fontWeight="500">
          {t.edgeLabels.trigger}
        </text>
        <text x="390" y="130" textAnchor="middle" fill={isEdgeLit("agent", "run", true) ? "var(--primary)" : "var(--muted-foreground)"} fontSize="10" fontWeight="500">
          {t.edgeLabels.create}
        </text>
        <text x="526" y="130" textAnchor="middle" fill={isEdgeLit("run", "runtime", true) ? "var(--primary)" : "var(--muted-foreground)"} fontSize="10" fontWeight="500">
          {t.edgeLabels.claim}
        </text>
        <rect x="266" y="222" width="188" height="20" rx="3" fill="var(--card)" />
        <text x="360" y="235" textAnchor="middle" fill={isEdgeLit("runtime", "issue", true) ? "var(--primary)" : "var(--muted-foreground)"} fontSize="10" fontWeight="500">
          {t.edgeLabels.writeback}
        </text>

        {/* Supporting top nodes */}
        {(
          [
            ["project", 16, 40, 112, 36],
            ["triggers", 136, 40, 92, 36],
            ["skills", 240, 40, 74, 36],
            ["squad", 322, 40, 74, 36],
          ] as [NodeId, number, number, number, number][]
        ).map(([id, x, y, w, h]) => (
          <g
            key={id}
            style={{ cursor: "pointer", opacity: nodeOpacity(id) }}
            onClick={() => setActive(active === id ? null : id)}
            onMouseEnter={() => setActive(id)}
            onMouseLeave={() => setActive(null)}
          >
            <rect x={x} y={y} width={w} height={h} rx="4" fill={nodeFill(id)} stroke={nodeStroke(id)} strokeWidth={active === id ? 1.5 : 1} />
            <text x={x + w / 2} y={y + 22} textAnchor="middle" fill="var(--foreground)" fontSize="12" fontWeight="500">
              {t.nodes[id].name}
            </text>
          </g>
        ))}

        {/* Bottom-left Inbox node */}
        <g
          style={{ cursor: "pointer", opacity: nodeOpacity("inbox") }}
          onClick={() => setActive(active === "inbox" ? null : "inbox")}
          onMouseEnter={() => setActive("inbox")}
          onMouseLeave={() => setActive(null)}
        >
          <rect x="16" y="218" width="84" height="36" rx="4" fill={nodeFill("inbox")} stroke={nodeStroke("inbox")} strokeWidth={active === "inbox" ? 1.5 : 1} />
          <text x="58" y="240" textAnchor="middle" fill="var(--foreground)" fontSize="12" fontWeight="500">
            {t.nodes.inbox.name}
          </text>
        </g>

        {/* Primary spine nodes */}
        {(
          [
            ["issue", 16, 112, 116, 52],
            ["agent", 218, 112, 132, 52],
            ["run", 432, 112, 80, 52],
            ["runtime", 542, 112, 82, 52],
          ] as [NodeId, number, number, number, number][]
        ).map(([id, x, y, w, h]) => (
          <g
            key={id}
            style={{ cursor: "pointer", opacity: nodeOpacity(id) }}
            onClick={() => setActive(active === id ? null : id)}
            onMouseEnter={() => setActive(id)}
            onMouseLeave={() => setActive(null)}
          >
            <rect
              x={x}
              y={y}
              width={w}
              height={h}
              rx="4"
              fill={nodeFill(id)}
              stroke={nodeStroke(id)}
              strokeWidth={1.5}
            />
            <text x={x + 11} y={y + 19} fill="var(--primary)" fontFamily="var(--font-mono)" fontSize="9" fontWeight="600">
              {t.nodes[id].code}
            </text>
            <text x={x + 11} y={y + 38} fill="var(--foreground)" fontSize="13.5" fontWeight="600">
              {t.nodes[id].name}
            </text>
          </g>
        ))}
      </svg>
    </EditorialFigure>
  );
}
