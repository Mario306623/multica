// The Help menu's docs entry points at the deployment's own documentation
// site (apps/docs). The web app serves `/docs` same-origin and forwards it to
// the docs upstream: `next dev` always (defaulting to localhost:4000), a
// prebuilt server whenever DOCS_URL is set (apps/web/proxy.ts).
export const DOCS_PATH = "/docs";
// The desktop renderer is a packaged file:// page, so it needs an absolute
// URL: the connected deployment's app URL (`daemon_app_url` from /api/config).
// When the server advertises none (managed cloud) fall back to the hosted docs.
export const CLOUD_DOCS_URL = "https://multica.ai/docs";

export function docsBaseUrl(daemonAppUrl: string, desktop: boolean): string {
  if (!desktop) return DOCS_PATH;
  const origin = daemonAppUrl.trim().replace(/\/+$/, "");
  return origin ? `${origin}${DOCS_PATH}` : CLOUD_DOCS_URL;
}

export const CHANGELOG_URL = "https://multica.ai/changelog";
// Absolute, including on self-hosted deployments: the installers we ship are
// the same binaries either way, and the desktop client can point at a
// self-hosted backend once installed. A self-host-relative /download would
// only serve a copy of this page that still has to reach our release assets.
export const DOWNLOAD_URL = "https://multica.ai/download";
