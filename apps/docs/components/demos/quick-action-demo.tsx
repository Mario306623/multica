"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Run a saved Quick Action from an issue",
    chapters: ["Quick actions panel", "Pick template", "Trigger run"],
    caption: "Quick actions save who to invoke and what prompt to send so recurring asks take one click without changing the assignee.",
  },
  zh: {
    title: "在任务中一键运行保存好的快捷操作",
    chapters: ["查看快捷操作", "点击预设模板", "立即触发运行"],
    caption: "把常用的智能体与指令存成快捷操作，在任意任务上一点即可触发，不改动当前负责人。",
  },
};

export function QuickActionDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST["quick-action"] ?? { duration: 5.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="quick-action" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
