# Phase 1: Discovery & Architecture - Modern Multi-Platform HRIS Platform

## 1. Executive Summary

Platform HRIS modern yang terinspirasi dari proses bisnis **ERPNext HRMS**, dibangun dengan arsitektur **Modular Monolith (Golang + PostgreSQL + Redis)** sebagai backend API yang *frontend-agnostic*, dipadukan dengan antarmuka **multi-platform (Web, iOS, Android, Desktop)** mengacu pada referensi desain **Peoplexio**.

Dokumen ini mencakup analisis domain ERPNext HRMS, keputusan arsitektur, strategi multi-platform, pemetaan dependensi modul, rancangan database tingkat tinggi, serta roadmap implementasi bertahap (Phase 1–6). **Belum ada kode implementasi yang ditulis sebelum dokumen ini direview dan disetujui.**

---

## 2. Analisis Desain Referensi (Peoplexio) & Strategi Multi-Platform

### 2.1 Pemetaan Visual & Widget Desain Peoplexio ke Domain HRIS

| Elemen Desain (Peoplexio) | Mapping Modul HRIS | Catatan Adaptasi |
|---|---|---|
| **Top Pill Nav** (`Dashboard`, `People`, `Hiring`, `Devices`, `Apps`, `Salary`, `Calendar`, `Reviews`) | Navigasi utama lintas modul + ikon agar jelas sebagai tombol interaktif | Desktop/Web: top pill bar; Mobile: bottom tab bar + drawer |
| **Header KPI Pills** (`Interviews 18%`, `Hired 24%`, `Project time 65%`, `Output 12%`) & Stat Counters (`Employees`, `Openings`, `Departments`) | `analytics`, `recruitment`, `organization`, `attendance` | Diambil dari endpoint agregasi dashboard (`/api/v1/dashboard/summary`) |
| **Employee Profile Card** + Accordions (`Pension contributions`, `Devices`, `Compensation Summary`, `Employee Benefits`) | `employee`, `payroll`, `ess` | Menampilkan ringkasan profil aktif, gaji/tunjangan (role-gated), BPJS/Pensiun, & perangkat kerja |
| **Hiring Progress Chart** (`24 Hires this month`, `+20%`) | `recruitment` | Grafik bar mingguan/bulanan dari pipeline rekrutmen |
| **Time Tracker Widget** (`02:35 Work Time`, Play/Pause/Check-in) | `attendance` | Terhubung langsung ke `/api/v1/attendance/check-in` & `check-out` |
| **Weekly Calendar Timeline** | `attendance`, `leave`, `recruitment` | Menampilkan jadwal shift, cuti tim, interview, & sesi onboarding |
| **Onboarding Progress & Task List** (`18%`, `2/8`, dark navy card) | `employee` (Lifecycle & Onboarding) | Checklist interaktif karyawan baru (Welcome Kit, Meeting, Policy Review, dll.) |

**Design Tokens (Peoplexio Aesthetic):**
- Canvas background: soft warm-lavender tint (`#F8F7FC`)
- Surface card: `#FFFFFF` dengan radius besar (`24px`) dan shadow lembut
- Dark accent card: Deep Indigo (`#1F1B4D`)
- Primary brand accent: Vibrant Violet (`#7C5CFC`)
- Warm highlight accent: Soft Cream/Peach (`#FFF3D6`)
- Typography: Sans-serif modern (`Plus Jakarta Sans` / `Inter`), angka *tabular-nums*

### 2.2 Pilihan Stack Frontend Multi-Platform

Backend tetap 100% RESTful API (*frontend-agnostic*). Untuk klien multi-platform (Web, iOS, Android, Desktop):

