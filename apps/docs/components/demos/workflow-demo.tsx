"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Hand off an issue through a project workflow",
    chapters: ["Workflow statuses", "Confirm handoff", "Next owner runs"],
    caption: "Moving an issue to a step with an agent handler confirms the handoff brief and starts the next agent in place.",
  },
  zh: {
    title: "按项目工作流把任务交给下一步",
    chapters: ["查看工作流状态", "确认交接说明", "下一位智能体执行"],
    caption: "将任务移入配置了处理人的状态列时，确认窗展示交接对象与说明，确认后立即在原任务上接力运行。",
  },
};

export function WorkflowDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.workflow ?? { duration: 6.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="workflow" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
