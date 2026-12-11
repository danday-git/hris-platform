-- Down Migration 000004: Workflow & Approval Engine
DROP TABLE IF EXISTS workflow_histories;
DROP TABLE IF EXISTS workflow_approvals;
DROP TABLE IF EXISTS workflow_instances;
DROP TABLE IF EXISTS workflow_delegations;
DROP TABLE IF EXISTS workflow_conditions;
DROP TABLE IF EXISTS workflow_steps;
DROP TABLE IF EXISTS workflow_versions;
DROP TABLE IF EXISTS workflows;
