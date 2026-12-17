# Product Requirements Document (PRD) — DraftKuy

**Versi Dokumen:** 1.0  
**Tanggal:** 17 Desember 2026  
**Status:** Disetujui di Sesi Brainstorming & Grilling (Menunggu Final Review Sebelum Implementation Plan)  
**Target Rilis:** MVP v0.1 (Self-Hosted First, SaaS-Ready)

---

## 1. Ringkasan Eksekutif & Positioning

### 1.1 Latar Belakang & Masalah
Kreator konten solo, UMKM lokal, dan tim media sosial kecil sering terjebak di dua ekstrem: mencatat caption secara terpisah di aplikasi catatan/spreadsheet tanpa preview dan jadwal yang jelas, atau memakai tool *enterprise* (Hootsuite, Sprout Social) yang mahal, berat, dan penuh fitur analitik yang tidak dibutuhkan saat hanya ingin menyiapkan draf hingga tayang tepat waktu.

### 1.2 Visi & Core Promise
**DraftKuy** adalah workspace draf dan penjadwalan media sosial yang **self-hosted**, ringan, cepat, dan bebas distraksi.

> **Core Promise:** "Dari ide mentah ke jadwal tayang dalam hitungan menit, tanpa ribet pindah-pindah tab."

### 1.3 Strategi Produk: Self-Hosted First → SaaS-Ready
DraftKuy dibangun sebagai aplikasi **single-binary self-hosted** untuk penggunaan internal tim kecil (1–5 orang) terlebih dahulu guna memvalidasi alur kerja nyata. Tanpa membangun billing atau portal publik di MVP, aplikasi ini menanamkan **3 fondasi tipis** sejak hari pertama agar migrasi menuju SaaS di masa depan tidak memerlukan *rewrite*:

1. **`workspace_id` Scoping:** Semua tabel data inti terikat pada `workspace_id` (MVP memakai 1 workspace default).
2. **`StorageProvider` Interface:** Abstraksi penyimpanan media mendukung **Local Disk** maupun **Cloudflare R2 / S3-compatible** melalui konfigurasi `.env`.
3. **`PublisherAdapter` Interface:** Modul tiap platform (X, Instagram, TikTok) terisolasi dari inti aplikasi (Board, Composer, Calendar, Scheduler).

### 1.4 Target Pengguna MVP
* **Utama:** Kreator solo dan tim kecil internal (2–5 anggota) yang mengelola akun **X, Instagram, dan TikTok**.
* **Tahap Lanjutan (Fase 2 / SaaS):** UMKM lokal, *social media specialist* freelance, dan agensi kecil.

### 1.5 Non-Goals MVP (Hal yang Sengaja Tidak Dibangun di v0.1)
* Tidak ada *billing*, langganan, kuota paket, atau registrasi publik terbuka.
* Tidak ada *social listening*, *inbox* balas komentar/DM, atau dashboard analitik *engagement* mendalam.
* Tidak ada *auto-transcoding* video (FFmpeg) di server agar pemakaian CPU/RAM tetap rendah.
* Tidak ada generator AI atau agregator tren pihak ketiga (`panggil.net`) di rilis v0.1.

---

## 2. Peran Pengguna & Matriks Akses (RBAC)

### 2.1 Autentikasi & Onboarding Tertutup
* **Metode Login:** Email + Password menggunakan HTTP-only session cookie (`Secure`, `SameSite=Lax`).
* **Initial Setup (`/setup`):** Saat database belum memiliki user sama sekali, sistem otomatis mengarahkan ke halaman pembuatan akun `Owner` pertama dan workspace default (nama workspace, bahasa default `ID`, timezone default `Asia/Jakarta`). Setelah 1 `Owner` terbentuk, endpoint `/setup` terkunci permanen (`403 Forbidden`).
* **Registrasi Tertutup:** Tidak ada halaman daftar publik. Penambahan anggota tim hanya lewat **tautan undangan sekali pakai** yang dibuat oleh `Owner` (berlaku 48 jam).

### 2.2 Matriks Izin (`Owner` vs `Member`)
Di MVP tidak ada *approval lock* agar tim kecil bergerak cepat; `Member` dapat langsung menjadwalkan maupun mempublikasikan konten.

| Kemampuan / Aksi | Owner | Member |
| :--- | :---: | :---: |
| Kelola profil pribadi, preferensi bahasa (`ID/EN`), dan tema (`Dark/Light/System`) | Ya | Ya |
| Lihat Board, Calendar, Media Library, dan riwayat log publikasi workspace | Ya | Ya |
| Buat, edit, duplikasi, dan hapus draf (`idea`, `drafting`, `ready`, `scheduled`) | Ya | Ya |
| Jadwalkan post, ubah jadwal di Calendar, klik **Publish Now**, dan **Retry Failed** | Ya | Ya |
| Upload dan hapus aset media (selama tidak dipakai jadwal aktif) | Ya | Ya |
| Export JSON backup data draf workspace | Ya | Ya |
| Hubungkan / putuskan / refresh ulang akun sosmed (X, Instagram, TikTok) | Ya | Tidak |
| Buat & cabut tautan undangan anggota tim, serta nonaktifkan `Member` | Ya | Tidak |
| Ubah pengaturan workspace (nama, timezone, Telegram/Discord Webhook) | Ya | Tidak |

---

## 3. Cakupan Rilis (MVP vs Fase 2)

| Area | Masuk MVP (v0.1) | Ditunda ke Fase 2 |
| :--- | :--- | :--- |
| **Platform & Format** | **X** (teks + maks 4 gambar atau 1 video), **Instagram** (Single Image, Carousel maks 10 item, Reels), **TikTok** (Video ke Inbox/Draft default + opsi Direct Post siap audit) | X Thread berantai, IG Stories, TikTok Photo Mode, LinkedIn, Threads, YouTube Shorts |
| **Workflow Draf** | Board Kanban & List (`idea → drafting → ready → scheduled → publishing → posted / partial_failed / failed`) | Approval lock internal & tautan review klien tanpa login |
| **Composer** | Split-View Editor (`Base Draft` + override per target), 1 jadwal bersama, Duplicate 1 klik, validasi ketat pra-jadwal, preview rasio & potong teks generik | Mockup UI pixel-perfect tiap platform, variasi jam tayang per platform dalam 1 post |
| **Penjadwalan** | Content Calendar (Minggu/Bulan, drag-and-drop), Publish Now, Retry 3× (`+1m, +5m, +15m`), grace window 2 jam, `SKIP LOCKED` | Smart Queue / slot jam otomatis |
| **Media** | Media Library sederhana, streaming upload (gambar ≤20MB, video ≤500MB), proteksi hapus aset aktif, storage `local` & `s3/r2` | Auto-transcode/resize video via FFmpeg, editor gambar built-in |
| **Notifikasi & Log** | In-App Alert + Telegram Bot & Discord Webhook (gagal tayang & token H-7 expired) | Notifikasi Email (SMTP) |
| **AI & Riset** | — | AI Caption/Hook Repurposer (BYOK / Ollama lokal), riset tren/transkrip via `panggil.net`, First Comment Automation |
| **Lokalisasi & Tema** | Multi-bahasa UI (`ID` default, `EN`), Dark Mode (default `DESIGN.md`) + Light Mode adaptif | Bahasa tambahan lain, custom white-label theme |
| **Deployment & SaaS** | Docker Compose 2 container (`draftkuy` + `postgres:18`), `workspace_id` scoping, Export JSON | Multi-tenant billing, paket harga, self-serve signup |

