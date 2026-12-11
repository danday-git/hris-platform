# Rukuno Production Go-Live Checklist & Hypercare

## 1. Go-Live Checklist
- [ ] All UAT scenarios (UAT-01 through UAT-05) signed off by stakeholders.
- [ ] Final data migration validated with zero errors and reconciled.
- [ ] Payroll parallel run reconciled (`approved_ready: true`) and signed off by Payroll Officer.
- [ ] Production secrets provisioned; TLS certificates active via Caddy.
- [ ] Automated encrypted daily backups scheduled and restore drill verified.
- [ ] Monitoring alerts configured (`/health/ready`, `/metrics`, error rate, backup failures).
- [ ] User access provisioned and launch communication sent.
- [ ] Business stakeholders formally approve Go-Live.

## 2. Hypercare & Stabilization (First 30 Days)
- Daily monitoring of application logs, failed attendance punches, leave ledger reconciliation, approval failures, payroll runs, and p95 latency.
- **Defect Priority**: SEV-1 (payroll/auth/data integrity) immediate hotfix within 4 hours; SEV-2 (workflow/attendance) within 24 hours; SEV-3 (UI/reporting) next weekly release.
- Support escalation path: L1 HR Helpdesk -> L2 Platform Ops -> L3 Backend/Flutter Engineering Lead.
