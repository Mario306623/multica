"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Review structured deliverables in an issue",
    chapters: ["Issue context", "Structured tables", "Diff & summary"],
    caption: "Tables, diffs, charts, and attached files stay directly on the issue timeline so reviewers verify outcomes in one place.",
  },
  zh: {
    title: "在任务时间线中验收结构化交付物",
    chapters: ["任务上下文", "结构化对比表", "改动 Diff 与结论"],
    caption: "对比表、代码 Diff、图表与附件完整沉淀在任务时间线中，验收者不必切工具即可一屏核对。",
  },
};

export function DeliverablesDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.deliverables ?? { duration: 5.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="deliverables" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
