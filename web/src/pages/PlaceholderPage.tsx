import React from "react";
import { useI18n } from "../i18n";

export function PlaceholderPage({ title }: { title: string }) {
  const { t } = useI18n();
  return (
    <div className="max-w-2xl">
      <h1 className="font-serif-display text-4xl m-0">{title}</h1>
      <div className="mt-6 rounded-2xl p-6" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
        <h2 className="text-base font-medium m-0">{t("sliceSoonTitle")}</h2>
        <p className="text-sm mt-2 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("sliceSoonBody")}</p>
      </div>
    </div>
  );
}
