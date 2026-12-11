# RUKUNO Phase 2: Entity Relationship Diagrams (ERD)

All 12 business domains are modeled below using Mermaid ERDs with explicit cardinality (`||--o{` one-to-many, `}|--||` many-to-one, `||--o|` one-to-zero-or-one).

## 1. Cross-Domain Overview

```mermaid
erDiagram
    TENANTS ||--o{ COMPANIES : owns
    TENANTS ||--o{ USERS : authenticates
    COMPANIES ||--o{ EMPLOYEES : employs
    USERS ||--o| EMPLOYEES : linked_account
    EMPLOYEES ||--o{ ATTENDANCE_RECORDS : logs
    EMPLOYEES ||--o{ SHIFT_ASSIGNMENTS : scheduled
    EMPLOYEES ||--o{ LEAVE_APPLICATIONS : submits
    EMPLOYEES ||--o{ LEAVE_LEDGER_ENTRIES : tracks_balance
    EMPLOYEES ||--o{ SALARY_ASSIGNMENTS : compensated_by
    EMPLOYEES ||--o{ SALARY_SLIPS : paid_via
    EMPLOYEES ||--o{ PERFORMANCE_REVIEWS : evaluated_in
    EMPLOYEES ||--o{ EXPENSE_CLAIMS : claims
    JOB_OFFERS }o--o| EMPLOYEES : converts_to
    WORKFLOW_INSTANCES ||--o{ WORKFLOW_APPROVALS : routes
    USERS ||--o{ AUDIT_LOGS : audited_in
```

## 2. Domain A: Identity & Access Management

```mermaid
erDiagram
    TENANTS ||--o{ USERS : has
    TENANTS ||--o{ ROLES : defines
    ROLES ||--o{ ROLE_PERMISSIONS : grants
    PERMISSIONS ||--o{ ROLE_PERMISSIONS : assigned_to
    USERS ||--o{ USER_ROLES : holds
    ROLES ||--o{ USER_ROLES : granted_via
    COMPANIES ||--o{ USER_ROLES : scoped_to
    USERS ||--o{ USER_SESSIONS : opens
    USER_SESSIONS ||--o{ REFRESH_TOKENS : issues
    USERS ||--o{ REFRESH_TOKENS : owns
    USERS ||--o{ PASSWORD_RESET_TOKENS : requests
```

## 3. Domain B: Company & Organization

```mermaid
erDiagram
    TENANTS ||--o{ COMPANIES : has
    COMPANIES ||--o{ BRANCHES : operates
    BRANCHES ||--o{ WORK_LOCATIONS : contains
    COMPANIES ||--o{ DEPARTMENTS : organizes
    DEPARTMENTS ||--o{ DEPARTMENTS : parent_of
    COMPANIES ||--o{ DESIGNATIONS : defines
    COMPANIES ||--o{ EMPLOYMENT_TYPES : classifies
    COMPANIES ||--o{ EMPLOYEE_GRADES : tiers
    COMPANIES ||--o{ JOB_POSITIONS : budgets
    DEPARTMENTS ||--o{ JOB_POSITIONS : hosts
    DESIGNATIONS ||--o{ JOB_POSITIONS : maps_to
```

## 4. Domain C: Employee Management

```mermaid
erDiagram
    EMPLOYEES ||--o{ REPORTING_RELATIONSHIPS : reports_to
    EMPLOYEES ||--o{ EMPLOYEE_ADDRESSES : has
    EMPLOYEES ||--o{ EMPLOYEE_CONTACTS : has
    EMPLOYEES ||--o{ EMPLOYEE_DEPENDENTS : supports
    EMPLOYEES ||--o{ EMPLOYEE_EMERGENCY_CONTACTS : lists
    EMPLOYEES ||--o{ EMPLOYEE_DOCUMENTS : uploads
    EMPLOYEES ||--o{ EMPLOYEE_EDUCATIONS : completed
    EMPLOYEES ||--o{ EMPLOYEE_EXPERIENCES : worked
    EMPLOYEES ||--o{ EMPLOYEE_EMPLOYMENT_HISTORIES : effective_history
    EMPLOYEES ||--o{ EMPLOYEE_STATUS_HISTORIES : status_audit
    EMPLOYEES ||--o{ EMPLOYEE_TRANSFERS : transfers
    EMPLOYEES ||--o{ EMPLOYEE_DEVICES : assigned_device
    EMPLOYEES ||--o{ ONBOARDING_TASKS : completes
```

## 5. Domain D & E: Shift & Attendance Management