---

## 4. Functional Requirements, User Stories & Acceptance Criteria

### FR-1: Onboarding, Auth, Bahasa & Preferensi Tema
* **User Story:** Sebagai `Owner`, saya ingin menginisialisasi workspace dengan aman dan mengundang tim kecil saya, serta memilih bahasa (`ID/EN`) dan tema (`Dark/Light`) sesuai kenyamanan kerja.
* **Acceptance Criteria:**
  1. Instalasi baru tanpa user mengarahkan semua rute UI ke `/setup` untuk membuat `Owner` pertama dan workspace default (timezone awal `Asia/Jakarta`, bahasa awal `id`).
  2. Password di-hash dengan `argon2id` (minimal panjang 10 karakter) dan sesi disimpan sebagai token teracak (SHA-256 di DB, cookie `HttpOnly`).
  3. `Owner` dapat membuat link undangan untuk email tertentu atau umum dengan role `Member` yang kedaluwarsa otomatis dalam 48 jam dan hangus setelah dipakai 1 kali.
  4. Penggantian bahasa (`ID` / `EN`) dan tema (`Dark` / `Light` / `System`) berlaku instan tanpa reload halaman dan tersimpan per user.

### FR-2: Unified Draft Board (Kanban & List)
* **User Story:** Sebagai kreator, saya ingin melihat seluruh status konten dalam satu papan agar tahu mana ide mentah, draf yang sedang ditulis, dan jadwal yang siap tayang.
* **Acceptance Criteria:**
  1. Menyediakan 2 mode tampilan: **Kanban** (kolom: `Idea`, `Drafting`, `Ready`, `Scheduled`, `Published/Issues`) dan **List** (tabel ringkas dengan filter status, akun, dan pencarian judul/caption).
  2. Status resmi post di sistem: `idea`, `drafting`, `ready`, `scheduled`, `publishing`, `posted`, `partial_failed`, `failed`.
  3. Pada mode Desktop, kartu pada status `idea`, `drafting`, `ready` dapat digeser antar-kolom lewat *drag-and-drop*. Menggeser ke kolom `Scheduled` membuka modal pemilihan tanggal & jam tayang (tidak boleh berstatus `scheduled` tanpa `scheduled_at` dan minimal 1 target valid).
  4. Mode List mendukung aksi cepat per baris: Edit, Duplicate, Ubah Status, dan Hapus (dengan aturan proteksi FR-3).

### FR-3: Split-View Post Composer & Siklus Hidup Edit/Hapus
* **User Story:** Sebagai kreator, saya ingin menulis 1 `Base Draft` lalu menyesuaikan caption/media/opsi khusus untuk X, Instagram, dan TikTok sambil langsung melihat validasi batas platform.
* **Acceptance Criteria:**
  1. **Split-View Layout & Form Adaptif Platform:** Kiri berisi editor `Base Draft` (judul internal, caption dasar, picker/uploader media, pemilihan akun sosmed target) dan tab **Override per Akun Target** dengan penanda *"Customized"* + tombol 1-klik **"Reset ke Base Draft"**, serta form dinamis yang menyesuaikan parameter platform (IG/TikTok); kanan berisi **Live Preview Generik** (toggle rasio `1:1`, `4:5`, `9:16`, `16:9`, batas panjang karakter, dan penanda batas potong *"See more"*).
  2. **Pemilihan Thumbnail / Cover Video (Client-Side):** Untuk video di Composer, browser menyediakan slider frame video (HTML5 `<video>` + `<canvas>`) guna menentukan `thumb_offset` (Instagram Reels) dan `video_cover_timestamp_ms` (TikTok) serta opsi **Upload Cover Kustom** (`cover_url`) khusus Instagram Reels.
  3. **1 Jadwal Bersama + Duplicate:** Semua target dalam 1 post berbagi 1 waktu tayang (`scheduled_at` dalam timezone workspace, disimpan UTC). Tersedia tombol **Duplicate** 1 klik yang menyalin `Base Draft`, lampiran media, dan seluruh override target menjadi draf baru berstatus `drafting`.
  4. **Validasi Pra-Jadwal:** Saat user menekan **Schedule** atau **Publish Now**, backend dan frontend memvalidasi aturan setiap target aktif (lihat Bagian 5). Jika ada pelanggaran (misal caption X > 280 karakter, IG tanpa media, video TikTok > batas ukuran), jadwal ditolak (`422 Unprocessable Entity`) dengan pesan spesifik per target.
  5. **Aturan Siklus Hidup Edit, Batal & Hapus:**
     * **Batal (*Discard*):** Tombol `Batal` di Composer mengembalikan ke Board (dengan dialog konfirmasi bila ada perubahan belum disimpan).
     * `idea` / `drafting` / `ready`: Bebas edit dan hapus.
     * `scheduled`: Bebas edit, digeser di Calendar, atau ditekan **Batalkan Jadwal (*Unschedule*)** untuk kembali ke `ready` tanpa menghapus draf.
     * `publishing`: Terkunci *read-only* di UI dan ditolak backend (`409 Conflict`) selama worker aktif mengunggah.
     * `posted`: Arsip *read-only* lengkap dengan tautan langsung ke postingan asli di platform + tombol **Duplicate**. Menghapus post `posted` menampilkan modal konfirmasi tegas bahwa aksi ini **hanya menghapus catatan lokal di DraftKuy, bukan postingan di media sosial**.
     * `partial_failed` / `failed`: Target yang sudah `posted` terkunci *read-only*; target yang berstatus `failed` atau `missed` boleh diedit override-nya lalu dijalankan ulang lewat tombol **Retry Failed Targets**.

### FR-4: Content Calendar (Minggu & Bulan)
* **User Story:** Sebagai tim konten, kami ingin melihat distribusi jadwal mingguan/bulanan dan menggeser jam tayang dengan mudah.
* **Acceptance Criteria:**
  1. Tersedia tampilan **Bulan** dan **Minggu** yang menampilkan seluruh post berstatus `scheduled`, `publishing`, `posted`, `partial_failed`, dan `failed` sesuai timezone workspace.
  2. Setiap kartu kalender menampilkan jam tayang (`JetBrains Mono`), judul/cuplikan caption, dan ikon badge platform target beserta indikator status warna.
  3. Pada Desktop, post berstatus `scheduled` dapat di-*drag-and-drop* ke tanggal lain (mempertahankan jam semula secara default, dengan opsi edit jam via klik).
  4. Pada layar Mobile (`<820px`), penjadwalan ulang memakai *date-time picker* pada panel detail post tanpa interaksi drag sentuh.

