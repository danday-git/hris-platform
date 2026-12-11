-- Down Migration 000008: Payroll & Compensation
DROP TABLE IF EXISTS payroll_adjustments;
DROP TABLE IF EXISTS salary_slip_components;
DROP TABLE IF EXISTS salary_slips;
DROP TABLE IF EXISTS payroll_run_employees;
DROP TABLE IF EXISTS payroll_runs;
DROP TABLE IF EXISTS payroll_periods;
DROP TABLE IF EXISTS bpjs_configurations;
DROP TABLE IF EXISTS tax_configurations;
DROP TABLE IF EXISTS salary_assignments;
DROP TABLE IF EXISTS salary_structure_components;
DROP TABLE IF EXISTS salary_structures;
DROP TABLE IF EXISTS salary_components;
