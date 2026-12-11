-- Down Migration 000002: Company & Organization
DROP TABLE IF EXISTS job_positions;
DROP TABLE IF EXISTS employee_grades;
DROP TABLE IF EXISTS employment_types;
DROP TABLE IF EXISTS designations;
DROP TABLE IF EXISTS departments;
DROP TABLE IF EXISTS work_locations;
DROP TABLE IF EXISTS branches;
ALTER TABLE user_roles DROP CONSTRAINT IF EXISTS fk_user_roles_company;
DROP TABLE IF EXISTS companies;
