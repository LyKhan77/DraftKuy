import React, { createContext, useContext, useState } from "react";
import id from "./id.json";
import en from "./en.json";

export type Locale = "id" | "en";
type Dict = typeof id;
const DICTS: Record<Locale, Dict> = { id, en };

interface I18nCtx {
  locale: Locale;
  setLocale: (l: Locale) => void;
  t: (key: keyof Dict) => string;
  translateError: (code?: string, fallback?: string, meta?: Record<string, unknown>) => string;
}

const Ctx = createContext<I18nCtx | null>(null);

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(() => {
    const saved = localStorage.getItem("draftkuy_locale");
    return saved === "en" ? "en" : "id";
  });

  const setLocale = (l: Locale) => {
    setLocaleState(l);
    localStorage.setItem("draftkuy_locale", l);
    document.documentElement.lang = l;
  };

  const t = (key: keyof Dict) => DICTS[locale][key] ?? key;

  const translateError = (code?: string, fallback?: string, meta?: Record<string, unknown>) => {
    if (code) {
      const k = `err_${code}` as keyof Dict;
      let msg = DICTS[locale][k];
      if (msg) {
        if (meta) {
          for (const [mk, mv] of Object.entries(meta)) {
            msg = msg.replace(`{${mk}}`, String(mv));
          }
        }
        return msg;
      }
    }
    return fallback || DICTS[locale].err_DEFAULT;
  };

  return <Ctx.Provider value={{ locale, setLocale, t, translateError }}>{children}</Ctx.Provider>;
}

export function useI18n() {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("useI18n must be used inside I18nProvider");
  return ctx;
}