### FR-5: Media Library Sederhana
* **User Story:** Sebagai kreator, saya ingin mengunggah foto/video sekali lalu memakainya ulang pada beberapa draf tanpa unggah berulang.
* **Acceptance Criteria:**
  1. Mendukung upload **gambar ≤ 20 MB** (`image/jpeg`, `image/png`, `image/webp`) dan **video ≤ 500 MB** (`video/mp4`, `video/quicktime`).
  2. Upload memakai **streaming multipart** langsung ke `StorageProvider` (`local` atau `s3/r2`) tanpa memuat seluruh file ke memori Go.
  3. Saat upload, sistem memeriksa *magic bytes* MIME (bukan ekstensi saja), mencatat ukuran file, dan membaca metadata dasar (dimensi gambar `width × height` dari header image; metadata video jika tersedia dari box `moov` MP4 ringan atau client-side HTML5 `<video>` metadata probe saat upload).
  4. Penghapusan aset dari Media Library **diblokir (`409 Conflict`)** jika aset masih terikat pada post berstatus `scheduled` atau `publishing` (baik melalui lampiran utama `post_media` maupun `media_ids_override` pada `post_targets`), dan menampilkan daftar post yang menggunakannya.

### FR-6: Koneksi Akun Sosmed (Multi-Akun & Kesehatan Token)
* **User Story:** Sebagai `Owner`, saya ingin menghubungkan lebih dari 1 akun X, Instagram, dan TikTok ke workspace dan diberi tahu sebelum token koneksi kedaluwarsa.
* **Acceptance Criteria:**
  1. 1 workspace dapat menghubungkan **banyak akun dari platform yang sama** (misal 2 akun IG + 1 akun X + 2 akun TikTok).
  2. Kredensial Developer App (`Client ID` & `Client Secret`) dibaca dari `.env`, sedangkan `access_token` dan `refresh_token` milik akun user dienkripsi `AES-256-GCM` sebelum disimpan di PostgreSQL.
  3. Sistem menampilkan status kesehatan tiap akun (`Active`, `Expiring Soon`, `Reconnect Required`) beserta perkiraan tanggal kedaluwarsa token.
  4. Job pemeliharaan harian mengecek token yang akan kedaluwarsa dalam ≤ 7 hari, melakukan *auto-refresh* bila didukung platform, dan mengirim peringatan (In-App + Webhook) jika refresh gagal atau token membutuhkan login ulang (seperti Meta long-lived token yang mendekati batas 60 hari tanpa pembaruan sukses).

### FR-7: Auto-Scheduler, Partial Failure, Retry & Alerting
* **User Story:** Sebagai kreator, saya ingin jadwal terpublikasi tepat waktu secara otomatis, tetap aman bila sebagian platform gagal, dan langsung mendapat notifikasi jika ada kegagalan.
* **Acceptance Criteria:**
  1. Worker scheduler melakukan polling PostgreSQL setiap **30 detik** menggunakan transaksi `SELECT ... FOR UPDATE SKIP LOCKED` agar tidak pernah terjadi eksekusi ganda.
  2. Tombol **Publish Now** menetapkan target ke antrean eksekusi segera (diambil worker pada siklus berikutnya atau trigger wake-up in-process).
  3. **Idempotensi per Target:** Setiap `post_target` dieksekusi dan dicatat hasilnya secara terpisah. Target yang sudah berstatus `posted` memiliki `remote_post_id` dan **tidak boleh pernah dipublikasikan ulang** oleh worker maupun saat retry.
  4. **Partial Failure:** Jika sebagian target `posted` dan sebagian `failed`/`missed`, status induk post menjadi `partial_failed`.
  5. **Kebijakan Auto-Retry:** Error **transient** (HTTP `429`, `5xx`, network timeout) di-retry otomatis maksimal **3 kali** dengan jadwal backoff **`+1 menit`, `+5 menit`, `+15 menit`** dari percobaan gagal sebelumnya. Error **permanen** (HTTP `400/401/403`, token dicabut, format media ditolak) langsung berhenti di status `failed` tanpa retry.
  6. **Grace Window Downtime 2 Jam:** Jika server sempat mati melewati `scheduled_at`:
     * Terlambat **`< 2 jam`**: tetap dijalankan normal oleh worker.
     * Terlambat **`>= 2 jam`**: target yang belum jalan ditandai `missed` (post induk menjadi `failed` dengan pesan error `MISSED_GRACE_WINDOW`) agar tidak spam konten basi; user tetap dapat menjadwalkan ulang atau menekan **Retry Failed Targets**.
  7. **Notifikasi & Log:** Setiap kegagalan permanen, `missed`, atau kegagalan *auto-refresh* token mencatat log detail di `publish_logs` dan mengirim peringatan ke **In-App Alert** serta **Telegram Bot / Discord Webhook** yang dikonfigurasi di Settings.

---

## 5. Spesifikasi Adapter Platform (X, Instagram, TikTok)

### 5.1 Kontrak Antarmuka Adapter (`PublisherAdapter`)
Setiap integrasi platform mengimplementasikan kontrak Go tunggal agar inti scheduler tetap agnostik terhadap API masing-masing platform:

* `Platform() string` — mengembalikan `x`, `instagram`, atau `tiktok`.
* `BuildAuthURL(state, codeChallenge string) string` & `ExchangeCode(ctx, code, codeVerifier string) (TokenSet, error)`.
* `RefreshToken(ctx, refreshToken string) (TokenSet, error)`.
* `ValidateDraft(target PostTarget, media []MediaAsset) []ValidationIssue`.
* `Publish(ctx, account SocialAccount, target PostTarget, media []MediaAsset) (PublishResult, error)` — mengembalikan `RemotePostID`, `RemoteURL`, atau error bertipe `TransientError` vs `PermanentError`.

> **Catatan Verifikasi Implementasi Adapter:** Endpoint spesifik terbaru per Desember 2026 untuk **X API v2 Media Upload** (menggantikan endpoint v1.1 lama) dan **Meta Instagram API with Instagram Login vs Facebook Login** wajib diverifikasi langsung terhadap dokumentasi resmi developer portal masing-masing pada saat implementasi milestone adapter (`M4`).

### 5.2 Matriks Batasan & Field Khusus Platform

