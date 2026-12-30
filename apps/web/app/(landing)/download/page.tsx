import { redirect } from "next/navigation";
import { getRequestPlatform } from "@/features/landing/utils/request-platform";
import { selfHostedDownloadPath } from "@/features/landing/utils/download-target";

// The download page is retired: `/download` hands the visitor straight to the
// latest installer the server hosts, chosen for their platform. Links on the
// login screen and the desktop page keep pointing here. Detection runs per
// request so the redirect names the right file on first paint.
export default async function DownloadPage() {
  const platform = await getRequestPlatform();
  redirect(selfHostedDownloadPath(platform));
}
