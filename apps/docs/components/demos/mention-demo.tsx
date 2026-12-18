"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "@mention an agent in a comment",
    chapters: ["Type @mention", "Trigger preview", "Agent replies"],
    caption: "The trigger preview under the composer shows who starts when sent; the issue's assignee stays unchanged.",
  },
  zh: {
    title: "在评论中 @智能体",
    chapters: ["输入 @提及", "触发预览", "智能体回复"],
    caption: "发送前评论框下方会预览即将启动的智能体；运行完成后任务的负责人与状态保持不变。",
  },
};

export function MentionDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.mention ?? { duration: 6.5, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="mention" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
