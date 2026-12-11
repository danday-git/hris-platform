# Rukuno Incident Response Runbook

## 1. Severity Levels
- **SEV-1 (Critical)**: Production outage, data breach, or corrupted payroll finalization. Response SLA: 15 minutes.
- **SEV-2 (High)**: Core workflow degraded (check-in, leave approval, login latency). Response SLA: 1 hour.
- **SEV-3 (Medium)**: Non-blocking reporting or minor UI defect. Response SLA: 1 business day.

## 2. Response Workflow
1. **Triage**: Check `/health/ready`, container logs (`docker compose logs api`), PostgreSQL locks, and Redis memory.
2. **Contain**: If security incident, rotate `JWT_SECRET`, revoke active refresh tokens in `user_sessions`, and restrict offending IPs at reverse proxy.
3. **Mitigate**: Apply hotfix or execute rollback (`docs/production/rollback.md`).
4. **Postmortem**: Document root cause, affected tenants, timeline, and preventive test cases within 48 hours.
