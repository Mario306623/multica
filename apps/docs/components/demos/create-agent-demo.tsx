"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Create and configure an agent",
    chapters: ["Open New Agent", "Choose runtime", "Configure identity"],
    caption: "Pick an online local runtime, define instructions and model, and set Access before creating the agent.",
  },
  zh: {
    title: "创建并配置一名智能体",
    chapters: ["新建智能体", "选择在线运行时", "填写名称与指令"],
    caption: "先选择在线的本地 AI 编程工具运行时，再配置身份名称、指令、模型与访问权限即可上线接活。",
  },
};

export function CreateAgentDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST["create-agent"] ?? { duration: 6.0, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="create-agent" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
