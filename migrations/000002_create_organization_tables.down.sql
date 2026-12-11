-- Down Migration 000002: Company & Organization
DROP TABLE IF EXISTS job_positions;
DROP TABLE IF EXISTS employee_grades;
DROP TABLE IF EXISTS employment_types;
DROP TABLE IF EXISTS designations;
DROP TABLE IF EXISTS departments;
DROP TABLE IF EXISTS work_locations;
DROP TABLE IF EXISTS branches;
-- Remove company-scoped role assignments (matching ON DELETE CASCADE) before dropping companies
-- so reapplying migration 000002 does not fail FK validation on orphaned company_id values.
DELETE FROM user_roles WHERE company_id IS NOT NULL;
ALTER TABLE user_roles DROP CONSTRAINT IF EXISTS fk_user_roles_company;
DROP TABLE IF EXISTS companies;
