# Rukuno Phase 11: Multi-Platform Frontend & Employee Self-Service

## 1. Approved Frontend Stack

Per Phase 1 architectural approval, the Rukuno frontend is built with **Flutter** targeting **Web, iOS, Android, macOS, Windows, and Linux** from a single codebase under `app/`.

## 2. Brand & Design System

- Product: `Rukuno`
- Tagline: `Harmony in Every Workplace.`
- Subtitle: `Bringing people, processes, and workplaces together.`
- Material 3 uses the Phase 1 lavender canvas (`#F8F7FC`), white cards, indigo (`#1F1B4D`) and violet (`#7C5CFC`). Buttons use a darker violet (`#5539C6`) for text contrast.

## 3. Architecture & API Integration

- Centralized API Client (`app/lib/services/api_client.dart`):
  - Connects directly to Go `/api/v1` endpoints (zero mock data in production code).
  - Injects `Authorization: Bearer <access_token>` and `X-Company-ID` headers automatically.
  - Transparently rotates expired access tokens via `POST /api/v1/auth/refresh` on `401 Unauthorized` before retrying the original request.
  - Normalizes backend error envelopes into typed `ApiException`.
- Responsive Layout (`app/lib/screens/shell_screen.dart`):
  - Desktop/tablet (`>= 900px`): persistent 240px left sidebar.
  - Below 900 logical pixels: drawer with company selector and grouped navigation. The bottom bar adapts to permissions and text size. More opens the drawer and indicates pages outside the shortcuts.
  - The header shows the current page, notifications and account menu. Desktop includes the company switcher.
  - Resolve company permissions through scoped `GET /api/v1/auth/me`. Recreate the active view after company changes so cached rows from the previous scope are not displayed.
  - Permission-aware navigation (`hasPermission(...)`) hiding unauthorized modules while relying on backend RBAC enforcement.
- Reusable Component Library (`app/lib/widgets/rukuno_components.dart`):
  - `RukunoStatusBadge`, `RukunoKpiCard`, `RukunoSearchBar`, `RukunoPaginationBar`, `RukunoLoadingState`, `RukunoEmptyState` with optional retry, `showRukunoConfirmDialog`, `showRukunoToast`.
  - `record_list.dart`: scrollable tabs and lists, wrapped actions on small screens, refresh, and confirmation before payroll, claim and approval decisions.
  - `record_form.dart`: scrollable dialogs with field validation, date/time pickers and inline submission errors. Failed requests keep edits in the form.
  - Dashboard: two or four cards per row based on available content width. Only attendance and leave are scoped to the current year by the reports API. Other counts cover all matching records.

## 4. Portals Covered

- **HR Admin Portal**: Analytics Dashboard, Employee Directory (search + pagination), Attendance, Leave, Payroll & Slips, Recruitment, Expenses, Training.
- **Manager Portal**: Approval Inbox with real Approve/Reject actions (`POST /api/v1/approvals/{id}/approve|reject`).
- **Employee Self-Service (ESS)**: Check-in / Check-out, personal attendance history, leave applications, salary slips, and notification center.

## 5. Verification

- Run `flutter analyze` and `flutter test` inside `app/`. The widget suite exercises all menu destinations at 320, 390, 768 and 1280 logical pixels, plus role visibility, form errors and approval confirmation. These tests do not replace native device testing.
- For a same-origin web preview, use `flutter build web --dart-define=RUKUNO_API_URL=` and proxy `/api/` to the Go service.