| Parameter | X (Twitter) | Instagram (Business / Creator) | TikTok |
| :--- | :--- | :--- | :--- |
| **Syarat Akun / Mode MVP** | Akun X standar (Free tier API ~500 post/bulan) | Akun IG **Business/Creator**; di Dev Mode Meta bisa langsung auto-post ke akun **Tester** tanpa App Review | Content Posting API; di mode belum teraudit otomatis ke **Inbox/Draft** TikTok (`inbox_draft`); siap **Direct Post** jika lolos audit |
| **Syarat URL Media** | Upload byte via API (tidak wajib URL publik) | **Wajib HTTPS URL publik** agar server Meta dapat mengunduh gambar/video (`StorageProvider` R2/S3 atau domain HTTPS reverse proxy) | Direct upload biner chunked (`FILE_UPLOAD`) atau `PULL_FROM_URL` HTTPS |
| **Batas Caption / Title** | Maks **280 karakter** (bobot URL t.co dihitung 23 karakter) | Maks **2.200 karakter** | Maks **2.200 karakter** (Direct Post) / title caption opsional (Inbox) |
| **Batas Media MVP** | 0 media (teks saja), atau **1–4 gambar** (≤ 5 MB/gambar, JPG/PNG/WebP), atau **1 video** (≤ 512 MB, dibatasi sistem ≤ 500 MB, MP4) | **Wajib minimal 1 media**: 1 gambar (Single), **2–10 item** (Carousel, gambar ≤ 8 MB / video ≤ 100 MB), atau **1 video** (Reels ≤ 300 MB/batasan sistem) | **Wajib tepat 1 video** MP4/MOV (≤ 500 MB di sistem MVP, durasi sesuai izin creator info API) |
| **Field Khusus Composer** | Tidak ada (Caption + Media saja) | `share_to_feed` (boolean, default `true` untuk Reels), `alt_text` (string opsional per gambar), `thumb_offset` / `cover_url` (cover Reels) | `publish_mode` (`inbox_draft` default \| `direct_post`), `video_cover_timestamp_ms` (frame cover), `privacy_level` (`PUBLIC_TO_EVERYONE` \| `MUTUAL_FOLLOW_FRIENDS` \| `SELF_ONLY`), `allow_comment`, `allow_duet`, `allow_stitch` |
| **Alur Publish API** | Upload media (jika ada) → `POST /2/tweets` dengan `media_ids` | Buat Media Container (atau item containers + carousel parent) → **Poll status container `FINISHED`** → `media_publish` | Query `creator_info` (khusus Direct Post) → Init upload → Chunked upload → Poll status publish |
| **Klasifikasi Error** | `429`, `5xx`, timeout → **Transient**; `400`, `401`, `403`, duplikat konten → **Permanent** | `5xx`, timeout, rate limit code `4`/`17`/`32`, container belum siap → **Transient**; token invalid (`190`), media rasio/URL ditolak → **Permanent** | `429`, `5xx`, timeout → **Transient**; `access_token_invalid`, `scope_not_authorized`, `spam_risk` / pelanggaran parameter → **Permanent** |

### 5.3 Mock / Dry-Run Publisher Mode
Untuk pengujian lokal dan CI tanpa menyentuh akun sosmed asli, env `PUBLISHER_MODE=mock` mengaktifkan adapter tiruan yang:
* Menjalankan fungsi `ValidateDraft` asli (sehingga validasi batas karakter & media tetap teruji persis seperti produksi).
* Mendukung penanda uji di caption/judul (misal `[MOCK_TRANSIENT]`, `[MOCK_PERMANENT]`, `[MOCK_DELAY_3S]`) untuk mensimulasikan sukses, *partial failure* lintas platform, retry backoff 3×, dan penguncian state `publishing`.

---

## 6. Arsitektur Informasi, i18n & Pemetaan Design System

### 6.1 Peta Navigasi (5 Halaman Inti + Rute Auth)
Sidebar ramping di sisi kiri (`248px` di Desktop, dapat di-collapse; menjadi *slide-over drawer* di `<820px`):

1. **`/board`** — **Draft Board:** Kanban (`Idea`, `Drafting`, `Ready`, `Scheduled`, `Published/Issues`) & List toggle, filter akun/status, aksi cepat.
2. **`/calendar`** — **Content Calendar:** Grid Mingguan & Bulanan sesuai timezone workspace, drag-and-drop jadwal.
3. **`/composer`** (serta `/composer/:id`) — **Split-View Composer:** Editor `Base Draft`, tab override per target (X / IG / TikTok), picker media, dan panel preview kanan.
4. **`/media`** — **Media Library:** Grid aset visual, streaming uploader drag-and-drop, detail dimensi/ukuran, dan daftar jadwal yang memakai aset.
5. **`/settings`** — **Settings:** Tab *Akun Sosmed*, *Anggota Tim & Undangan* (khusus Owner), *Notifikasi Webhook* (Telegram/Discord), *Workspace* (Nama, Timezone, Export JSON), dan *Preferensi Pribadi* (Bahasa `ID/EN`, Tema `Dark/Light/System`).
* **Rute Auth:** `/login`, `/setup` (hanya aktif saat 0 user), `/invite/:token`.

*(Catatan UX: Tombol utama **"Buat Draf" / "New Draft"** di header/sidebar mengarah ke `/composer` dan menjadi satu-satunya tombol gradien `aura-pink → aura-orange`.)*

### 6.2 Strategi Multi-Bahasa (`i18n`: `id` Default & `en`)
* Menggunakan dictionary JSON statis di frontend (`src/i18n/id.json` dan `src/i18n/en.json`) dengan helper ringan ber-type safety—tanpa dependency berat.
* **Bahasa Default:** `id` (Bahasa Indonesia santai-profesional sesuai identitas DraftKuy, tetap memakai istilah media sosial standar seperti *Draft, Schedule, Reels, Carousel, Story, Hashtag*).
* **Bahasa Kedua:** `en` (English) untuk kesiapan tim campuran maupun fase SaaS.
* API backend mengembalikan **kode error terstruktur** (contoh: `VALIDATION_CAPTION_TOO_LONG`, `MEDIA_IN_USE_BY_SCHEDULE`, `MISSED_GRACE_WINDOW`) beserta parameter angka agar frontend menerjemahkan pesan secara konsisten ke `id` maupun `en`.

### 6.3 Pemetaan Design System (`DESIGN.md` — Dark Default + Light Mode Adaptif)
DraftKuy mengadopsi penuh jiwa editorial studio dari `DESIGN.md`: **kanvas netral agar foto/video konten yang menjadi pusat warna, tipografi serif kontras tinggi untuk headline emosional/halaman, tanpa drop shadow pada kartu, tepi *translucent hairline*, dan tombol serba `rounded-full`**.

#### A. Token Warna (CSS Variables `[data-theme="dark" | "light"]`)

| Token CSS | Dark Mode (Default — Setia `DESIGN.md`) | Light Mode (Adaptasi *Warm Gallery*) | Penggunaan |
| :--- | :--- | :--- | :--- |
| `--color-canvas` | `#101012` | `#FAF9F6` | Latar utama halaman & area kerja |
| `--color-frame` | `#000000` | `#F2F0EB` | App shell outer frame / top bar |
| `--color-surface` | `#18181B` | `#FFFFFF` | Kartu Kanban, sel kalender, panel composer |
| `--color-surface-raised` | `rgba(255,255,255,0.06)` | `rgba(20,20,22,0.04)` | Chip toolbar, tab non-aktif, hover baris |
| `--color-ink` | `#F5F3EE` *(Warm Ivory)* | `#141416` *(Warm Charcoal)* | Teks utama & judul konten |
| `--color-ink-soft` | `#C7C4BC` | `#3F3F46` | Subjudul & label sekunder |
| `--color-ink-muted` | `#8E8E98` | `#62626B` | Item sidebar non-aktif, metadata, placeholder |
| `--color-primary` | `#F5F3EE` *(Ivory Pill)* | `#141416` *(Charcoal Pill)* | Aksi utama ("Simpan", "Jadwalkan", item sidebar aktif) |
| `--color-on-primary` | `#101012` | `#FAF9F6` | Teks di atas `--color-primary` |
| `--color-hairline` | `rgba(255,255,255,0.12)` | `rgba(20,20,22,0.12)` | Border kartu & panel composer |
| `--color-hairline-soft` | `rgba(255,255,255,0.08)` | `rgba(20,20,22,0.07)` | Ghost pill, divider tabel, garis kalender |
| `--color-aura-pink` / `--color-aura-orange` | `#FF4D8D` → `#FF7A33` | `#FF4D8D` → `#FF7A33` | **Eksklusif** untuk 1 tombol CTA *"Buat Draf"* & aura latar sangat tipis |
| `--color-status-green` / `--color-tag-green` | `#34D399` / `rgba(52,211,153,0.14)` | `#0F8A5F` / `rgba(15,138,95,0.12)` | Status `posted`, koneksi `Active` |
| `--color-status-pink` / `--color-tag-pink` | `#FF5C93` / `rgba(255,92,147,0.15)` | `#D62865` / `rgba(214,40,101,0.11)` | Status `failed` / `partial_failed`, peringatan |

