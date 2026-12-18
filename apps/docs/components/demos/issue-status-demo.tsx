"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Move an issue across status categories",
    chapters: ["Backlog → Active", "In Progress → Review", "Mark Done"],
    caption: "Every status belongs to a lifecycle category (unstarted, started, done, closed) and records transitions in the activity timeline.",
  },
  zh: {
    title: "在生命周期状态之间推进任务",
    chapters: ["移出 Backlog", "进行中 → 审核中", "验收完成"],
    caption: "每个状态归属明确的生命周期分类（未开始、进行中、已完成、已关闭），每次变更自动记入活动历史。",
  },
};

export function IssueStatusDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST["issue-status"] ?? { duration: 6.0, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="issue-status" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
