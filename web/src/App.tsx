import React from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { MotionConfig } from "motion/react";
import { useSession, useSetupStatus } from "./hooks/useAuth";
import { SetupPage } from "./pages/SetupPage";
import { LoginPage } from "./pages/LoginPage";
import { InviteAcceptPage } from "./pages/InviteAcceptPage";
import { AppShell } from "./components/AppShell";
import { PlaceholderPage } from "./pages/PlaceholderPage";
import { SettingsPage } from "./pages/SettingsPage";
import { MediaPage } from "./pages/MediaPage";
import { BoardPage } from "./pages/BoardPage";
import { ComposerPage } from "./pages/ComposerPage";
import { useI18n } from "./i18n";

function ProtectedRoutes() {
  const { t } = useI18n();
  const setup = useSetupStatus();
  const needsSetup = setup.data?.needs_setup === true;
  const session = useSession(setup.isSuccess && !needsSetup);

  if (setup.isLoading || (!needsSetup && session.isLoading)) {
    return <div className="min-h-screen grid place-items-center text-sm" style={{ background: "var(--color-canvas)", color: "var(--color-ink-muted)" }}>Loading...</div>;
  }

  return (
    <Routes>
      <Route path="/setup" element={needsSetup ? <SetupPage /> : <Navigate to="/login" replace />} />
      <Route path="/invite/:token" element={<InviteAcceptPage />} />
      <Route path="/login" element={needsSetup ? <Navigate to="/setup" replace /> : session.data ? <Navigate to="/board" replace /> : <LoginPage />} />

      {needsSetup && <Route path="*" element={<Navigate to="/setup" replace />} />}
      {!needsSetup && !session.data && <Route path="*" element={<Navigate to="/login" replace />} />}

      {session.data && (
        <Route element={<AppShell session={session.data} />}>
          <Route path="/board" element={<BoardPage />} />
          <Route path="/calendar" element={<PlaceholderPage title={t("navCalendar")} />} />
          <Route path="/composer" element={<ComposerPage />} />
          <Route path="/composer/:id" element={<ComposerPage />} />
          <Route path="/media" element={<MediaPage />} />
          <Route path="/settings" element={<SettingsPage session={session.data} />} />
          <Route path="*" element={<Navigate to="/board" replace />} />
        </Route>
      )}
    </Routes>
  );
}

export function App() {
  return (
    <MotionConfig reducedMotion="user">
      <BrowserRouter>
        <ProtectedRoutes />
      </BrowserRouter>
    </MotionConfig>
  );
}
