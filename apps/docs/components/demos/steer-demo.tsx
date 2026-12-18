"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Steer a running agent mid-turn",
    chapters: ["Active run", "Send correction", "Redirected output"],
    caption: "Send a comment while the agent is working to add it to the current run instead of stopping and starting over.",
  },
  zh: {
    title: "给运行中的智能体插话纠偏",
    chapters: ["运行进行中", "发送插话修正", "沿新方向完成"],
    caption: "在智能体执行期间直接发送修正评论，消息会加入当前运行并在下一步边界生效，无需中断重来。",
  },
};

export function SteerDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.steer ?? { duration: 7.0, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="steer" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