> **Aturan Khusus Light Mode:** Opasitas aura atmosfer latar di Light Mode diturunkan ke `0.08–0.14` (vs `0.18–0.25` di Dark Mode) agar latar `#FAF9F6` tetap bersih dan tidak tampak kotor.

#### B. Tipografi (Substitusi Font Gratis Sesuai `DESIGN.md`)
* **Display Serif (`Instrument Serif`, 300/400):** Hanya untuk judul halaman utama & angka statistik besar (`≥ 24px`, tracking rapat `-0.02em`, **tidak pernah di-bold** dan **tidak pernah dipakai di tombol**).
* **UI & Body Sans (`Inter Tight`, 400/500/600):** Seluruh label tombol, navigasi, kartu, editor caption, dan copy.
* **Monospace (`JetBrains Mono`, 400/500):** Jam tayang kalender, penghitung sisa karakter (`142/280`), durasi, dan kode log API.

#### C. Aturan Bentuk, Elevasi & Animasi (`motion/react`)
* **Bentuk:** Semua tombol aksi dan *badge* navigasi menggunakan `rounded-full`; kartu draf dan panel composer menggunakan radius `16px–20px` (`rounded-lg`/`rounded-xl`).
* **Elevasi:** Nol *drop shadow* berat pada kartu; kedalaman berasal dari perbedaan permukaan (`--color-canvas` vs `--color-surface`), batas `1px` `--color-hairline`, dan *backdrop blur* halus (`12px–16px`) pada modal/drawer.
* **Animasi (`motion/react`):**
  * *Page & Tab Transition:* Cross-fade + slide vertikal halus `120–180ms` (`cubic-bezier(0.22, 1, 0.36, 1)`).
  * *Layout Animation:* `layoutId` pada indikator tab aktif & transisi kartu saat filter Board berubah.
  * *Micro-interaction:* Tekan tombol `scale(0.98)`, munculnya toast alert dan slide drawer preview.
  * **Aksesibilitas:** Membungkus aplikasi dalam `<MotionConfig reducedMotion="user">` agar `prefers-reduced-motion` dihormati otomatis.

#### D. Responsivitas (`DESIGN.md` Breakpoints)
* **Desktop (`≥ 1240px`):** Sidebar `248px` terbuka, Split-View Composer 2 kolom penuh, Kanban horizontal & Calendar drag-and-drop penuh.
* **Laptop (`820px – 1239px`):** Sidebar dapat diciutkan menjadi ikon-only (`72px`), panel Composer menyesuaikan proporsi.
* **Mobile Browser (`< 820px`):** Sidebar menjadi drawer; Composer berubah menjadi tab **Editor | Preview**; Board & Calendar beralih ke tampilan list/hari tunggal dengan ubah status/jadwal via dropdown & *date-time picker* (tanpa drag sentuh).

---

## 7. Arsitektur Teknis, Skema Database & Kontrak API

### 7.1 Arsitektur Single-Binary & Stack Terbaru
Semua versi runtime dan pustaka dikunci ke rilis stabil per Desember 2026:
* **Backend:** **Go `1.27.5`** (`net/http` stdlib routing + middleware, `pgx/v5`, `goose` SQL migrations, `golang.org/x/crypto/argon2`, `aws-sdk-go-v2` untuk S3/R2, `go:embed` untuk membungkus build frontend).
* **Database:** **PostgreSQL 18 (`postgres:18-alpine`)**.
* **Frontend:** **React `19.3.x`** + **TypeScript** + **Vite `8.4.x`** (`pnpm 12.29.0`) + **Tailwind CSS `4.3.x`** + **Motion (`motion/react`)** + **TanStack Query** + **`@dnd-kit`**.

```mermaid
flowchart TB
    Browser["Browser Client (React 19 SPA)"]
    Proxy["Reverse Proxy HTTPS (Caddy / Nginx / CF Tunnel)"]
    subgraph App["Container: draftkuy (Go 1.27.5 Single Binary)"]
        Static["Embedded Frontend (go:embed dist)"]
        API["REST API (net/http + CSRF/Auth/RateLimit)"]
        Worker["In-Process Scheduler (Poll 30s + Token Refresh)"]
        Adapters["PublisherAdapters (X, Instagram, TikTok, Mock)"]
        Storage["StorageProvider (Local Disk / S3-R2)"]
    end
    DB[("Container: postgres:18-alpine")]
    ExtAPI["External Social APIs (X, Meta Graph, TikTok)"]
    Webhook["Alert Targets (Telegram Bot / Discord Webhook)"]

    Browser -->|HTTPS| Proxy
    Proxy -->|HTTP| Static
    Proxy -->|HTTP /api/v1| API
    API -->|pgx/v5| DB
    API --> Storage
    Worker -->|"FOR UPDATE SKIP LOCKED"| DB
    Worker --> Adapters
    Adapters --> Storage
    Adapters -->|HTTPS OAuth & Publish| ExtAPI
    Worker -->|HTTPS Alerts| Webhook
```

### 7.2 Struktur Direktori Target
```text
DraftKuy/
├── cmd/server/main.go            # Entrypoint: load config, migrate DB, start worker & HTTP server
├── internal/
│   ├── config/                   # Parsing env var & validasi ENCRYPTION_KEY
│   ├── db/migrations/            # File migrasi SQL goose (PostgreSQL 18)
│   ├── auth/                     # argon2id, session cookie, invite tokens, RBAC middleware
│   ├── storage/                  # StorageProvider interface (local.go, s3.go)
│   ├── publisher/                # PublisherAdapter interface, x/, instagram/, tiktok/, mock/
│   ├── validator/                # Validasi batas teks & media per platform
│   ├── scheduler/                # Worker polling 30s, retry backoff, grace window, token refresh
│   ├── notifier/                 # In-app notifications + Telegram/Discord webhook dispatcher
│   └── api/                      # HTTP handlers (/api/v1/*) & JSON backup exporter
├── web/                          # React 19 + Vite 8 + Tailwind 4 + Motion SPA
│   └── src/
│       ├── i18n/                 # id.json (default), en.json
│       ├── styles/               # DESIGN.md tokens (dark & light CSS variables)
│       ├── components/           # Shell, Sidebar, Pills, SplitComposer, Preview, Calendar
│       └── pages/                # Board, Calendar, Composer, Media, Settings, Auth
├── docs/PRD.md
├── Dockerfile                    # Multi-stage: node:26-alpine -> golang:1.27.5-alpine -> alpine
└── docker-compose.yml            # 2 services: draftkuy + postgres:18-alpine
```

### 7.3 Skema Database PostgreSQL 18

Seluruh tabel inti menyertakan `workspace_id UUID` untuk isolasi data dan kesiapan multi-tenant SaaS.

