"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Organize issues and context inside a project",
    chapters: ["Project overview", "Tracked issues", "Shared resources"],
    caption: "A project tracks progress across its issues and shares its description, repositories, and workflow with every run inside it.",
  },
  zh: {
    title: "在项目中组织任务与共享上下文",
    chapters: ["项目概览与进度", "项目内任务", "共享资源与说明"],
    caption: "项目自动汇总名下任务进度，并把项目说明、代码仓库与工作流提供给其中的每一次智能体运行。",
  },
};

export function ProjectDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.project ?? { duration: 5.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="project" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
