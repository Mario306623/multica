"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Chat 1:1 with an agent",
    chapters: ["Send prompt", "Agent runs", "Structured reply"],
    caption: "Each chat message triggers a private run against the agent's local runtime without creating an issue.",
  },
  zh: {
    title: "与智能体一对一对话",
    chapters: ["发送提问", "实时执行", "返回结构化答复"],
    caption: "每条对话消息都会在智能体绑定的本地运行时上触发一次私有运行，无需为此新建任务。",
  },
};

export function ChatDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.chat ?? { duration: 6.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="chat" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