1. **`workspaces`**
   * `id` (UUID PK), `name` (TEXT), `slug` (TEXT UNIQUE), `timezone` (TEXT DEFAULT `'Asia/Jakarta'`), `default_locale` (TEXT DEFAULT `'id'`), `telegram_bot_token_enc` (BYTEA NULL), `telegram_chat_id` (TEXT NULL), `discord_webhook_url_enc` (BYTEA NULL), `created_at`, `updated_at`.
2. **`users`**
   * `id` (UUID PK), `workspace_id` (UUID FK → `workspaces`), `email` (TEXT UNIQUE), `name` (TEXT), `password_hash` (TEXT), `role` (TEXT CHECK `IN ('owner','member')`), `locale` (TEXT DEFAULT `'id'`), `theme` (TEXT DEFAULT `'dark'`), `is_active` (BOOLEAN DEFAULT `true`), `created_at`, `updated_at`.
3. **`sessions`**
   * `id` (UUID PK), `user_id` (UUID FK → `users`), `token_hash` (BYTEA UNIQUE), `expires_at` (TIMESTAMPTZ), `created_at`.
4. **`invitations`**
   * `id` (UUID PK), `workspace_id` (UUID FK → `workspaces`), `email` (TEXT NULL), `role` (TEXT DEFAULT `'member'`), `token_hash` (BYTEA UNIQUE), `invited_by` (UUID FK → `users`), `expires_at` (TIMESTAMPTZ), `accepted_at` (TIMESTAMPTZ NULL), `created_at`.
5. **`social_accounts`**
   * `id` (UUID PK), `workspace_id` (UUID FK → `workspaces`), `platform` (TEXT CHECK `IN ('x','instagram','tiktok')`), `external_account_id` (TEXT), `username` (TEXT), `display_name` (TEXT), `avatar_url` (TEXT NULL), `access_token_enc` (BYTEA), `refresh_token_enc` (BYTEA NULL), `token_expires_at` (TIMESTAMPTZ NULL), `health_status` (TEXT CHECK `IN ('active','expiring_soon','reconnect_required')`), `last_error` (TEXT NULL), `created_at`, `updated_at`.
   * *Constraint:* `UNIQUE (workspace_id, platform, external_account_id)`.
6. **`media_assets`**
   * `id` (UUID PK), `workspace_id` (UUID FK → `workspaces`), `uploaded_by` (UUID FK → `users`), `storage_driver` (TEXT CHECK `IN ('local','s3')`), `storage_key` (TEXT), `public_url` (TEXT NULL), `original_filename` (TEXT), `mime_type` (TEXT), `media_kind` (TEXT CHECK `IN ('image','video')`), `size_bytes` (BIGINT), `width` (INT NULL), `height` (INT NULL), `duration_ms` (INT NULL), `created_at`.
7. **`posts`**
   * `id` (UUID PK), `workspace_id` (UUID FK → `workspaces`), `author_id` (UUID FK → `users`), `title` (TEXT), `base_caption` (TEXT DEFAULT `''`), `status` (TEXT CHECK `IN ('idea','drafting','ready','scheduled','publishing','posted','partial_failed','failed')`), `scheduled_at` (TIMESTAMPTZ NULL), `published_at` (TIMESTAMPTZ NULL), `board_order` (INT DEFAULT `0`), `created_at`, `updated_at`.
   * *Index:* `(workspace_id, status, scheduled_at)`.
8. **`post_media`**
   * `post_id` (UUID FK → `posts` ON DELETE CASCADE), `media_id` (UUID FK → `media_assets` ON DELETE RESTRICT), `position` (INT), `alt_text` (TEXT NULL). PK `(post_id, media_id)`.
9. **`post_targets`**
   * `id` (UUID PK), `post_id` (UUID FK → `posts` ON DELETE CASCADE), `workspace_id` (UUID FK → `workspaces`), `social_account_id` (UUID FK → `social_accounts` ON DELETE RESTRICT), `caption_override` (TEXT NULL), `media_ids_override` (JSONB NULL), `platform_options` (JSONB DEFAULT `'{}'`), `status` (TEXT CHECK `IN ('pending','scheduled','publishing','posted','failed','missed')`), `attempt_count` (INT DEFAULT `0`), `next_attempt_at` (TIMESTAMPTZ NULL), `locked_at` (TIMESTAMPTZ NULL), `remote_post_id` (TEXT NULL), `remote_post_url` (TEXT NULL), `last_error_code` (TEXT NULL), `last_error_message` (TEXT NULL), `posted_at` (TIMESTAMPTZ NULL), `updated_at`.
   * *Constraint:* `UNIQUE (post_id, social_account_id)`.
   * *Index Partial Scheduler:* `CREATE INDEX idx_post_targets_due ON post_targets (next_attempt_at) WHERE status IN ('scheduled') AND next_attempt_at IS NOT NULL;`
10. **`publish_logs`**
    * `id` (UUID PK), `workspace_id` (UUID FK), `post_target_id` (UUID FK → `post_targets` ON DELETE CASCADE), `attempt_number` (INT), `outcome` (TEXT CHECK `IN ('success','transient_error','permanent_error','missed')`), `http_status` (INT NULL), `error_code` (TEXT NULL), `detail` (TEXT), `created_at`.
11. **`notifications`**
    * `id` (UUID PK), `workspace_id` (UUID FK), `kind` (TEXT CHECK `IN ('publish_failed','missed_schedule','token_expiring','token_reconnect_required')`), `title_key` (TEXT), `payload` (JSONB), `is_read` (BOOLEAN DEFAULT `false`), `created_at`.

### 7.4 State Machine Scheduler & Anti-Double-Post

```mermaid
stateDiagram-v2
    [*] --> pending : "Draf dibuat (idea/drafting/ready)"
    pending --> scheduled : "Jadwalkan / Publish Now"
    scheduled --> pending : "Batalkan jadwal (kembali ke ready)"
    scheduled --> missed : "Terlewat >= 2 jam saat server mati"
    scheduled --> publishing : "Worker lock (SKIP LOCKED)"
    publishing --> posted : "API sukses & remote_post_id tersimpan"
    publishing --> scheduled : "Error transient (attempt < 3, +1m/+5m/+15m)"
    publishing --> failed : "Error permanen atau attempt = 3"
    failed --> scheduled : "Manual Retry Failed Targets"
    missed --> scheduled : "Manual Retry / Jadwalkan ulang"
```

* **Pemulihan *Stale Lock*:** Jika proses Go mati mendadak saat `status = 'publishing'`, target yang `locked_at < NOW() - INTERVAL '10 minutes'` dikembalikan ke `failed` (atau `scheduled` bila belum tercatat eksekusi API) disertai peringatan agar tidak menggantung selamanya.
* **Rollup Status Induk (`posts.status`):** Dihitung otomatis dalam transaksi setiap kali ada perubahan status `post_targets` sesuai urutan prioritas berikut:
  1. Ada target berstatus `publishing` → `publishing`.
  2. Ada target berstatus `scheduled` (termasuk yang menunggu jadwal retry) → `scheduled`.
  3. Semua target berstatus `posted` → `posted`.
  4. Ada minimal 1 target `posted` dan sisanya `failed`/`missed` → `partial_failed`.
  5. Semua target berstatus `failed`/`missed` → `failed`.

