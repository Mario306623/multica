"use client";

import { useT } from "../i18n";

/**
 * The brand half of the split sign-in layout: the ink surface and the one
 * statement the product makes. It carries no control — every action stays in
 * the form column — so the panel is decoration plus copy, and it is not laid
 * out at all below `lg`.
 */
export function AuthBrandPanel() {
  const { t } = useT("auth");

  return (
    <aside className="relative hidden overflow-hidden bg-multica-ink text-multica-paper lg:flex lg:flex-col lg:justify-end lg:px-14 lg:py-12 xl:px-20">
      <div aria-hidden="true" className="auth-brand-glow" />
      <div aria-hidden="true" className="auth-brand-grid" />

      <div className="relative flex max-w-md flex-col gap-4">
        <span aria-hidden="true" className="h-px w-10 bg-brand" />
        <p className="font-heading text-display font-semibold tracking-tight text-balance">
          {t(($) => $.brand.headline)}
        </p>
        <p className="text-body-lg text-multica-paper/70">
          {t(($) => $.brand.subline)}
        </p>
      </div>
    </aside>
  );
}
