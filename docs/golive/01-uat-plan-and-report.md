# Rukuno Phase 13: User Acceptance Testing (UAT) Plan & Sign-Off Report

## 1. UAT Test Scenarios by Role
| ID | Role | Scenario | Expected Result | Actual Result | Sign-Off |
|---|---|---|---|---|---|
| UAT-01 | HR Administrator | Onboard employee, transfer department, promote, and verify employment history | Historical records preserved; PII masked for non-privileged roles | Pending stakeholder UAT execution | [ ] |
| UAT-02 | Manager | Review approval inbox, approve leave, reject invalid attendance correction, delegate while OOO | Transactional state update; audit log recorded; employee notified | Pending stakeholder UAT execution | [ ] |
| UAT-03 | Employee (ESS) | Check in/out, apply half-day & multi-day leave, submit expense claim, view finalized payslip | Balance updated via immutable ledger; payslip matches finalized run | Pending stakeholder UAT execution | [ ] |
| UAT-04 | Payroll Administrator | Configure effective-dated PPh 21 TER & BPJS caps, run calculation, recalculate, submit, approve, finalize | Finalized run immutable (409 on recalculation); JSONB snapshot reproducible | Pending stakeholder UAT execution | [ ] |
| UAT-05 | System Administrator | Provision company, assign RBAC roles, verify cross-company isolation, run backup & restore drill | Cross-company access blocked (403); backup restores cleanly | Pending stakeholder UAT execution | [ ] |

## 2. Stakeholder Approval Record
- HR Lead: ______________________ Date: __________ Status: PENDING
- Finance / Payroll Lead: ________ Date: __________ Status: PENDING
- IT / Security Lead: ____________ Date: __________ Status: PENDING
