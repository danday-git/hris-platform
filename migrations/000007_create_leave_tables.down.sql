-- Down Migration 000007: Leave Management
DROP TABLE IF EXISTS leave_balances;
DROP TABLE IF EXISTS leave_ledger_entries;
DROP TABLE IF EXISTS leave_application_days;
DROP TABLE IF EXISTS leave_applications;
DROP TABLE IF EXISTS leave_allocations;
DROP TABLE IF EXISTS leave_policy_rules;
DROP TABLE IF EXISTS leave_policies;
DROP TABLE IF EXISTS leave_types;
DROP TABLE IF EXISTS holidays;
DROP TABLE IF EXISTS holiday_calendars;
