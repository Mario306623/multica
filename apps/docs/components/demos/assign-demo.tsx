"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Assign an issue to an agent",
    chapters: ["Pick agent", "Confirm start", "Live run", "Delivered"],
    caption: "Assigning an agent opens a confirmation dialog, moves the issue to In Progress during execution, and lands in In Review with the reply.",
  },
  zh: {
    title: "将任务分配给智能体",
    chapters: ["选择智能体", "确认启动", "实时运行", "交付审核"],
    caption: "选择智能体后会弹出确认窗口；开始执行时状态自动推进为进行中，交付后移至审核中并写回评论。",
  },
};

export function AssignDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.assign ?? { duration: 7.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="assign" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
