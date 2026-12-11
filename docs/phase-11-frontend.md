# Rukuno Phase 11: Multi-Platform Frontend & Employee Self-Service

## 1. Approved Frontend Stack

Per Phase 1 architectural approval, the Rukuno frontend is built with **Flutter** targeting **Web, iOS, Android, macOS, Windows, and Linux** from a single codebase under `app/`.

## 2. Brand & Design System

- Product: `Rukuno`
- Tagline: `Harmony in Every Workplace.`
- Subtitle: `Bringing people, processes, and workplaces together.`
- Theme (`app/lib/theme/rukuno_theme.dart`): Material 3 enterprise palette (`#1F4E5F` primary, `#2E8B7D` accent, `#F7F9FA` surface, high-contrast neutral borders and typography).

## 3. Architecture & API Integration

- Centralized API Client (`app/lib/services/api_client.dart`):
  - Connects directly to Go `/api/v1` endpoints (zero mock data in production code).
  - Injects `Authorization: Bearer <access_token>` and `X-Company-ID` headers automatically.
  - Transparently rotates expired access tokens via `POST /api/v1/auth/refresh` on `401 Unauthorized` before retrying the original request.
  - Normalizes backend error envelopes into typed `ApiException`.
- Responsive Layout (`app/lib/screens/shell_screen.dart`):
  - Desktop/tablet (`>= 900px`): persistent 240px left sidebar.
  - Mobile (`< 900px`): collapsible navigation drawer.
  - Header with breadcrumbs, company switcher (`GET /api/v1/companies`), and sign-out confirmation.
  - Permission-aware navigation (`hasPermission(...)`) hiding unauthorized modules while relying on backend RBAC enforcement.
- Reusable Component Library (`app/lib/widgets/rukuno_components.dart`):
  - `RukunoStatusBadge`, `RukunoKpiCard`, `RukunoSearchBar`, `RukunoPaginationBar`, `RukunoLoadingState`, `RukunoEmptyState`, `RukunoErrorState`, `RukunoConfirmDialog`, `showRukunoToast`.

## 4. Portals Covered

- **HR Admin Portal**: Analytics Dashboard, Employee Directory (search + pagination), Attendance, Leave, Payroll & Slips, Recruitment, Expenses, Training.
- **Manager Portal**: Approval Inbox with real Approve/Reject actions (`POST /api/v1/approvals/{id}/approve|reject`).
- **Employee Self-Service (ESS)**: Check-in / Check-out, personal attendance history, leave applications, salary slips, and notification center.

## 5. Verification

- Run `flutter analyze` and `flutter test` inside `app/`.
