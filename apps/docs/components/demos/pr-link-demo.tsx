"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Track linked Pull Requests in the issue sidebar",
    chapters: ["Pull requests card", "Link another PR", "Synced state"],
    caption: "Pull requests referencing the issue identifier link automatically, showing diff stats, CI status, and merge transitions.",
  },
  zh: {
    title: "在任务右侧栏追踪关联的 Pull Request",
    chapters: ["Pull requests 卡片", "手动关联 PR", "同步状态与合并"],
    caption: "标题或分支包含任务编号的 PR 会自动关联到右侧栏，实时展示改动行数、CI 检查与合并流转。",
  },
};

export function PrLinkDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST["pr-link"] ?? { duration: 5.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="pr-link" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
