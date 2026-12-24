import { test, expect } from "@playwright/test";
import { createTestApi, loginAsDefault, waitForPageText } from "./helpers";

const REPO = "https://github.com/multica-ai/multica";

/**
 * A project's github_repo pipeline branches, end to end.
 *
 * Covers what only the full stack can show: the work/base branches survive
 * project creation, come back on the project page, and an edit persists — the
 * server replaces resource_ref wholesale rather than deep-merging, so a payload
 * that drops the URL is a class of bug the component tests alone cannot see.
 *
 * The repository is seeded in the workspace beforehand: the binding UIs only
 * select a repository that Settings → Code already links, so this is also the
 * proof that a typed-but-unlinked address never turns into an attachment.
 */
test("binds a workspace repository and pins, edits and clears its branches", async ({
  page,
}) => {
  const api = await createTestApi();
  try {
    await api.setWorkspaceRepos([{ url: REPO, description: "Multica monorepo" }]);
    const slug = await loginAsDefault(page);

    await page.goto(`/${slug}/projects`, { waitUntil: "domcontentloaded" });
    await waitForPageText(page, "Projects");
    await page
      .getByRole("heading", { name: "All projects" })
      .locator("../..")
      .getByRole("button", { name: /new project/i })
      .first()
      .click();

    // TitleEditor is a contenteditable, not an <input> with a placeholder attr.
    await page.getByRole("textbox", { name: /project title/i }).fill("Release line");
    await page.getByRole("button", { name: /more options/i }).click();
    await page.getByRole("menuitem", { name: /repos/i }).click();

    // The repository is selectable only from the workspace list — there is no
    // field to paste an arbitrary URL here, so the bound repo must pre-exist.
    await expect(page.getByRole("button", { name: /multica-ai\/multica/i })).toBeVisible();
    await page.getByRole("button", { name: /multica-ai\/multica/i }).click();
    await page.getByLabel(/work branch/i).fill("develop");
    await page.getByLabel(/base branch/i).fill("main");
    await page.getByRole("button", { name: /^create project$/i }).click();

    await waitForPageText(page, "Release line");
    await expect(page.getByRole("button", { name: "develop → main" })).toBeVisible({
      timeout: 15000,
    });

    // Editing an attached resource's branches — the affordance the UI never had.
    await page.getByRole("button", { name: "develop → main" }).click();
    await expect(page.getByLabel(/work branch/i)).toBeVisible();

    // A branch git could not resolve is refused before it is stored, rather than
    // failing minutes later inside a task with a repo-cache error.
    await page.getByLabel(/work branch/i).fill("main..dev");
    await expect(page.getByRole("button", { name: /^save$/i })).toBeDisabled();

    await page.getByLabel(/work branch/i).fill("release/2026-09");
    await page.getByLabel(/base branch/i).fill("trunk");
    await page.getByRole("button", { name: /^save$/i }).click();
    await expect(page.getByRole("button", { name: "release/2026-09 → trunk" })).toBeVisible({
      timeout: 10000,
    });
    await expect(page.getByRole("button", { name: "develop → main" })).toHaveCount(0);

    // The saved value survives a reload — i.e. it reached the database, and the
    // URL rode along with it rather than being replaced away.
    await page.reload({ waitUntil: "domcontentloaded" });
    await expect(page.getByRole("button", { name: "release/2026-09 → trunk" })).toBeVisible({
      timeout: 15000,
    });
    await expect(page.getByText("multica-ai/multica")).toBeVisible();

    // Clearing both branches leaves the workflow placeholders unresolved, shown
    // as such rather than as an empty affordance.
    await page.getByRole("button", { name: "release/2026-09 → trunk" }).click();
    await page.getByLabel(/work branch/i).fill("");
    await page.getByLabel(/base branch/i).fill("");
    await page.getByRole("button", { name: /^save$/i }).click();
    await expect(page.getByText("Branches not set")).toBeVisible({ timeout: 10000 });
    await expect(page.getByText("multica-ai/multica")).toBeVisible();
  } finally {
    // Reset the workspace link list so the seeded repo does not leak into later
    // bindings, then drop the API client's tracked rows.
    await api.setWorkspaceRepos([]).catch(() => {});
    await api.cleanup();
  }
});