### 7.5 Abstraksi Storage (`StorageProvider`)
* **`local`:** File disimpan di `DATA_DIR/media/<workspace_id>/<yyyy>/<mm>/<uuid>.<ext>` dan disajikan lewat endpoint `/media/files/...` (disarankan di belakang domain HTTPS jika dipakai untuk Instagram).
* **`s3` (Cloudflare R2 / AWS S3 / MinIO):** Upload streaming multipart lewat `aws-sdk-go-v2`; menghasilkan `public_url` HTTPS atau *presigned URL* berumur pendek (untuk Meta/TikTok mengunduh media secara langsung).

### 7.6 Ringkasan Kontrak REST API (`/api/v1`)
Semua endpoint (kecuali `/healthz`, `/api/v1/setup`, `/api/v1/auth/login`, `/api/v1/invites/:token/accept`, dan OAuth callbacks) wajib session valid dan scoped ke `workspace_id`.

| Group | Endpoint Utama | Catatan Perilaku |
| :--- | :--- | :--- |
| **Health & Setup** | `GET /healthz`, `GET /api/v1/setup/status`, `POST /api/v1/setup` | `/healthz` cek koneksi Postgres; `/setup` 403 setelah user pertama ada |
| **Auth & User** | `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`, `GET /api/v1/me`, `PATCH /api/v1/me/preferences` | Rate limit login; update `locale` (`id`/`en`) & `theme` (`dark`/`light`/`system`) |
| **Team (Owner)** | `GET /api/v1/team`, `POST /api/v1/team/invites`, `DELETE /api/v1/team/invites/:id`, `PATCH /api/v1/team/members/:id`, `POST /api/v1/invites/:token/accept` | Hanya `Owner` untuk manajemen tim & undangan |
| **Connections (Owner)** | `GET /api/v1/accounts`, `GET /api/v1/oauth/:platform/start`, `GET /api/v1/oauth/:platform/callback`, `POST /api/v1/accounts/:id/refresh`, `DELETE /api/v1/accounts/:id` | OAuth state cookie + PKCE; tolak hapus akun jika ada jadwal `scheduled`/`publishing` |
| **Media Library** | `GET /api/v1/media`, `POST /api/v1/media/upload`, `DELETE /api/v1/media/:id` | Streaming multipart; tolak `409` jika dipakai jadwal aktif |
| **Posts & Calendar** | `GET /api/v1/posts`, `POST /api/v1/posts`, `GET /api/v1/posts/:id`, `PATCH /api/v1/posts/:id`, `DELETE /api/v1/posts/:id`, `POST /api/v1/posts/:id/duplicate`, `POST /api/v1/posts/:id/schedule`, `POST /api/v1/posts/:id/publish-now`, `POST /api/v1/posts/:id/retry` | Filter query `?from=&to=&status=&account_id=`; tolak edit saat `publishing` (`409`); validasi per target saat `/schedule` & `/publish-now` (`422`) |
| **Alerts & Backup** | `GET /api/v1/notifications`, `POST /api/v1/notifications/read-all`, `GET /api/v1/workspace`, `PATCH /api/v1/workspace`, `POST /api/v1/workspace/test-webhook`, `GET /api/v1/workspace/export` | `PATCH /workspace` & `test-webhook` khusus `Owner`; `/export` hasilkan file JSON backup seluruh draf & metadata |

---

## 8. Non-Functional Requirements (NFR), Keamanan & Deployment

### 8.1 Performa & Sumber Daya
* **Idle Memory Footprint:** Binary Go target **< 50 MB RAM** saat idle; total konsumsi container `draftkuy` + `postgres:18-alpine` nyaman berjalan di VPS 1 GB RAM.
* **Streaming Upload:** Upload file besar hingga 500 MB mengalir langsung dari `multipart.Reader` ke disk/S3 tanpa `ParseMultipartForm` di RAM.
* **Ketepatan Jadwal:** Eksekusi jadwal reguler terjadi dalam rentang **0–30 detik** setelah `scheduled_at`.

### 8.2 Baseline Keamanan
1. **Password Hashing:** `argon2id` (`time=2, memory=64MB, threads=2`).
2. **Enkripsi Token At-Rest:** `AES-256-GCM` dengan 32-byte `ENCRYPTION_KEY` untuk `access_token`, `refresh_token`, token bot Telegram, dan URL webhook Discord. Aplikasi **gagal start (fail-fast)** jika `ENCRYPTION_KEY` tidak disetel atau panjangnya salah.
3. **CSRF & Cookie Hardening:** Cookie `HttpOnly`, `SameSite=Lax`, `Secure` (saat `APP_URL` HTTPS), ditambah pengecekan header `Origin` / `Referer` untuk semua request mutasi (`POST/PATCH/DELETE`).
4. **Rate Limiting Login:** Maksimal 10 percobaan gagal per IP/email dalam 15 menit (berbasis in-memory token bucket di binary Go).
5. **Upload Validation:** Inspeksi *magic bytes* file untuk memastikan tipe asli gambar/video, sanitasi nama file, dan batasan ketat ukuran maksimal di middleware `http.MaxBytesReader`.

