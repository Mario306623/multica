"use client";

import { CLIP_MANIFEST } from "./clip-manifest";
import { EditorialClip, useDemoCopy } from "./demo-kit";

const copy = {
  en: {
    title: "Triage notifications in the Work panel Inbox",
    chapters: ["Open unread", "Archive from floating bar", "Archived tab"],
    caption: "Opening a notification jumps to the comment with its floating action bar above the composer; archiving advances to the next item without changing issue status.",
  },
  zh: {
    title: "在工作面板收件箱中高效处理通知",
    chapters: ["打开未读通知", "从悬浮栏归档并推进", "查看已归档标签"],
    caption: "点开通知直达对应评论，输入框上方悬浮显示通知操作栏；归档（E）后自动推进到下一条，且不会修改任务状态。",
  },
};

export function InboxDemo() {
  const t = useDemoCopy(copy);
  const meta = CLIP_MANIFEST.inbox ?? { duration: 6.0, chapters: [] };
  const chapters = t.chapters.map((label, i) => ({
    label,
    at: meta.chapters[i]?.at ?? (i * meta.duration) / t.chapters.length,
  }));
  return <EditorialClip slug="inbox" title={t.title} chapters={chapters} duration={meta.duration} caption={t.caption} />;
}