| Opsi | Target Platform | Kelebihan | Kekurangan | Rekomendasi |
|---|---|---|---|---|
| **A. Flutter (Dart)** | Web, iOS, Android, macOS, Windows, Linux | 1 codebase penuh; rendering konsisten & presisi untuk UI custom (ring time tracker, pill nav, dark card); performa native di mobile untuk ESS (absensi GPS, push notif) | Bahasa berbeda dari stack JS/TS; bundle web awal lebih besar untuk halaman publik (tidak masalah untuk app HRIS internal) | **Direkomendasikan** jika prioritas utama adalah parity native di Mobile + Desktop + Web dari 1 codebase |
| **B. Next.js (Web) + Expo / React Native (Mobile)** | Web, iOS, Android (+ Electron/Tauri untuk Desktop) | Ekosistem TS kuat, UI web super cepat & responsif, mudah berbagi types/API client dari OpenAPI | 2 layer UI berbeda (Web vs RN) kecuali pakai Tamagui/NativeWind yang menambah kompleksitas | Cocok jika tim dominan TypeScript dan Web adalah kanal utama |
| **C. React/Vite (PWA) + Capacitor (Mobile) + Tauri (Desktop)** | Web, iOS, Android, macOS, Windows, Linux | 1 codebase web (Tailwind CSS), paling cepat dibangun & di-preview langsung | Mobile berjalan di WebView (bukan native rendering penuh) | Cocok jika ingin waktu delivery tercepat |

---

## 3. Analisis ERPNext HRMS: Adopt, Adapt, Exclude

| Kategori | Fitur / Modul | Alasan & Pendekatan |
|---|---|---|
| **ADOPT** | Organization (Company, Branch, Department, Designation, Grade, Employment Type, Reporting Hierarchy) | Fondasi struktur perusahaan & kontrol akses data |
| **ADOPT** | Employee Master & Lifecycle (Profile, Documents, Dependents, Emergency Contacts, Transfer, Promotion, Resignation, Termination, Status History) | Proses inti HR dengan rekam jejak historis yang tidak boleh hilang |
| **ADOPT** | Attendance (Check-in/out, Shift, Shift Assignment, Policy, Late/Early/Overtime, Correction Request) | Evaluasi kehadiran otomatis berdasarkan shift & policy |
| **ADOPT** | Leave (Types, Policy, Allocation, Accrual, Carry Forward, Encashment, Holiday Calendar, Application) | Mengadopsi model **Leave Ledger** (credit/debit) agar saldo 100% auditable |
| **ADOPT** | Recruitment (Requisition → Opening → Applicant → Interview → Offer → Convert to Employee) | Alur end-to-end hingga konversi otomatis ke master Employee |
| **ADOPT** | Payroll (Salary Structure, Components, Assignment, Payroll Entry, Salary Slip) | Perhitungan deterministik & dapat diaudit ulang |
| **ADOPT** | Performance (KPI, Goals, Appraisal, Feedback), Expense Claims, ESS, Reports & Analytics | Melengkapi siklus HR end-to-end |
| **ADAPT** | **Payroll Indonesia (PPh 21 TER, BPJS Kesehatan & Ketenagakerjaan, THR)** | ERPNext bersifat generik; kita buat aturan pajak/BPJS/THR berbasis konfigurasi tabel tarif (bukan hardcoded) |
| **ADAPT** | **Onboarding Checklist & Employee Devices** | Ditambahkan ringan di modul `employee` agar widget desain Peoplexio (`Onboarding Task`, `Devices`) didukung data nyata |
| **ADAPT** | **Workflow & Approval Engine** | Mengganti Frappe DocType scripting dengan state-machine deklaratif di PostgreSQL (multi-level, kondisional, delegasi, riwayat) |
| **EXCLUDE** | Full Accounting / General Ledger / Chart of Accounts | Di luar scope HRIS; diganti dengan **Payroll Journal Export** (CSV/JSON/Webhook) ke sistem akuntansi eksternal |
| **EXCLUDE** | Driver hardware mesin absensi biometrik di core API | Diintegrasikan via endpoint webhook/sync adapter terpisah agar core tetap bersih |
| **EXCLUDE** | Dynamic runtime DocType builder (ala Frappe), Fleet, LMS | Menghindari over-engineering; schema tetap strongly-typed di Go + PostgreSQL |

---

## 4. Keputusan Arsitektur & Technology Stack

### 4.1 Arsitektur: Modular Monolith (Clean Architecture + DDD)

