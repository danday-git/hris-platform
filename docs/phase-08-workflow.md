# Rukuno Phase 8: Workflow & Notification Engine

## Overview
The shared approval engine handles `leave_application`, `attendance_correction` and `expense_claim`. A published workflow links the request and applies the final decision in the same transaction. Payroll has separate submit, approve and finalize actions. Shift swaps, transfers and job requisitions cannot use the shared engine.

Before upgrading, review existing definitions. Replace any `department_head` steps with an explicit user or role, or use `direct_manager` only if that matches company policy. Review pending instances separately, since publishing a replacement does not migrate them.

## Architecture & Workflow Lifecycle Diagram

```mermaid
flowchart TD
    A[Create Workflow Definition + v1] --> B[Publish Version]
    B --> C[Start Workflow Instance]
    C --> D[Evaluate Step Conditions]
    D --> E[Resolve Approvers: Manager / Role / User]
    E --> F{Active Delegation?}
    F -- Yes --> G[Assign Delegate + Record delegation_id]
    F -- No --> H[Assign Primary Approver]
    G --> I[Dispatch In-App / Email Notification]
    H --> I
    I --> J{Approver Action - FOR UPDATE Lock}
    J -- Approve --> K{approval_mode == all?}
    K -- Pending Siblings --> I
    K -- Step Complete --> L{Next Matching Step?}
    L -- Yes --> E
    L -- No --> M[Instance Approved + History + Notify Requester]
    J -- Reject --> N[Instance Rejected + Skip Pending + Notify Requester]
    J -- Delegate --> O[Reassign Pending Approval + History]
```

## Key Design Decisions & Guarantees
1. **Immutable Workflow Versioning**: Creating a new version (`POST /api/v1/workflows/{id}/versions`) and publishing it (`POST /api/v1/workflows/{id}/publish`) never alters active or historical `workflow_instances`, because each instance pins its original `workflow_version_id`.
2. **Sequential, Parallel & Conditional Routing**:
   - Sequential steps execute in ascending `step_order`.
   - Parallel approvals use `approval_mode = 'all'` (every resolved approver on that step must approve) vs `approval_mode = 'any'` (first approval advances and skips siblings).
   - Conditional routing evaluates `workflow_conditions` (`eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `in`) against the submission payload.
3. **Concurrency-Safe Transactional Transitions**: Approval actions lock the target `workflow_approvals` row and its parent `workflow_instances` row via `SELECT ... FOR UPDATE` inside a single PostgreSQL transaction. Duplicate/concurrent approval attempts return `409 WORKFLOW_CONFLICT`.
4. **Strict Authorization & Delegation**: Only the `assigned_approver_id` may approve, reject, or delegate (`403 FORBIDDEN` otherwise). Both automatic time-bound delegations (`workflow_delegations`) and on-the-fly delegation (`POST /api/v1/approvals/{id}/delegate`) are recorded in `workflow_histories`.
5. **Event-Driven Notification Service**:
   - Channels: `in_app`, `email`, plus a `PushSender` interface prepared for future FCM/APNs push notifications.
   - Respects per-user `notification_preferences` and renders tenant `notification_templates` (`{{var}}`).
   - Retries transient external delivery errors with bounded backoff and records final status (`sent` or `failed`).

## REST Endpoints (`/api/v1`)
- `GET /workflows`, `POST /workflows`, `POST /workflows/{id}/versions`, `POST /workflows/{id}/publish`
- `GET /approvals/inbox` includes requester, dates, reason and applicable correction times or claim amount.
- `GET /approvals/delegates` lists company approvers. Delegating from an inbox row reassigns just that approval, not future requests. Review active delegations created on older releases before rollout.
- `POST /approvals/{id}/approve`, `POST /approvals/{id}/reject`, `POST /approvals/{id}/delegate`
- `GET /notifications`, `POST /notifications/{id}/read`

## Verification
Unit and PostgreSQL 17 integration tests (`internal/modules/workflow/phase8_test.go`) validate all 8 required scenarios:
1. Sequential multi-step approval.
2. Parallel approval (`approval_mode = 'all'`).
3. Conditional routing (`days > 3`).
4. Delegation (`POST /approvals/{id}/delegate`).
5. Unauthorized approval prevention (`403 FORBIDDEN`).
6. Concurrent approval attempts (4 goroutines -> exactly 1 `200 OK`, 3 `409 Conflict`).
7. Workflow version changes (existing instance stays on v1, new instance uses v2).
8. Notification retry mechanism (2 simulated transient SMTP failures -> succeeds on 3rd attempt with status `sent`).