```mermaid
erDiagram
    SHIFTS ||--o{ SHIFT_SCHEDULE_DETAILS : included_in
    SHIFT_SCHEDULES ||--o{ SHIFT_SCHEDULE_DETAILS : defines
    SHIFTS ||--o{ SHIFT_ASSIGNMENTS : assigned
    SHIFT_SCHEDULES ||--o{ SHIFT_ASSIGNMENTS : assigned
    EMPLOYEES ||--o{ SHIFT_ASSIGNMENTS : works
    EMPLOYEES ||--o{ SHIFT_SWAP_REQUESTS : requests
    ATTENDANCE_POLICIES ||--o{ ATTENDANCE_POLICY_RULES : enforces
    ATTENDANCE_POLICIES ||--o{ ATTENDANCE_RECORDS : evaluates
    SHIFTS ||--o{ ATTENDANCE_RECORDS : anchors
    EMPLOYEES ||--o{ ATTENDANCE_RECORDS : daily_summary
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_CHECKINS : raw_punches
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_CORRECTIONS : corrected_by
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_EXCEPTIONS : flags
```

## 6. Domain F: Leave Management

```mermaid
erDiagram
    HOLIDAY_CALENDARS ||--o{ HOLIDAYS : contains
    LEAVE_POLICIES ||--o{ LEAVE_POLICY_RULES : configures
    LEAVE_TYPES ||--o{ LEAVE_POLICY_RULES : governed_by
    LEAVE_TYPES ||--o{ LEAVE_ALLOCATIONS : allocates
    LEAVE_TYPES ||--o{ LEAVE_APPLICATIONS : requested_as
    LEAVE_APPLICATIONS ||--o{ LEAVE_APPLICATION_DAYS : spans
    LEAVE_TYPES ||--o{ LEAVE_LEDGER_ENTRIES : recorded_in
    LEAVE_LEDGER_ENTRIES ||--o{ LEAVE_BALANCES : projects_to
```

## 7. Domain G: Workflow & Approval Engine

```mermaid
erDiagram
    WORKFLOWS ||--o{ WORKFLOW_VERSIONS : versions
    WORKFLOW_VERSIONS ||--o{ WORKFLOW_STEPS : defines
    WORKFLOW_VERSIONS ||--o{ WORKFLOW_CONDITIONS : evaluates
    WORKFLOW_VERSIONS ||--o{ WORKFLOW_INSTANCES : instantiates
    WORKFLOW_INSTANCES ||--o{ WORKFLOW_APPROVALS : assigns
    WORKFLOW_DELEGATIONS ||--o{ WORKFLOW_APPROVALS : delegates
    WORKFLOW_INSTANCES ||--o{ WORKFLOW_HISTORIES : audits
```

## 8. Domain H: Payroll & Compensation

```mermaid
erDiagram
    SALARY_STRUCTURES ||--o{ SALARY_STRUCTURE_COMPONENTS : composes
    SALARY_COMPONENTS ||--o{ SALARY_STRUCTURE_COMPONENTS : used_in
    SALARY_STRUCTURES ||--o{ SALARY_ASSIGNMENTS : assigned_via
    PAYROLL_PERIODS ||--o{ PAYROLL_RUNS : runs
    PAYROLL_RUNS ||--o{ PAYROLL_RUN_EMPLOYEES : processes
    PAYROLL_RUNS ||--o{ SALARY_SLIPS : generates
    SALARY_SLIPS ||--o{ SALARY_SLIP_COMPONENTS : itemizes
    PAYROLL_PERIODS ||--o{ PAYROLL_ADJUSTMENTS : adjusts
    TAX_CONFIGURATIONS ||--o{ SALARY_SLIPS : informs_snapshot
    BPJS_CONFIGURATIONS ||--o{ SALARY_SLIPS : informs_snapshot
```

## 9. Domain I, J, K, L: Recruitment, Performance, Expense, Notification & Audit

```mermaid
erDiagram
    JOB_REQUISITIONS ||--o{ JOB_OPENINGS : opens
    JOB_OPENINGS ||--o{ JOB_APPLICANTS : receives
    CANDIDATE_PROFILES ||--o{ JOB_APPLICANTS : applies_as
    JOB_APPLICANTS ||--o{ INTERVIEWS : attends
    INTERVIEWS ||--o{ INTERVIEW_FEEDBACK : rated_by
    JOB_APPLICANTS ||--o{ JOB_OFFERS : offered

    PERFORMANCE_CYCLES ||--o{ PERFORMANCE_GOALS : sets
    PERFORMANCE_CYCLES ||--o{ PERFORMANCE_REVIEWS : evaluates
    PERFORMANCE_RATINGS ||--o{ PERFORMANCE_REVIEWS : grades
    PERFORMANCE_REVIEWS ||--o{ PERFORMANCE_REVIEW_DETAILS : scores
    PERFORMANCE_REVIEWS ||--o{ PERFORMANCE_FEEDBACK : collects

    EXPENSE_CLAIMS ||--o{ EXPENSE_CLAIM_ITEMS : itemizes
    EXPENSE_CATEGORIES ||--o{ EXPENSE_CLAIM_ITEMS : categorizes
    EXPENSE_CLAIMS ||--o{ EXPENSE_ATTACHMENTS : attaches
    EXPENSE_CLAIMS ||--o| EXPENSE_REIMBURSEMENTS : paid_by

    USERS ||--o{ NOTIFICATIONS : receives
    USERS ||--o{ NOTIFICATION_PREFERENCES : configures
    USERS ||--o{ AUDIT_LOGS : triggers
```