Setiap domain bisnis adalah **bounded context** independen di `internal/modules/<module>/` dengan 4 layer internal:
- `domain/` - Entity, Value Object, Domain Errors, Repository interfaces, Domain Events.
- `application/` - Use cases / Service layer, DTOs, Transaction orchestration.
- `infrastructure/` - Implementasi PostgreSQL (`sqlc`), Redis, external adapters.
- `interfaces/http/` - REST handlers, request validation, response mapping.

**Aturan Batas Modul (Module Boundary Rules):**
1. Modul **dilarang** melakukan query langsung ke tabel database milik modul lain.
2. Komunikasi sinkron lintas modul hanya melalui *public Go interface* (facade/port) yang diekspos modul tujuan.
3. Komunikasi asinkron menggunakan **Domain Events** (in-process event bus + Outbox pattern untuk event kritikal seperti `EmployeeTerminated`, `OfferAccepted`, `PayrollSubmitted`), sehingga siap dipecah ke microservices bila suatu saat diperlukan.

### 4.2 Evaluasi ORM / Database Access: `sqlc` vs `GORM`

| Kriteria | `sqlc` + `pgx/v5` | `GORM` |
|---|---|---|
| **Type Safety** | Compile-time dari query SQL asli | Runtime (rawan salah nama kolom/relasi) |
| **Performa & Kontrol SQL** | Nol refleksi; dukungan penuh CTE, window function, `FOR UPDATE`, partial unique index | Overhead refleksi; query kompleks (payroll/laporan) sering tetap pakai raw SQL |
| **Transaksi & Concurrency** | Eksplisit dengan `pgx.Tx` | Tersembunyi di balik callback/hooks |
| **Maintainability HRIS** | Query eksplisit & mudah diaudit (krusial untuk payroll & leave ledger) | Rawan N+1 query dan side-effect hook |

**Keputusan: Menggunakan `sqlc` + `pgx/v5` (`pgxpool`).**

### 4.3 Ringkasan Stack Teknologi

- **Backend**: Go 1.23+, HTTP Router `go-chi/chi/v5`, Validator `go-playground/validator/v10`
- **Database**: PostgreSQL 17, UUIDv7 (time-ordered UUID untuk performa indeks B-tree), migrasi `golang-migrate`
- **Cache & Queue**: Redis 7 + `hibiken/asynq` (batch payroll, generate PDF payslip, accrual cuti terjadwal, notifikasi)
- **Auth & Security**: JWT Access Token (15 menit) + Refresh Token Rotation (disimpan ter-hash di DB dengan deteksi reuse), Argon2id password hashing, RBAC + Permission + Data Scope (`self`, `department`, `branch`, `company`), Redis rate limiter, Audit Log immutable
- **Logging**: `rs/zerolog` (structured JSON + `request_id` context propagation)
- **API Docs**: OpenAPI 3.1 (`api/openapi/openapi.yaml`) + Swagger UI / Scalar
- **Containerization**: Docker multi-stage build + Docker Compose (API, Worker, PostgreSQL, Redis)

### 4.4 Analisis Trade-Off Multi-Tenancy & Multi-Company

| Strategi | Kelebihan | Kekurangan |
|---|---|---|
| **Shared DB, Shared Schema (`tenant_id` + `company_id` + PostgreSQL RLS)** *(Dipilih)* | Biaya operasional rendah, migrasi 1 kali, mudah mendukung holding dengan banyak anak perusahaan (`companies`) dalam 1 tenant | Memerlukan disiplin query scoping (dimitigasi dengan PostgreSQL Row-Level Security + middleware context) |
| Schema-per-tenant | Isolasi logis lebih kuat | Migrasi lambat saat ratusan tenant, connection pool fragmentasi |
| Database-per-tenant | Isolasi fisik penuh | Biaya infrastruktur & manajemen tinggi; cocok hanya sebagai tier enterprise di masa depan |

**Keputusan:** Gunakan **Shared DB, Shared Schema** dengan `tenant_id` + `company_id` pada semua entitas bisnis, diperkuat **PostgreSQL RLS** dan pengujian otomatis untuk mencegah kebocoran data lintas tenant/company.

