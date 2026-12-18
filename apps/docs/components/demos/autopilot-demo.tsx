"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Run recurring work with Autopilots",
    chapters: ["Autopilot list", "Schedule & runbook", "Run now"],
    caption: "Autopilots trigger on a cron schedule or webhook, and can also be tested immediately with Run now.",
  },
  zh: {
    title: "用自动化定期或按事件启动智能体",
    chapters: ["自动化列表", "定时规则与运行手册", "立即运行测试"],
    caption: "自动化按 Cron 时间表或外部 Webhook 自动触发，也支持点击「立即运行」随时试跑一次。",
  },
};

export function AutopilotDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.autopilot ?? { duration: 6.0, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="autopilot" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
