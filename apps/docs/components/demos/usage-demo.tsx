"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Inspect token usage, cost, and error breakdowns",
    chapters: ["Usage overview", "Switch metrics", "Errors tab"],
    caption: "Analytics aggregates tokens, cost, runtime duration, and failure classes across projects and agents.",
  },
  zh: {
    title: "在统计页查看 Token、费用与错误分类",
    chapters: ["用量总览", "切换指标与周期", "错误分类排查"],
    caption: "统计页汇总各项目与智能体的 Token 消耗、费用、运行时长及失败类型分布，便于快速定位瓶颈。",
  },
};

export function UsageDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.usage ?? { duration: 5.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="usage" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