---

## 5. Pemetaan Dependensi Antar Modul

```mermaid
graph TD
    Platform[Platform: Auth, RBAC, Audit, Cache, Queue, Notification]
    Workflow[Workflow & Approval Engine]
    Org[Organization Management]
    Emp[Employee Management + Onboarding & Devices]
    Att[Attendance Management]
    Leave[Leave Management]
    Rec[Recruitment Management]
    Pay[Payroll Management]
    Perf[Performance Management]
    Exp[Expense Management]
    ESS[Employee Self-Service]
    Analytics[Reports & Analytics]

    Org --> Platform
    Workflow --> Platform
    Emp --> Org
    Emp --> Workflow
    Rec --> Org
    Rec -.->|OfferAccepted event| Emp
    Att --> Emp
    Att --> Workflow
    Leave --> Emp
    Leave --> Workflow
    Pay --> Emp
    Pay --> Att
    Pay --> Leave
    Pay --> Workflow
    Perf --> Emp
    Perf --> Workflow
    Exp --> Emp
    Exp --> Workflow
    ESS --> Emp
    ESS --> Att
    ESS --> Leave
    ESS --> Pay
    ESS --> Exp
    Analytics -.->|Read-only queries| Org
    Analytics -.-> Emp
    Analytics -.-> Rec
    Analytics -.-> Att
    Analytics -.-> Leave
    Analytics -.-> Pay
    Analytics -.-> Perf
```

**Prinsip anti-siklus:** Tidak ada ketergantungan melingkar (*circular dependency*). Contoh: `recruitment` tidak mengimpor repository `employee`; saat kandidat menerima offer, `recruitment` menerbitkan event `OfferAccepted` atau memanggil interface `EmployeeOnboardingPort`.

---

## 6. Rancangan Database Tingkat Tinggi (ERD Overview)

Setiap tabel bisnis menerapkan:
- Primary Key `UUID` (UUIDv7)
- Kolom audit standar: `created_at`, `updated_at`, `created_by`, `updated_by`
- Soft delete `deleted_at` hanya pada master data yang membutuhkannya (dengan *partial unique index* `WHERE deleted_at IS NULL`); tabel transaksi/ledger (`leave_ledger`, `salary_slips`, `audit_logs`) bersifat *append-only* / immutable.
- Operasi kritikal (pengajuan & approval cuti, proses payroll, mutasi/terminasi karyawan) wajib berjalan dalam satu transaksi DB (`pgx.Tx`).

```mermaid
erDiagram
    TENANTS ||--o{ COMPANIES : has
    COMPANIES ||--o{ BRANCHES : has
    COMPANIES ||--o{ DEPARTMENTS : has
    COMPANIES ||--o{ DESIGNATIONS : has
    COMPANIES ||--o{ EMPLOYEES : employs
    DEPARTMENTS ||--o{ EMPLOYEES : contains
    EMPLOYEES ||--o{ EMPLOYEE_STATUS_HISTORY : tracks
    EMPLOYEES ||--o{ EMPLOYEE_DOCUMENTS : owns
    EMPLOYEES ||--o{ EMPLOYEE_DEVICES : assigned
    EMPLOYEES ||--o{ ONBOARDING_TASKS : completes

    SHIFTS ||--o{ SHIFT_ASSIGNMENTS : scheduled
    EMPLOYEES ||--o{ SHIFT_ASSIGNMENTS : assigned
    EMPLOYEES ||--o{ ATTENDANCE_RECORDS : logs

    LEAVE_TYPES ||--o{ LEAVE_LEDGER : records
    EMPLOYEES ||--o{ LEAVE_LEDGER : has_balance
    EMPLOYEES ||--o{ LEAVE_APPLICATIONS : submits

    SALARY_STRUCTURES ||--o{ SALARY_ASSIGNMENTS : uses
    EMPLOYEES ||--o{ SALARY_ASSIGNMENTS : assigned
    PAYROLL_ENTRIES ||--o{ SALARY_SLIPS : generates
    EMPLOYEES ||--o{ SALARY_SLIPS : receives

    JOB_OPENINGS ||--o{ JOB_APPLICANTS : receives
    JOB_APPLICANTS ||--o{ INTERVIEWS : attends
    JOB_APPLICANTS ||--o| JOB_OFFERS : offered

    WORKFLOW_DEFINITIONS ||--o{ APPROVAL_REQUESTS : instantiates
    APPROVAL_REQUESTS ||--o{ APPROVAL_STEPS : tracks
```

