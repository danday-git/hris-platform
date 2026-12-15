# Rukuno Phase 11: Multi-Platform Frontend & Employee Self-Service

## 1. Approved Frontend Stack

Per Phase 1 architectural approval, the Rukuno frontend is built with **Flutter** targeting **Web, iOS, Android, macOS, Windows, and Linux** from a single codebase under `app/`.

## 2. Brand & Design System

- Product: `Rukuno`
- Tagline: `Harmony in Every Workplace.`
- Subtitle: `Bringing people, processes, and workplaces together.`
- Material 3 uses a pale blue canvas (`#F4F8FD`), white cards, navy (`#0D2C50`) and blue (`#126BE0`). Buttons use a darker blue (`#0B5BCC`) for text contrast.

### Language and regional formats

- The globe on the login page and in the signed-in header switches between English, Indonesian, Simplified Chinese, Japanese and Spanish. The first visit follows the device language, with English as the fallback. An explicit choice is stored locally under `rukuno.language`, independently of the session.
- `app/lib/language.dart` resolves English UI keys against `app/lib/translations.dart`. Translate display labels only. Navigation keys, permissions, status codes, API values and form payloads stay unchanged. User-entered text and server messages without a local translation remain in their original language.
- Flutter localizes date and time pickers. The client formats calendar labels, record dates and monetary separators for display without converting currencies or changing payroll rules. Form values retain the API's ISO dates and 24-hour times.

## 3. Architecture & API Integration

- Centralized API Client (`app/lib/services/api_client.dart`):
  - Connects directly to Go `/api/v1` endpoints (zero mock data in production code).
  - Injects `Authorization: Bearer <access_token>` and `X-Company-ID` headers automatically.
  - Transparently rotates expired access tokens via `POST /api/v1/auth/refresh` on `401 Unauthorized` before retrying the original request.
  - Normalizes backend error envelopes into typed `ApiException`.
- Responsive Layout (`app/lib/screens/shell_screen.dart`):
  - Desktop/tablet (`>= 900px`): rounded top navigation sized to the available space and actual label widths. More opens the grouped module drawer. The building icon switches company.
  - Narrow layouts and large text: company selector in the drawer, bottom bar adapted to permissions and text size. Notifications and account controls stay in the header.
  - Resolve company permissions through scoped `GET /api/v1/auth/me`. Recreate the active view after company changes so cached rows from the previous scope are not displayed.
  - Permission-aware navigation (`hasPermission(...)`) hiding unauthorized modules while relying on backend RBAC enforcement.
- Reusable Component Library (`app/lib/widgets/rukuno_components.dart`):
  - `RukunoStatusBadge`, `RukunoKpiCard`, `RukunoSearchBar`, `RukunoPaginationBar`, `RukunoLoadingState`, `RukunoEmptyState` with optional retry, `showRukunoConfirmDialog`, `showRukunoToast`.
  - `record_list.dart`: scrollable tabs and lists, wrapped actions on small screens, refresh, and confirmation before payroll, claim and approval decisions.
  - `record_form.dart`: scrollable dialogs with field validation, date/time pickers and inline submission errors. Failed requests keep edits in the form.
  - Dashboard: wide layouts group the profile and summaries on the left, hiring and personal attendance in the middle, and workforce status and onboarding on the right. Narrow layouts stack the panels. Plus Jakarta Sans is bundled locally under the SIL Open Font License.

### Dashboard sources and limitations

- Accounts with `reports:read` see the company dashboard. Without it, a linked employee with `attendance:read` gets a personal home instead. It loads only the employee's week, not company reports, recruitment, onboarding or department totals. Mobile puts time and calendar first. Other accounts still start on their first permitted module.
- Dashboard selection does not grant permissions or change the data scope of linked modules. A company payroll permission is not a personal payslip permission.
- The signed-in name and company appear on an illustrated workspace cover. It is not an employee photograph. No compensation is displayed on the cover.
- `GET /api/v1/reports/overview` provides aggregate counts with `reports:read`. Attendance and leave use the current UTC year. Hiring shows current stages, not transitions or monthly trends. Review groups screening, interview and technical stages. Rejected and withdrawn applications are included only in the application total.
- Department and job counts use the authorized list endpoints. The job API returns the latest 50 postings across statuses; the counter displays `50+` at the limit and omits that bar rather than treating a capped list as an exact total.
- The onboarding panel opens profiles of up to four employees returned by `GET /api/v1/employees?status=onboarding`. This is not a task checklist. If there are none or the viewer lacks directory access, use authorized shortcuts. The status bar shows the share of employees by status, not task completion.
- A linked employee with attendance read access sees their records for the selected Monday to Sunday week, filtered by `employee_id`, `from_date` and `to_date`. Punch times are shown in device local time; the work date comes from the server. The dial tracks minutes within the hour. An open punch today shows elapsed time since check-in, not payroll hours. Completed records use `worked_minutes`. Attendance opens the existing punch controls.
- Optional data failures do not block the overview. Unavailable counters are omitted and refresh retries the requests. No sample series, synthetic appointments or pending feature cards are rendered.

## 4. Portals Covered

- **HR:** Open a position, add an applicant, change stage, schedule an interview, issue an offer and record acceptance on hire. Create goals and reviews within a cycle. Create training sessions, enroll employees and record completion. Employee pickers require directory read access.
- **Payroll:** Set up components and fixed-amount structures, assign salaries, enter approved TER and BPJS rules, create periods and adjustments, then calculate, submit, approve and finalize a run. Do not enter placeholder statutory rates for real employees.
- **Managers:** Review request details, approve, reject or delegate one pending approval. Linked claims are decided in the inbox, not on the claims tab.
- **Employees:** Punch in/out, request a correction with at least one time, submit leave or save a draft, select a half-day period and reference an existing supporting document. Enter one expense item per claim from Flutter, then submit the draft. Use page controls to reach older attendance, leave, claims, notifications and payslips.

Location is requested only when the attendance policy requires it. Confirm the prompt and allow foreground location. Web requires HTTPS or localhost. A missing fix, denied permission or unsupported device does not bypass the geofence. Use the correction process if necessary. Verify device permissions on each target platform before pilot use.

## 5. Verification

- Run `flutter analyze` and `flutter test` inside `app/`. The widget suite exercises all menu destinations at 320, 390, 768 and 1280 logical pixels, plus role visibility, form errors and approval confirmation. These tests do not replace native device testing.
- For a same-origin web preview, use `flutter build web --dart-define=RUKUNO_API_URL=` and proxy `/api/` to the Go service.