### 8.3 Deployment Self-Hosted (`docker compose up -d`)
* **2 Container:** `draftkuy` (multi-stage build `node:26-alpine` → `golang:1.27.5-alpine` → `alpine` non-root user) + `postgres:18-alpine` dengan named volume `pgdata` dan `media_data`.
* **Reverse Proxy:** Berjalan di belakang Caddy, Nginx, atau Cloudflare Tunnel untuk terminasi HTTPS (wajib untuk OAuth callbacks dan public media Instagram).
* **Variabel Lingkungan Inti (`.env.example`):**
  * `APP_URL`, `PORT`, `DATABASE_URL`, `ENCRYPTION_KEY`
  * `STORAGE_DRIVER` (`local` \| `s3`), `DATA_DIR`, `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `S3_PUBLIC_BASE_URL`
  * `PUBLISHER_MODE` (`live` \| `mock`)
  * `X_CLIENT_ID`, `X_CLIENT_SECRET`, `META_APP_ID`, `META_APP_SECRET`, `TIKTOK_CLIENT_KEY`, `TIKTOK_CLIENT_SECRET`
* **Backup & Restore:** Data PostgreSQL dapat di-dump via `pg_dump`, folder `DATA_DIR` (jika mode lokal) di-snapshot via volume Docker, dan pengguna memiliki tombol **Export JSON** di Settings untuk arsip portabel seluruh draf & jadwal.

---

## 9. Strategi Testing, Matriks Risiko & Milestone Eksekusi

### 9.1 Strategi Pengujian MVP
1. **Unit Tests (Go):**
   * Validator caption & media per platform (X, IG, TikTok) termasuk batas karakter, jumlah item carousel, dan field wajib TikTok.
   * Kriptografi `AES-256-GCM` & hashing `argon2id`.
   * Logika kalkulasi backoff retry (`+1m, +5m, +15m`), grace window 2 jam, dan rollup status `partial_failed`.
2. **Integration Tests (PostgreSQL 18):**
   * Uji konkurensi worker `FOR UPDATE SKIP LOCKED` dengan beberapa goroutine paralel untuk membuktikan **0 double-post**.
   * Uji idempotensi retry saat 1 target sudah `posted` dan target lain `failed`.
   * Uji pemblokiran hapus aset media (`409`) saat terikat ke post `scheduled`.
3. **HTTP Adapter Tests:** `httptest.NewServer` memverifikasi pembentukan request, parsing `remote_post_id`, dan pemetaan error transient vs permanen untuk adapter X, Instagram, dan TikTok.
4. **End-to-End Smoke Test:** Menjalankan `docker compose up` dengan `PUBLISHER_MODE=mock` untuk memverifikasi `/setup` → upload media → buat draf + override → calendar drag-and-drop → `Publish Now` → simulasi `partial_failed` → `Retry Failed Targets` → webhook alert.

### 9.2 Matriks Risiko & Mitigasi

| Risiko | Dampak | Mitigasi di Desain |
| :--- | :--- | :--- |
| Meta Graph API menolak upload media dari `localhost` | Auto-post Instagram gagal saat development lokal | Gunakan `StorageProvider` Cloudflare R2/S3 (gratis 10GB) atau reverse proxy tunnel HTTPS; uji alur inti lewat `PUBLISHER_MODE=mock`. |
| TikTok menolak Direct Post sebelum app diaudit | Postingan TikTok terblokir di MVP | Default `publish_mode = inbox_draft` (langsung bekerja untuk akun developer/tim tanpa audit penuh), sambil tetap menyediakan opsi `direct_post` + field UX wajib. |
| Batas kuota Free tier X API (~500 post/bln) | Penjadwalan tim intensif terhenti jika kuota habis | Cocok untuk tim kecil 1–5 orang; tangkap `429`/quota error dengan pesan jelas di `publish_logs` & alert Webhook. |
| Perubahan endpoint API X v2 / Instagram Login 2026 | Implementasi adapter mismatch | Isolasi di balik `PublisherAdapter` & verifikasi dokumentasi live sebelum coding milestone `M4`. |
| Aura gradien `DESIGN.md` tampak kotor di Light Mode | UI Light Mode kehilangan kesan bersih | Turunkan opasitas aura di `[data-theme="light"]` (`0.08–0.14`) dan pertahankan permukaan kartu `#FFFFFF` + hairline gelap tipis. |
| Gangguan stream IPv6 di jaringan dev tertentu | Build/unduh toolchain terhenti saat dev lokal | Pastikan Dockerfile/CI memakai image base yang di-pin (`golang:1.27.5-alpine`, `node:26-alpine`) tanpa mengandalkan unduhan toolchain runtime. |

### 9.3 Milestone Eksekusi MVP
* **M1 — Fondasi & Auth:** Setup repo Go 1.27.5 + React 19/Vite 8/Tailwind 4, migrasi DB PostgreSQL 18, `/setup`, Login/Session, Invite Team, RBAC, i18n (`ID/EN`), dan Design Tokens Dark/Light (`DESIGN.md`).
* **M2 — Media Library & Core Post CRUD:** `StorageProvider` (`local` + `s3/r2`), streaming upload + validasi MIME, Media Library UI, Draft Board (Kanban & List), dan Split-View Composer (`Base Draft` + override + preview generik).
* **M3 — Calendar & Scheduler Core:** Content Calendar (Minggu/Bulan + drag-and-drop), worker `SKIP LOCKED`, `Publish Now`, retry 3×, grace window 2 jam, `Mock Publisher`, In-App Alert + Telegram/Discord Webhook.
* **M4 — Social Platform Adapters:** Integrasi OAuth + token encryption/auto-refresh + publisher untuk **X**, **Instagram**, dan **TikTok**, serta validator platform final.
* **M5 — Hardening, Backup & Packaging:** Export JSON, rate limit, security audit (CSRF/headers/non-root Docker), uji E2E Docker Compose, dan dokumentasi `README` cara setup OAuth & deploy.

---

## 10. Decision Log (Hasil Grilling Q1–Q21)

| ID | Keputusan Terkunci |
| :--- | :--- |
| **Q1** | Nama resmi **DraftKuy**; UI multi-bahasa sejak MVP (**Indonesia default**, + English). |
| **Q2** | Auth email+password (HTTP-only cookie), 2 role (`Owner`/`Member`), registrasi tertutup (`/setup` + invite link). |
| **Q3** | Format MVP: **X** (teks + maks 4 gambar / 1 video), **IG** (single, carousel maks 10, Reels), **TikTok** (video ke Inbox/Draft default + siap Direct Post). |
| **Q4** | `Base Draft` + override per target dengan 1 jadwal tayang bersama (+ tombol Duplicate 1 klik). |
| **Q5** | **PostgreSQL 18** + `StorageProvider` dual driver (`local` & `s3/r2`). |
| **Q6** | Kredensial Developer App di `.env`; token akun sosmed terenkripsi `AES-256-GCM` di PostgreSQL. |
| **Q7** | Validasi media ketat pra-jadwal tanpa auto-transcoding FFmpeg di server. |
| **Q8** | Tanpa approval lock di MVP; `Member` bisa langsung Schedule/Publish; `Owner` khusus koneksi, tim, & pengaturan workspace. |
| **Q9** | Status & idempotensi per-target; `partial_failed`; auto-retry maks 3× (`+1m/+5m/+15m`) khusus transient; tombol Retry Failed Targets manual. |
| **Q10** | Notifikasi gagal tayang & token H-7 via In-App Alert + Telegram Bot & Discord Webhook (tanpa SMTP di MVP). |
| **Q11** | Tombol `Publish Now` + grace window downtime **2 jam** (`<2j` tetap tayang, `>=2j` ditandai `missed`). |
| **Q12** | Multi-akun per platform dalam 1 workspace; timezone diatur per workspace (default `Asia/Jakarta`, DB UTC). |
| **Q13** | Streaming upload (gambar ≤20MB, video ≤500MB); blokir hapus aset media yang dipakai jadwal `scheduled`/`publishing`. |
| **Q14** | Base design system mengikuti `DESIGN.md` (5 halaman inti, animasi `motion/react` dengan `prefers-reduced-motion`). |
| **Q15** | Deploy `docker compose up -d` (2 container), `argon2id`, CSRF, rate-limit, `/healthz`, dan tombol Export JSON backup. |
| **Q16** | **Dark Mode default** setia pada `DESIGN.md` + adaptasi **Light Mode (*Warm Gallery*)** dengan substitusi font gratis (`Instrument Serif`, `Inter Tight`, `JetBrains Mono`). |
| **Q17** | Field ekstra platform MVP: IG (`share_to_feed`, `alt_text`, `thumb_offset`/`cover_url` Reels), TikTok (`publish_mode`, `video_cover_timestamp_ms`, `privacy_level`, `allow_comment/duet/stitch`), X (caption+media saja). |
| **Q18** | Siklus edit/batal/hapus: tombol **Batal** (*discard confirm*), `scheduled` bebas edit/**Batalkan Jadwal** ke `ready`, `publishing` terkunci, `posted` arsip *read-only* dengan hapus lokal saja. |
| **Q19** | Desktop-first drag-and-drop; Mobile `<820px` tetap fungsional dengan tab & dropdown/date-picker. |
| **Q20** | Wajib `Mock/Dry-Run Publisher`, unit/integration test Go untuk logika krusial, dan smoke test Docker Compose. |
| **Q21** | PRD tunggal komprehensif disimpan di `docs/PRD.md`. |