*(Skema detail per kolom, constraint, indeks, dan file migrasi SQL akan disusun di **Phase 2** setelah Phase 1 disetujui.)*

---

## 7. Asumsi Kebijakan HR yang Perlu Dikonfirmasi

Agar tidak ada aturan bisnis yang di-hardcode secara keliru, asumsi berikut didokumentasikan untuk direview:
1. **PPh 21**: Menggunakan skema **TER (Tarif Efektif Rata-Rata) PP 58/2023** untuk masa Januari–November dan perhitungan progresif Pasal 17 di masa Desember, dengan tabel tarif disimpan di database agar mudah diperbarui.
2. **BPJS**: Mendukung konfigurasi persentase iuran perusahaan & karyawan (JHT, JKK, JKM, JP, BPJS Kesehatan) serta batas atas upah (*cap*) yang dapat diubah lewat tabel konfigurasi.
3. **THR**: Dihitung proporsional (`masa_kerja_bulan / 12 × upah_tetap`) untuk masa kerja < 12 bulan, dan `1 × upah_tetap` untuk ≥ 12 bulan (dapat dikonfigurasi per perusahaan).
4. **Leave Balance**: Dihitung dari agregasi `leave_ledger`; saldo negatif hanya diizinkan jika `leave_type.allow_negative_balance = true`.
5. **Timezone**: Semua timestamp disimpan dalam UTC (`TIMESTAMPTZ`), evaluasi shift/absensi menggunakan timezone masing-masing `branch` / `work_location` (default `Asia/Jakarta` / WIB).

---

## 8. Roadmap Implementasi (Phase 1–6)

| Fase | Ruang Lingkup | Deliverable Utama |
|---|---|---|
| **Phase 1** *(Saat ini)* | Discovery & Architecture | Analisis ERPNext HRMS, keputusan stack & multi-platform, pemetaan modul, ERD overview, roadmap |
| **Phase 2** | Database Design | Spesifikasi modul lengkap, ERD detail, migrasi SQL `golang-migrate`, indeks & constraint, konfigurasi `sqlc` |
| **Phase 3** | Core Foundation + UI Shell | Scaffold repo Go, config env, Postgres + Redis + Docker Compose, Auth (JWT + refresh rotation + RBAC), Middleware, OpenAPI, serta **UI Shell multi-platform bergaya Peoplexio** |
| **Phase 4** | Core HR Modules | Organization, Employee (+ Onboarding & Devices), Attendance (+ Time Tracker), Leave, Workflow & Approval Engine + integrasi UI |
| **Phase 5** | Advanced HR Modules | Recruitment (+ Hiring Progress), Payroll (PPh 21, BPJS, THR, Payslip PDF), Performance, Expense, ESS, Reports & Analytics + integrasi UI penuh |
| **Phase 6** | Testing & Optimization | Unit & integration tests, security & RBAC tests, load/query optimization, verifikasi build multi-platform |

---

## 9. Keputusan yang Dibutuhkan Sebelum Lanjut ke Phase 2

1. **Stack Multi-Platform Frontend**: Pilih **Flutter** (direkomendasikan - 1 codebase native Web/iOS/Android/Desktop), **Next.js + Expo**, atau **React PWA + Capacitor/Tauri**?
2. **Repository**: Apakah kita buat repository baru (mis. `hris-platform`) atau pakai repo yang sudah ada?
3. **Konfirmasi Asumsi & Scope**: Apakah ada penyesuaian pada asumsi kebijakan HR Indonesia (PPh 21 TER, BPJS, THR) atau prioritas modul sebelum masuk ke **Phase 2 (Database Design & Migrations)**?
