# DraftKuy Slice 3: Content Calendar, Scheduler Worker, Mock Publisher & Alerts Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membangun *vertical slice* ketiga DraftKuy: migrasi PostgreSQL 18 `00003`, kontrak `PublisherAdapter` + `mock` deterministik, aksi siklus hidup jadwal (`Schedule`, `Unschedule`, `PublishNow`, `RetryFailed`, rollup 5-tingkat), notifikasi In-App + Telegram Bot & Discord Webhook, worker scheduler `FOR UPDATE SKIP LOCKED` (konkurensi 3, backoff 3× `+1m/+5m/+15m`, grace window 2 jam `missed`, stale lock 10 menit `failed`), serta halaman `/calendar`, aksi jadwal di Composer, lonceng notifikasi topbar, dan tab Webhook di Settings.

**Architecture:** Mengikuti [2026-12-17-draftkuy-full-spec.md](file:///D:/Occupation/Porto/DraftKuy/docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md) Bagian 2.3, 5.2, 6, 7.1, 7.4, dan 8.

**Tech Stack:** Go `1.27.5`, PostgreSQL `18`, React `19.3`, Vite `8.4`, Tailwind `4.3`, `motion/react`, `@tanstack/react-query`, `@dnd-kit/core`.

---

## Ordered Tasks (21–28)

- [ ] **Task 21:** Migrasi `00003_slice3_scheduler_alerts.sql` (kolom webhook terenkripsi di `workspaces`, `publish_logs`, `notifications`) & enkripsi konfigurasi webhook di `internal/auth`.
- [ ] **Task 22:** `internal/publisher` (`PublisherAdapter`, `TransientError`, `PermanentError`) & `internal/publisher/mock` (`[MOCK_TRANSIENT]`, `[MOCK_PERMANENT]`, `[MOCK_DELAY_3S]`).
- [ ] **Task 23:** `internal/posts` (`Schedule`, `Unschedule`, `PublishNow`, `RetryFailed`, `RollupPostStatusTx`, dan hidrasi `publish_logs`).
- [ ] **Task 24:** `internal/notifier` (`Notify`, `NotifyDeduplicated`, `List`, `MarkAllRead`, `TestWebhook`, pengirim async Telegram/Discord dengan retry 5xx).
- [ ] **Task 25:** `internal/scheduler` (`Start` 30s ticker + `Wake()`, `RunOnce` dengan `FOR UPDATE SKIP LOCKED`, semaphore 3, timeout 5m, backoff `+1m/+5m/+15m`, grace window 2 jam, `RecoverStaleLocks` 10m).
- [ ] **Task 26:** Uji integrasi Postgres 18 konkurensi `SKIP LOCKED` (5 goroutine paralel 0 double-post), `partial_failed` + idempotensi retry, backoff transient, grace window `missed`, stale lock, & HTTP wiring Slice 3.
- [ ] **Task 27:** Frontend Content Calendar (`/calendar` Bulan & Minggu sesuai timezone workspace, `@dnd-kit` drag-drop, fallback mobile, Detail Drawer) + tombol Schedule/Publish Now/Unschedule/Retry di Composer.
- [ ] **Task 28:** Frontend Notification Bell (topbar badge unread + popover + mark all read) & Settings Tab Notifikasi Webhook (Telegram Bot/Discord + Uji Kirim) + verifikasi & rilis `v0.3.0`.
