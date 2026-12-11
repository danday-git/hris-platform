# RUKUNO Phase 2: Data Dictionary

Complete reference for all **95 PostgreSQL 17 tables**, generated directly from `docs/database/04-schema.sql` to guarantee 100% schema accuracy.

## `attendance_checkins`

**Business Purpose:** Immutable raw check-in/out punch events supporting multiple punches per day.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `attendance_record_id` | `UUID` | YES | `-` |
| `log_type` | `VARCHAR(16)` | NO | `-` |
| `punched_at` | `TIMESTAMPTZ` | NO | `-` |
| `source` | `VARCHAR(24)` | NO | `'web'::character varying` |
| `device_identifier` | `VARCHAR(100)` | YES | `-` |
| `work_location_id` | `UUID` | YES | `-` |
| `latitude` | `NUMERIC(9,6)` | YES | `-` |
| `longitude` | `NUMERIC(9,6)` | YES | `-` |
| `raw_metadata` | `JSONB` | NO | `'{}'::jsonb` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `attendance_checkins_log_type_check`: `CHECK (((log_type)::text = ANY ((ARRAY['in'::character varying, 'out'::character varying])::text[])))`
- `attendance_checkins_source_check`: `CHECK (((source)::text = ANY ((ARRAY['web'::character varying, 'mobile'::character varying, 'device'::character varying, 'manual'::character varying])::text[])))`
- `attendance_checkins_attendance_record_id_fkey`: `FOREIGN KEY (attendance_record_id) REFERENCES attendance_records(id) ON DELETE SET NULL`
- `attendance_checkins_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `attendance_checkins_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `attendance_checkins_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `attendance_checkins_work_location_id_fkey`: `FOREIGN KEY (work_location_id) REFERENCES work_locations(id) ON DELETE SET NULL`
- `attendance_checkins_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_att_checkins_emp_time`
- `idx_att_checkins_record`

## `attendance_corrections`

**Business Purpose:** Attendance correction requests preserving original and requested timestamps.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `attendance_record_id` | `UUID` | YES | `-` |
| `work_date` | `DATE` | NO | `-` |
| `original_check_in_at` | `TIMESTAMPTZ` | YES | `-` |
| `original_check_out_at` | `TIMESTAMPTZ` | YES | `-` |
| `requested_check_in_at` | `TIMESTAMPTZ` | YES | `-` |
| `requested_check_out_at` | `TIMESTAMPTZ` | YES | `-` |
| `reason` | `TEXT` | NO | `-` |
| `status` | `VARCHAR(24)` | NO | `'pending'::character varying` |
| `workflow_instance_id` | `UUID` | YES | `-` |
| `approved_by` | `UUID` | YES | `-` |
| `approved_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `attendance_corrections_check`: `CHECK (((requested_check_out_at IS NULL) OR (requested_check_in_at IS NULL) OR (requested_check_out_at >= requested_check_in_at)))`
- `attendance_corrections_status_check`: `CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'approved'::character varying, 'rejected'::character varying, 'cancelled'::character varying])::text[])))`
- `attendance_corrections_approved_by_fkey`: `FOREIGN KEY (approved_by) REFERENCES users(id) ON DELETE SET NULL`
- `attendance_corrections_attendance_record_id_fkey`: `FOREIGN KEY (attendance_record_id) REFERENCES attendance_records(id) ON DELETE RESTRICT`
- `attendance_corrections_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `attendance_corrections_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `attendance_corrections_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `attendance_corrections_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `attendance_corrections_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE SET NULL`
- `attendance_corrections_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_att_corrections_emp`

## `attendance_exceptions`

**Business Purpose:** Automated attendance anomalies (missing checkout, late arrival, geofence).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `attendance_record_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `exception_type` | `VARCHAR(32)` | NO | `-` |
| `severity` | `VARCHAR(16)` | NO | `'warning'::character varying` |
| `resolved_at` | `TIMESTAMPTZ` | YES | `-` |
| `resolved_by` | `UUID` | YES | `-` |
| `resolution_notes` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `attendance_exceptions_exception_type_check`: `CHECK (((exception_type)::text = ANY ((ARRAY['missing_checkout'::character varying, 'late_arrival'::character varying, 'early_departure'::character varying, 'outside_geofence'::character varying, 'unscheduled_punch'::character varying])::text[])))`
- `attendance_exceptions_severity_check`: `CHECK (((severity)::text = ANY ((ARRAY['info'::character varying, 'warning'::character varying, 'critical'::character varying])::text[])))`
- `attendance_exceptions_attendance_record_id_fkey`: `FOREIGN KEY (attendance_record_id) REFERENCES attendance_records(id) ON DELETE CASCADE`
- `attendance_exceptions_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `attendance_exceptions_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `attendance_exceptions_resolved_by_fkey`: `FOREIGN KEY (resolved_by) REFERENCES users(id) ON DELETE SET NULL`
- `attendance_exceptions_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `attendance_exceptions_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_att_exceptions_open`

## `attendance_policies`

**Business Purpose:** Company attendance evaluation thresholds (full/half day, geofence, multi-punch).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `min_work_minutes_full_day` | `SMALLINT` | NO | `480` |
| `min_work_minutes_half_day` | `SMALLINT` | NO | `240` |
| `allow_multiple_checkins` | `BOOLEAN` | NO | `true` |
| `require_geofence` | `BOOLEAN` | NO | `false` |
| `is_default` | `BOOLEAN` | NO | `false` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `attendance_policies_check`: `CHECK ((min_work_minutes_half_day <= min_work_minutes_full_day))`
- `attendance_policies_min_work_minutes_full_day_check`: `CHECK ((min_work_minutes_full_day > 0))`
- `attendance_policies_min_work_minutes_half_day_check`: `CHECK ((min_work_minutes_half_day > 0))`
- `attendance_policies_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `attendance_policies_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `attendance_policies_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `attendance_policies_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_attendance_policies_company_code_active`

## `attendance_policy_rules`

**Business Purpose:** Configurable policy rules for late deduction, early out, and overtime.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `attendance_policy_id` | `UUID` | NO | `-` |
| `rule_type` | `VARCHAR(40)` | NO | `-` |
| `threshold_minutes` | `INTEGER` | NO | `0` |
| `action` | `VARCHAR(48)` | NO | `-` |
| `rule_params` | `JSONB` | NO | `'{}'::jsonb` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `attendance_policy_rules_rule_type_check`: `CHECK (((rule_type)::text = ANY ((ARRAY['late_deduction'::character varying, 'early_out'::character varying, 'overtime_threshold'::character varying, 'auto_absent'::character varying, 'geofence'::character varying])::text[])))`
- `attendance_policy_rules_threshold_minutes_check`: `CHECK ((threshold_minutes >= 0))`
- `attendance_policy_rules_attendance_policy_id_fkey`: `FOREIGN KEY (attendance_policy_id) REFERENCES attendance_policies(id) ON DELETE CASCADE`
- `attendance_policy_rules_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `attendance_policy_rules_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_att_policy_rules_policy`

## `attendance_records`

**Business Purpose:** Daily evaluated attendance summary anchored on shift local work_date.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `shift_id` | `UUID` | YES | `-` |
| `attendance_policy_id` | `UUID` | YES | `-` |
| `work_date` | `DATE` | NO | `-` |
| `first_check_in_at` | `TIMESTAMPTZ` | YES | `-` |
| `last_check_out_at` | `TIMESTAMPTZ` | YES | `-` |
| `worked_minutes` | `INTEGER` | NO | `0` |
| `late_minutes` | `INTEGER` | NO | `0` |
| `early_leave_minutes` | `INTEGER` | NO | `0` |
| `overtime_minutes` | `INTEGER` | NO | `0` |
| `status` | `VARCHAR(24)` | NO | `'present'::character varying` |
| `source` | `VARCHAR(24)` | NO | `'web'::character varying` |
| `is_locked` | `BOOLEAN` | NO | `false` |
| `remarks` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `attendance_records_check`: `CHECK (((last_check_out_at IS NULL) OR (first_check_in_at IS NULL) OR (last_check_out_at >= first_check_in_at)))`
- `attendance_records_early_leave_minutes_check`: `CHECK ((early_leave_minutes >= 0))`
- `attendance_records_late_minutes_check`: `CHECK ((late_minutes >= 0))`
- `attendance_records_overtime_minutes_check`: `CHECK ((overtime_minutes >= 0))`
- `attendance_records_source_check`: `CHECK (((source)::text = ANY ((ARRAY['web'::character varying, 'mobile'::character varying, 'device'::character varying, 'manual'::character varying, 'correction'::character varying])::text[])))`
- `attendance_records_status_check`: `CHECK (((status)::text = ANY ((ARRAY['present'::character varying, 'absent'::character varying, 'half_day'::character varying, 'on_leave'::character varying, 'holiday'::character varying, 'rest_day'::character varying, 'remote'::character varying])::text[])))`
- `attendance_records_worked_minutes_check`: `CHECK ((worked_minutes >= 0))`
- `attendance_records_attendance_policy_id_fkey`: `FOREIGN KEY (attendance_policy_id) REFERENCES attendance_policies(id) ON DELETE RESTRICT`
- `attendance_records_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `attendance_records_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `attendance_records_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `attendance_records_shift_id_fkey`: `FOREIGN KEY (shift_id) REFERENCES shifts(id) ON DELETE RESTRICT`
- `attendance_records_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `attendance_records_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `attendance_records_pkey`: `PRIMARY KEY (id)`
- `attendance_records_employee_id_work_date_key`: `UNIQUE (employee_id, work_date)`

**Secondary & Unique Indexes:**
- `attendance_records_employee_id_work_date_key`
- `idx_att_records_company_date`
- `idx_att_records_emp_date`

## `audit_logs`

**Business Purpose:** Immutable append-only audit log for sensitive HR operations (PII redacted).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | YES | `-` |
| `actor_user_id` | `UUID` | YES | `-` |
| `action` | `VARCHAR(64)` | NO | `-` |
| `entity_type` | `VARCHAR(64)` | NO | `-` |
| `entity_id` | `UUID` | YES | `-` |
| `changed_fields` | `JSONB` | NO | `'{}'::jsonb` |
| `request_id` | `VARCHAR(64)` | YES | `-` |
| `ip_address` | `INET` | YES | `-` |
| `user_agent` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `audit_logs_actor_user_id_fkey`: `FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL`
- `audit_logs_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `audit_logs_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `audit_logs_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_audit_logs_actor`
- `idx_audit_logs_company_time`
- `idx_audit_logs_entity`

## `bpjs_configurations`

**Business Purpose:** Effective-dated BPJS Kesehatan/Ketenagakerjaan percentages and wage caps.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | YES | `-` |
| `program_code` | `VARCHAR(32)` | NO | `-` |
| `employer_rate_percent` | `NUMERIC(7,4)` | NO | `-` |
| `employee_rate_percent` | `NUMERIC(7,4)` | NO | `-` |
| `wage_cap_amount` | `NUMERIC(15,2)` | YES | `-` |
| `effective_from` | `DATE` | NO | `-` |
| `effective_to` | `DATE` | YES | `-` |
| `regulation_ref` | `VARCHAR(120)` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `bpjs_configurations_check`: `CHECK (((effective_to IS NULL) OR (effective_to >= effective_from)))`
- `bpjs_configurations_employee_rate_percent_check`: `CHECK (((employee_rate_percent >= (0)::numeric) AND (employee_rate_percent <= (100)::numeric)))`
- `bpjs_configurations_employer_rate_percent_check`: `CHECK (((employer_rate_percent >= (0)::numeric) AND (employer_rate_percent <= (100)::numeric)))`
- `bpjs_configurations_program_code_check`: `CHECK (((program_code)::text = ANY ((ARRAY['bpjs_kes'::character varying, 'jht'::character varying, 'jp'::character varying, 'jkm'::character varying, 'jkk_very_low'::character varying, 'jkk_low'::character varying, 'jkk_medium'::character varying, 'jkk_high'::character varying, 'jkk_very_high'::character varying])::text[])))`
- `bpjs_configurations_wage_cap_amount_check`: `CHECK (((wage_cap_amount IS NULL) OR (wage_cap_amount > (0)::numeric)))`
- `bpjs_configurations_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `bpjs_configurations_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `bpjs_configurations_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_bpjs_configs_lookup`

## `branches`

**Business Purpose:** Physical or regional offices under a company with local timezone.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `city` | `VARCHAR(100)` | YES | `-` |
| `province` | `VARCHAR(100)` | YES | `-` |
| `country_code` | `CHAR(2)` | NO | `'ID'::bpchar` |
| `timezone` | `VARCHAR(64)` | NO | `'Asia/Jakarta'::character varying` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `branches_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `branches_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `branches_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `branches_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `branches_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_branches_company`
- `uq_branches_company_code_active`

## `candidate_profiles`

**Business Purpose:** Tenant-wide deduplicated candidate contact and resume records.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `full_name` | `VARCHAR(150)` | NO | `-` |
| `email` | `VARCHAR(255)` | NO | `-` |
| `phone` | `VARCHAR(40)` | YES | `-` |
| `current_company` | `VARCHAR(150)` | YES | `-` |
| `current_title` | `VARCHAR(150)` | YES | `-` |
| `years_experience` | `NUMERIC(4,1)` | YES | `-` |
| `resume_storage_key` | `TEXT` | YES | `-` |
| `linkedin_url` | `TEXT` | YES | `-` |
| `source` | `VARCHAR(48)` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `candidate_profiles_years_experience_check`: `CHECK (((years_experience IS NULL) OR (years_experience >= (0)::numeric)))`
- `candidate_profiles_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `candidate_profiles_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_candidate_profiles_tenant_email_active`

## `companies`

**Business Purpose:** Legal entities operating under a tenant.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `legal_name` | `VARCHAR(200)` | YES | `-` |
| `tax_id_npwp` | `VARCHAR(32)` | YES | `-` |
| `currency` | `CHAR(3)` | NO | `'IDR'::bpchar` |
| `country_code` | `CHAR(2)` | NO | `'ID'::bpchar` |
| `default_timezone` | `VARCHAR(64)` | NO | `'Asia/Jakarta'::character varying` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `companies_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `companies_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `companies_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `companies_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_companies_tenant`
- `uq_companies_tenant_code_active`

## `departments`

**Business Purpose:** Hierarchical organizational units (self-referencing parent_id).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `parent_id` | `UUID` | YES | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `cost_center` | `VARCHAR(64)` | YES | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `departments_check`: `CHECK (((parent_id IS NULL) OR (parent_id <> id)))`
- `departments_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `departments_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `departments_parent_id_fkey`: `FOREIGN KEY (parent_id) REFERENCES departments(id) ON DELETE SET NULL`
- `departments_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `departments_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `departments_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_departments_company_parent`
- `uq_departments_company_code_active`

## `designations`

**Business Purpose:** Job titles/roles defined per company.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `designations_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `designations_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `designations_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `designations_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `designations_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_designations_company_code_active`

## `employee_addresses`

**Business Purpose:** Residential, permanent, and correspondence addresses.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `address_type` | `VARCHAR(24)` | NO | `-` |
| `street_line1` | `VARCHAR(255)` | NO | `-` |
| `street_line2` | `VARCHAR(255)` | YES | `-` |
| `city` | `VARCHAR(100)` | NO | `-` |
| `province` | `VARCHAR(100)` | YES | `-` |
| `postal_code` | `VARCHAR(20)` | YES | `-` |
| `country_code` | `CHAR(2)` | NO | `'ID'::bpchar` |
| `is_primary` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_addresses_address_type_check`: `CHECK (((address_type)::text = ANY ((ARRAY['residential'::character varying, 'permanent'::character varying, 'correspondence'::character varying])::text[])))`
- `employee_addresses_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `employee_addresses_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_addresses_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_addresses_emp`

## `employee_contacts`

**Business Purpose:** Phone, WhatsApp, and personal email channels.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `contact_type` | `VARCHAR(24)` | NO | `-` |
| `contact_value` | `VARCHAR(150)` | NO | `-` |
| `is_primary` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_contacts_contact_type_check`: `CHECK (((contact_type)::text = ANY ((ARRAY['mobile'::character varying, 'home_phone'::character varying, 'work_phone'::character varying, 'personal_email'::character varying, 'whatsapp'::character varying])::text[])))`
- `employee_contacts_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `employee_contacts_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_contacts_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_contacts_emp`

## `employee_dependents`

**Business Purpose:** Family dependents for PTKP tax status and BPJS coverage.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `full_name` | `VARCHAR(150)` | NO | `-` |
| `relationship` | `VARCHAR(32)` | NO | `-` |
| `date_of_birth` | `DATE` | YES | `-` |
| `national_id_nik` | `VARCHAR(32)` | YES | `-` |
| `is_tax_dependent` | `BOOLEAN` | NO | `false` |
| `is_bpjs_covered` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_dependents_relationship_check`: `CHECK (((relationship)::text = ANY ((ARRAY['spouse'::character varying, 'child'::character varying, 'parent'::character varying, 'sibling'::character varying, 'other'::character varying])::text[])))`
- `employee_dependents_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `employee_dependents_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_dependents_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_dependents_emp`

## `employee_devices`

**Business Purpose:** Company hardware assigned to employees (Rukuno UI alignment).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `device_name` | `VARCHAR(150)` | NO | `-` |
| `model_version` | `VARCHAR(100)` | YES | `-` |
| `serial_number` | `VARCHAR(100)` | YES | `-` |
| `category` | `VARCHAR(32)` | NO | `'laptop'::character varying` |
| `status` | `VARCHAR(24)` | NO | `'assigned'::character varying` |
| `assigned_at` | `DATE` | NO | `CURRENT_DATE` |
| `returned_at` | `DATE` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_devices_category_check`: `CHECK (((category)::text = ANY ((ARRAY['laptop'::character varying, 'phone'::character varying, 'monitor'::character varying, 'accessory'::character varying, 'other'::character varying])::text[])))`
- `employee_devices_check`: `CHECK (((returned_at IS NULL) OR (returned_at >= assigned_at)))`
- `employee_devices_status_check`: `CHECK (((status)::text = ANY ((ARRAY['assigned'::character varying, 'returned'::character varying, 'repair'::character varying, 'lost'::character varying])::text[])))`
- `employee_devices_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employee_devices_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `employee_devices_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_devices_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_devices_emp`

## `employee_documents`

**Business Purpose:** Metadata and object-storage keys for KTP, NPWP, BPJS, and contracts.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `document_type` | `VARCHAR(48)` | NO | `-` |
| `document_number` | `VARCHAR(100)` | YES | `-` |
| `title` | `VARCHAR(200)` | NO | `-` |
| `storage_key` | `TEXT` | NO | `-` |
| `mime_type` | `VARCHAR(100)` | YES | `-` |
| `file_size_bytes` | `BIGINT` | YES | `-` |
| `issued_at` | `DATE` | YES | `-` |
| `expires_at` | `DATE` | YES | `-` |
| `verified_at` | `TIMESTAMPTZ` | YES | `-` |
| `verified_by` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_documents_document_type_check`: `CHECK (((document_type)::text = ANY ((ARRAY['ktp'::character varying, 'npwp'::character varying, 'bpjs_kes'::character varying, 'bpjs_tk'::character varying, 'contract'::character varying, 'diploma'::character varying, 'certificate'::character varying, 'other'::character varying])::text[])))`
- `employee_documents_file_size_bytes_check`: `CHECK (((file_size_bytes IS NULL) OR (file_size_bytes >= 0)))`
- `employee_documents_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employee_documents_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_documents_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `employee_documents_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_documents_verified_by_fkey`: `FOREIGN KEY (verified_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_documents_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_documents_emp`
- `idx_employee_documents_expiry`

## `employee_educations`

**Business Purpose:** Academic background records.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `institution_name` | `VARCHAR(200)` | NO | `-` |
| `degree_level` | `VARCHAR(48)` | NO | `-` |
| `field_of_study` | `VARCHAR(150)` | YES | `-` |
| `start_year` | `SMALLINT` | YES | `-` |
| `end_year` | `SMALLINT` | YES | `-` |
| `gpa` | `NUMERIC(4,2)` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_educations_check`: `CHECK (((start_year IS NULL) OR (end_year IS NULL) OR (end_year >= start_year)))`
- `employee_educations_end_year_check`: `CHECK (((end_year IS NULL) OR ((end_year >= 1950) AND (end_year <= 2100))))`
- `employee_educations_start_year_check`: `CHECK (((start_year IS NULL) OR ((start_year >= 1950) AND (start_year <= 2100))))`
- `employee_educations_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `employee_educations_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_educations_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_educations_emp`

## `employee_emergency_contacts`

**Business Purpose:** Prioritized emergency contacts.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `full_name` | `VARCHAR(150)` | NO | `-` |
| `relationship` | `VARCHAR(64)` | NO | `-` |
| `phone` | `VARCHAR(40)` | NO | `-` |
| `alt_phone` | `VARCHAR(40)` | YES | `-` |
| `address` | `TEXT` | YES | `-` |
| `priority` | `SMALLINT` | NO | `1` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_emergency_contacts_priority_check`: `CHECK ((priority > 0))`
- `employee_emergency_contacts_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `employee_emergency_contacts_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_emergency_contacts_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_emergency_emp`

## `employee_employment_histories`

**Business Purpose:** Non-overlapping effective-dated history of org/grade/designation changes.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `branch_id` | `UUID` | YES | `-` |
| `work_location_id` | `UUID` | YES | `-` |
| `department_id` | `UUID` | YES | `-` |
| `designation_id` | `UUID` | YES | `-` |
| `job_position_id` | `UUID` | YES | `-` |
| `grade_id` | `UUID` | YES | `-` |
| `employment_type_id` | `UUID` | YES | `-` |
| `change_type` | `VARCHAR(32)` | NO | `-` |
| `effective_from` | `DATE` | NO | `-` |
| `effective_to` | `DATE` | YES | `-` |
| `remarks` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_employment_histories_change_type_check`: `CHECK (((change_type)::text = ANY ((ARRAY['hire'::character varying, 'confirmation'::character varying, 'promotion'::character varying, 'demotion'::character varying, 'transfer'::character varying, 'reorganization'::character varying, 'separation'::character varying])::text[])))`
- `employee_employment_histories_check`: `CHECK (((effective_to IS NULL) OR (effective_to >= effective_from)))`
- `employee_employment_histories_branch_id_fkey`: `FOREIGN KEY (branch_id) REFERENCES branches(id) ON DELETE RESTRICT`
- `employee_employment_histories_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employee_employment_histories_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_employment_histories_department_id_fkey`: `FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE RESTRICT`
- `employee_employment_histories_designation_id_fkey`: `FOREIGN KEY (designation_id) REFERENCES designations(id) ON DELETE RESTRICT`
- `employee_employment_histories_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `employee_employment_histories_employment_type_id_fkey`: `FOREIGN KEY (employment_type_id) REFERENCES employment_types(id) ON DELETE RESTRICT`
- `employee_employment_histories_grade_id_fkey`: `FOREIGN KEY (grade_id) REFERENCES employee_grades(id) ON DELETE RESTRICT`
- `employee_employment_histories_job_position_id_fkey`: `FOREIGN KEY (job_position_id) REFERENCES job_positions(id) ON DELETE RESTRICT`
- `employee_employment_histories_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_employment_histories_work_location_id_fkey`: `FOREIGN KEY (work_location_id) REFERENCES work_locations(id) ON DELETE RESTRICT`
- `employee_employment_histories_pkey`: `PRIMARY KEY (id)`
- `excl_emp_history_no_overlap`: `EXCLUDE USING gist (employee_id WITH =, daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]'::text) WITH &&)`

**Secondary & Unique Indexes:**
- `excl_emp_history_no_overlap`
- `idx_emp_history_company`
- `idx_emp_history_emp_dates`

## `employee_experiences`

**Business Purpose:** Prior employment history records.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `company_name` | `VARCHAR(200)` | NO | `-` |
| `job_title` | `VARCHAR(150)` | NO | `-` |
| `start_date` | `DATE` | NO | `-` |
| `end_date` | `DATE` | YES | `-` |
| `responsibilities` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_experiences_check`: `CHECK (((end_date IS NULL) OR (end_date >= start_date)))`
- `employee_experiences_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `employee_experiences_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_experiences_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employee_experiences_emp`

## `employee_grades`

**Business Purpose:** Compensation bands and seniority levels.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `level_rank` | `SMALLINT` | NO | `1` |
| `min_salary` | `NUMERIC(15,2)` | YES | `-` |
| `max_salary` | `NUMERIC(15,2)` | YES | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_grades_check`: `CHECK (((min_salary IS NULL) OR (max_salary IS NULL) OR (max_salary >= min_salary)))`
- `employee_grades_level_rank_check`: `CHECK ((level_rank > 0))`
- `employee_grades_max_salary_check`: `CHECK (((max_salary IS NULL) OR (max_salary >= (0)::numeric)))`
- `employee_grades_min_salary_check`: `CHECK (((min_salary IS NULL) OR (min_salary >= (0)::numeric)))`
- `employee_grades_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employee_grades_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_grades_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_grades_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_grades_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_employee_grades_company_code_active`

## `employee_status_histories`

**Business Purpose:** Immutable audit log of employee lifecycle status transitions.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `from_status` | `VARCHAR(24)` | YES | `-` |
| `to_status` | `VARCHAR(24)` | NO | `-` |
| `effective_date` | `DATE` | NO | `-` |
| `reason` | `TEXT` | YES | `-` |
| `changed_by` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_status_histories_changed_by_fkey`: `FOREIGN KEY (changed_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_status_histories_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employee_status_histories_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `employee_status_histories_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_status_histories_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_emp_status_hist_emp`

## `employee_transfers`

**Business Purpose:** Inter-department, inter-branch, and cross-company transfer records.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `from_company_id` | `UUID` | NO | `-` |
| `to_company_id` | `UUID` | NO | `-` |
| `from_branch_id` | `UUID` | YES | `-` |
| `to_branch_id` | `UUID` | YES | `-` |
| `from_department_id` | `UUID` | YES | `-` |
| `to_department_id` | `UUID` | YES | `-` |
| `from_designation_id` | `UUID` | YES | `-` |
| `to_designation_id` | `UUID` | YES | `-` |
| `effective_date` | `DATE` | NO | `-` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `reason` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employee_transfers_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'pending_approval'::character varying, 'approved'::character varying, 'completed'::character varying, 'rejected'::character varying, 'cancelled'::character varying])::text[])))`
- `employee_transfers_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_transfers_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `employee_transfers_from_branch_id_fkey`: `FOREIGN KEY (from_branch_id) REFERENCES branches(id) ON DELETE RESTRICT`
- `employee_transfers_from_company_id_fkey`: `FOREIGN KEY (from_company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employee_transfers_from_department_id_fkey`: `FOREIGN KEY (from_department_id) REFERENCES departments(id) ON DELETE RESTRICT`
- `employee_transfers_from_designation_id_fkey`: `FOREIGN KEY (from_designation_id) REFERENCES designations(id) ON DELETE RESTRICT`
- `employee_transfers_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employee_transfers_to_branch_id_fkey`: `FOREIGN KEY (to_branch_id) REFERENCES branches(id) ON DELETE RESTRICT`
- `employee_transfers_to_company_id_fkey`: `FOREIGN KEY (to_company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employee_transfers_to_department_id_fkey`: `FOREIGN KEY (to_department_id) REFERENCES departments(id) ON DELETE RESTRICT`
- `employee_transfers_to_designation_id_fkey`: `FOREIGN KEY (to_designation_id) REFERENCES designations(id) ON DELETE RESTRICT`
- `employee_transfers_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `employee_transfers_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_emp_transfers_companies`
- `idx_emp_transfers_emp`

## `employees`

**Business Purpose:** Core employee master record combining personal identity and current active pointers.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `user_id` | `UUID` | YES | `-` |
| `employee_number` | `VARCHAR(40)` | NO | `-` |
| `first_name` | `VARCHAR(100)` | NO | `-` |
| `last_name` | `VARCHAR(100)` | NO | `''::character varying` |
| `preferred_name` | `VARCHAR(100)` | YES | `-` |
| `date_of_birth` | `DATE` | YES | `-` |
| `gender` | `VARCHAR(24)` | YES | `-` |
| `marital_status` | `VARCHAR(24)` | YES | `-` |
| `nationality` | `CHAR(2)` | YES | `'ID'::bpchar` |
| `national_id_nik` | `VARCHAR(32)` | YES | `-` |
| `tax_id_npwp` | `VARCHAR(32)` | YES | `-` |
| `ptkp_status` | `VARCHAR(12)` | NO | `'TK/0'::character varying` |
| `work_email` | `VARCHAR(255)` | NO | `-` |
| `personal_email` | `VARCHAR(255)` | YES | `-` |
| `branch_id` | `UUID` | YES | `-` |
| `work_location_id` | `UUID` | YES | `-` |
| `department_id` | `UUID` | YES | `-` |
| `designation_id` | `UUID` | YES | `-` |
| `job_position_id` | `UUID` | YES | `-` |
| `grade_id` | `UUID` | YES | `-` |
| `employment_type_id` | `UUID` | YES | `-` |
| `hire_date` | `DATE` | NO | `-` |
| `probation_end_date` | `DATE` | YES | `-` |
| `termination_date` | `DATE` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'onboarding'::character varying` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employees_check`: `CHECK (((termination_date IS NULL) OR (termination_date >= hire_date)))`
- `employees_gender_check`: `CHECK (((gender IS NULL) OR ((gender)::text = ANY ((ARRAY['male'::character varying, 'female'::character varying, 'other'::character varying, 'prefer_not_to_say'::character varying])::text[]))))`
- `employees_marital_status_check`: `CHECK (((marital_status IS NULL) OR ((marital_status)::text = ANY ((ARRAY['single'::character varying, 'married'::character varying, 'divorced'::character varying, 'widowed'::character varying])::text[]))))`
- `employees_ptkp_status_check`: `CHECK (((ptkp_status)::text = ANY ((ARRAY['TK/0'::character varying, 'TK/1'::character varying, 'TK/2'::character varying, 'TK/3'::character varying, 'K/0'::character varying, 'K/1'::character varying, 'K/2'::character varying, 'K/3'::character varying, 'K/I/0'::character varying, 'K/I/1'::character varying, 'K/I/2'::character varying, 'K/I/3'::character varying])::text[])))`
- `employees_status_check`: `CHECK (((status)::text = ANY ((ARRAY['onboarding'::character varying, 'active'::character varying, 'probation'::character varying, 'suspended'::character varying, 'on_leave'::character varying, 'resigned'::character varying, 'terminated'::character varying, 'retired'::character varying])::text[])))`
- `employees_branch_id_fkey`: `FOREIGN KEY (branch_id) REFERENCES branches(id) ON DELETE SET NULL`
- `employees_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employees_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `employees_department_id_fkey`: `FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE SET NULL`
- `employees_designation_id_fkey`: `FOREIGN KEY (designation_id) REFERENCES designations(id) ON DELETE SET NULL`
- `employees_employment_type_id_fkey`: `FOREIGN KEY (employment_type_id) REFERENCES employment_types(id) ON DELETE SET NULL`
- `employees_grade_id_fkey`: `FOREIGN KEY (grade_id) REFERENCES employee_grades(id) ON DELETE SET NULL`
- `employees_job_position_id_fkey`: `FOREIGN KEY (job_position_id) REFERENCES job_positions(id) ON DELETE SET NULL`
- `employees_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employees_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `employees_user_id_fkey`: `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL`
- `employees_work_location_id_fkey`: `FOREIGN KEY (work_location_id) REFERENCES work_locations(id) ON DELETE SET NULL`
- `employees_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_employees_company_branch`
- `idx_employees_company_dept`
- `idx_employees_company_status`
- `idx_employees_name_search`
- `uq_employees_company_email_active`
- `uq_employees_company_number_active`
- `uq_employees_user_active`

## `employment_types`

**Business Purpose:** Employment classification (PKWTT, PKWT, Intern, Contractor).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `is_fixed_term` | `BOOLEAN` | NO | `false` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `employment_types_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `employment_types_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `employment_types_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `employment_types_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `employment_types_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_employment_types_company_code_active`

## `expense_attachments`

**Business Purpose:** Receipt file metadata and object storage keys.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `expense_claim_id` | `UUID` | NO | `-` |
| `expense_claim_item_id` | `UUID` | YES | `-` |
| `file_name` | `VARCHAR(255)` | NO | `-` |
| `storage_key` | `TEXT` | NO | `-` |
| `mime_type` | `VARCHAR(100)` | YES | `-` |
| `file_size_bytes` | `BIGINT` | YES | `-` |
| `uploaded_by` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `expense_attachments_file_size_bytes_check`: `CHECK (((file_size_bytes IS NULL) OR (file_size_bytes >= 0)))`
- `expense_attachments_expense_claim_id_fkey`: `FOREIGN KEY (expense_claim_id) REFERENCES expense_claims(id) ON DELETE CASCADE`
- `expense_attachments_expense_claim_item_id_fkey`: `FOREIGN KEY (expense_claim_item_id) REFERENCES expense_claim_items(id) ON DELETE SET NULL`
- `expense_attachments_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `expense_attachments_uploaded_by_fkey`: `FOREIGN KEY (uploaded_by) REFERENCES users(id) ON DELETE SET NULL`
- `expense_attachments_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_expense_attachments_claim`

## `expense_categories`

**Business Purpose:** Expense claim categories with optional amount limits and receipt rules.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `max_amount_limit` | `NUMERIC(15,2)` | YES | `-` |
| `requires_receipt` | `BOOLEAN` | NO | `true` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `expense_categories_max_amount_limit_check`: `CHECK (((max_amount_limit IS NULL) OR (max_amount_limit > (0)::numeric)))`
- `expense_categories_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `expense_categories_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `expense_categories_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_expense_categories_company_code_active`

## `expense_claim_items`

**Business Purpose:** Line-item expenses categorized by date, merchant, and amount.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `expense_claim_id` | `UUID` | NO | `-` |
| `expense_category_id` | `UUID` | NO | `-` |
| `expense_date` | `DATE` | NO | `-` |
| `merchant_name` | `VARCHAR(150)` | YES | `-` |
| `description` | `TEXT` | NO | `-` |
| `claimed_amount` | `NUMERIC(15,2)` | NO | `-` |
| `approved_amount` | `NUMERIC(15,2)` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `expense_claim_items_approved_amount_check`: `CHECK (((approved_amount IS NULL) OR (approved_amount >= (0)::numeric)))`
- `expense_claim_items_claimed_amount_check`: `CHECK ((claimed_amount > (0)::numeric))`
- `expense_claim_items_expense_category_id_fkey`: `FOREIGN KEY (expense_category_id) REFERENCES expense_categories(id) ON DELETE RESTRICT`
- `expense_claim_items_expense_claim_id_fkey`: `FOREIGN KEY (expense_claim_id) REFERENCES expense_claims(id) ON DELETE CASCADE`
- `expense_claim_items_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `expense_claim_items_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_expense_claim_items_claim`

## `expense_claims`

**Business Purpose:** Employee expense claim headers linked to approval workflow.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `claim_number` | `VARCHAR(48)` | NO | `-` |
| `title` | `VARCHAR(180)` | NO | `-` |
| `currency` | `CHAR(3)` | NO | `'IDR'::bpchar` |
| `total_claimed_amount` | `NUMERIC(15,2)` | NO | `0` |
| `total_approved_amount` | `NUMERIC(15,2)` | NO | `0` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `workflow_instance_id` | `UUID` | YES | `-` |
| `submitted_at` | `TIMESTAMPTZ` | YES | `-` |
| `approved_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `expense_claims_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'submitted'::character varying, 'approved'::character varying, 'rejected'::character varying, 'reimbursed'::character varying, 'cancelled'::character varying])::text[])))`
- `expense_claims_total_approved_amount_check`: `CHECK ((total_approved_amount >= (0)::numeric))`
- `expense_claims_total_claimed_amount_check`: `CHECK ((total_claimed_amount >= (0)::numeric))`
- `expense_claims_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `expense_claims_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `expense_claims_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `expense_claims_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `expense_claims_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE SET NULL`
- `expense_claims_pkey`: `PRIMARY KEY (id)`
- `expense_claims_company_id_claim_number_key`: `UNIQUE (company_id, claim_number)`

**Secondary & Unique Indexes:**
- `expense_claims_company_id_claim_number_key`
- `idx_expense_claims_company_status`
- `idx_expense_claims_emp`

## `expense_reimbursements`

**Business Purpose:** Settlement records linking approved claims to bank transfer or payroll.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `expense_claim_id` | `UUID` | NO | `-` |
| `payroll_run_id` | `UUID` | YES | `-` |
| `payment_method` | `VARCHAR(32)` | NO | `-` |
| `paid_amount` | `NUMERIC(15,2)` | NO | `-` |
| `payment_reference` | `VARCHAR(100)` | YES | `-` |
| `paid_at` | `TIMESTAMPTZ` | NO | `now()` |
| `paid_by` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `expense_reimbursements_paid_amount_check`: `CHECK ((paid_amount > (0)::numeric))`
- `expense_reimbursements_payment_method_check`: `CHECK (((payment_method)::text = ANY ((ARRAY['bank_transfer'::character varying, 'payroll'::character varying, 'cash'::character varying])::text[])))`
- `expense_reimbursements_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `expense_reimbursements_expense_claim_id_fkey`: `FOREIGN KEY (expense_claim_id) REFERENCES expense_claims(id) ON DELETE RESTRICT`
- `expense_reimbursements_paid_by_fkey`: `FOREIGN KEY (paid_by) REFERENCES users(id) ON DELETE SET NULL`
- `expense_reimbursements_payroll_run_id_fkey`: `FOREIGN KEY (payroll_run_id) REFERENCES payroll_runs(id) ON DELETE SET NULL`
- `expense_reimbursements_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `expense_reimbursements_pkey`: `PRIMARY KEY (id)`
- `expense_reimbursements_expense_claim_id_key`: `UNIQUE (expense_claim_id)`

**Secondary & Unique Indexes:**
- `expense_reimbursements_expense_claim_id_key`

## `holiday_calendars`

**Business Purpose:** Annual company or branch holiday calendars.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `branch_id` | `UUID` | YES | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `year` | `SMALLINT` | NO | `-` |
| `country_code` | `CHAR(2)` | NO | `'ID'::bpchar` |
| `is_default` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `holiday_calendars_year_check`: `CHECK (((year >= 2000) AND (year <= 2100)))`
- `holiday_calendars_branch_id_fkey`: `FOREIGN KEY (branch_id) REFERENCES branches(id) ON DELETE SET NULL`
- `holiday_calendars_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `holiday_calendars_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `holiday_calendars_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_holiday_calendars_company_year`

## `holidays`

**Business Purpose:** Individual national or optional holiday dates within a calendar.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `holiday_calendar_id` | `UUID` | NO | `-` |
| `holiday_date` | `DATE` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `is_national` | `BOOLEAN` | NO | `true` |
| `is_optional` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `holidays_holiday_calendar_id_fkey`: `FOREIGN KEY (holiday_calendar_id) REFERENCES holiday_calendars(id) ON DELETE CASCADE`
- `holidays_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `holidays_pkey`: `PRIMARY KEY (id)`
- `holidays_holiday_calendar_id_holiday_date_key`: `UNIQUE (holiday_calendar_id, holiday_date)`

**Secondary & Unique Indexes:**
- `holidays_holiday_calendar_id_holiday_date_key`

## `interview_feedback`

**Business Purpose:** Structured interviewer scores and hiring recommendations.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `interview_id` | `UUID` | NO | `-` |
| `interviewer_id` | `UUID` | NO | `-` |
| `score` | `NUMERIC(3,2)` | NO | `-` |
| `recommendation` | `VARCHAR(24)` | NO | `-` |
| `strengths` | `TEXT` | YES | `-` |
| `concerns` | `TEXT` | YES | `-` |
| `submitted_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `interview_feedback_recommendation_check`: `CHECK (((recommendation)::text = ANY ((ARRAY['strong_hire'::character varying, 'hire'::character varying, 'neutral'::character varying, 'no_hire'::character varying, 'strong_no_hire'::character varying])::text[])))`
- `interview_feedback_score_check`: `CHECK (((score >= (0)::numeric) AND (score <= (5)::numeric)))`
- `interview_feedback_interview_id_fkey`: `FOREIGN KEY (interview_id) REFERENCES interviews(id) ON DELETE CASCADE`
- `interview_feedback_interviewer_id_fkey`: `FOREIGN KEY (interviewer_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `interview_feedback_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `interview_feedback_pkey`: `PRIMARY KEY (id)`
- `interview_feedback_interview_id_interviewer_id_key`: `UNIQUE (interview_id, interviewer_id)`

**Secondary & Unique Indexes:**
- `interview_feedback_interview_id_interviewer_id_key`

## `interviews`

**Business Purpose:** Scheduled interview rounds per job applicant.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `job_applicant_id` | `UUID` | NO | `-` |
| `round_number` | `SMALLINT` | NO | `1` |
| `interview_type` | `VARCHAR(32)` | NO | `-` |
| `scheduled_start_at` | `TIMESTAMPTZ` | NO | `-` |
| `scheduled_end_at` | `TIMESTAMPTZ` | NO | `-` |
| `location_or_link` | `TEXT` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'scheduled'::character varying` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `interviews_check`: `CHECK ((scheduled_end_at > scheduled_start_at))`
- `interviews_interview_type_check`: `CHECK (((interview_type)::text = ANY ((ARRAY['hr_screen'::character varying, 'technical'::character varying, 'panel'::character varying, 'cultural'::character varying, 'final'::character varying])::text[])))`
- `interviews_round_number_check`: `CHECK ((round_number > 0))`
- `interviews_status_check`: `CHECK (((status)::text = ANY ((ARRAY['scheduled'::character varying, 'completed'::character varying, 'cancelled'::character varying, 'no_show'::character varying])::text[])))`
- `interviews_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `interviews_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `interviews_job_applicant_id_fkey`: `FOREIGN KEY (job_applicant_id) REFERENCES job_applicants(id) ON DELETE CASCADE`
- `interviews_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `interviews_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_interviews_applicant`

## `job_applicants`

**Business Purpose:** Candidate applications tracking recruitment pipeline stages.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `job_opening_id` | `UUID` | NO | `-` |
| `candidate_profile_id` | `UUID` | NO | `-` |
| `stage` | `VARCHAR(32)` | NO | `'applied'::character varying` |
| `overall_rating` | `NUMERIC(3,2)` | YES | `-` |
| `applied_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `job_applicants_overall_rating_check`: `CHECK (((overall_rating IS NULL) OR ((overall_rating >= (0)::numeric) AND (overall_rating <= (5)::numeric))))`
- `job_applicants_stage_check`: `CHECK (((stage)::text = ANY ((ARRAY['applied'::character varying, 'screening'::character varying, 'interview'::character varying, 'technical'::character varying, 'offer'::character varying, 'hired'::character varying, 'rejected'::character varying, 'withdrawn'::character varying])::text[])))`
- `job_applicants_candidate_profile_id_fkey`: `FOREIGN KEY (candidate_profile_id) REFERENCES candidate_profiles(id) ON DELETE RESTRICT`
- `job_applicants_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `job_applicants_job_opening_id_fkey`: `FOREIGN KEY (job_opening_id) REFERENCES job_openings(id) ON DELETE RESTRICT`
- `job_applicants_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `job_applicants_pkey`: `PRIMARY KEY (id)`
- `job_applicants_job_opening_id_candidate_profile_id_key`: `UNIQUE (job_opening_id, candidate_profile_id)`

**Secondary & Unique Indexes:**
- `idx_job_applicants_opening_stage`
- `job_applicants_job_opening_id_candidate_profile_id_key`

## `job_offers`

**Business Purpose:** Formal offers with converted_employee_id for candidate-to-employee conversion.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `job_applicant_id` | `UUID` | NO | `-` |
| `offer_number` | `VARCHAR(48)` | NO | `-` |
| `offered_designation_id` | `UUID` | NO | `-` |
| `offered_department_id` | `UUID` | NO | `-` |
| `offered_base_salary` | `NUMERIC(15,2)` | NO | `-` |
| `currency` | `CHAR(3)` | NO | `'IDR'::bpchar` |
| `proposed_join_date` | `DATE` | NO | `-` |
| `expires_at` | `TIMESTAMPTZ` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `accepted_at` | `TIMESTAMPTZ` | YES | `-` |
| `converted_employee_id` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `job_offers_offered_base_salary_check`: `CHECK ((offered_base_salary >= (0)::numeric))`
- `job_offers_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'sent'::character varying, 'accepted'::character varying, 'declined'::character varying, 'expired'::character varying, 'withdrawn'::character varying])::text[])))`
- `job_offers_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `job_offers_converted_employee_id_fkey`: `FOREIGN KEY (converted_employee_id) REFERENCES employees(id) ON DELETE SET NULL`
- `job_offers_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `job_offers_job_applicant_id_fkey`: `FOREIGN KEY (job_applicant_id) REFERENCES job_applicants(id) ON DELETE RESTRICT`
- `job_offers_offered_department_id_fkey`: `FOREIGN KEY (offered_department_id) REFERENCES departments(id) ON DELETE RESTRICT`
- `job_offers_offered_designation_id_fkey`: `FOREIGN KEY (offered_designation_id) REFERENCES designations(id) ON DELETE RESTRICT`
- `job_offers_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `job_offers_pkey`: `PRIMARY KEY (id)`
- `job_offers_company_id_offer_number_key`: `UNIQUE (company_id, offer_number)`

**Secondary & Unique Indexes:**
- `idx_job_offers_applicant`
- `job_offers_company_id_offer_number_key`

## `job_openings`

**Business Purpose:** Published open positions linked to requisitions.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `job_requisition_id` | `UUID` | YES | `-` |
| `department_id` | `UUID` | NO | `-` |
| `designation_id` | `UUID` | NO | `-` |
| `branch_id` | `UUID` | YES | `-` |
| `title` | `VARCHAR(180)` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `headcount` | `INTEGER` | NO | `1` |
| `hired_count` | `INTEGER` | NO | `0` |
| `status` | `VARCHAR(24)` | NO | `'open'::character varying` |
| `published_at` | `TIMESTAMPTZ` | YES | `-` |
| `closes_at` | `DATE` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `job_openings_headcount_check`: `CHECK ((headcount > 0))`
- `job_openings_hired_count_check`: `CHECK ((hired_count >= 0))`
- `job_openings_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'open'::character varying, 'paused'::character varying, 'closed'::character varying, 'filled'::character varying])::text[])))`
- `job_openings_branch_id_fkey`: `FOREIGN KEY (branch_id) REFERENCES branches(id) ON DELETE SET NULL`
- `job_openings_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `job_openings_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `job_openings_department_id_fkey`: `FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE RESTRICT`
- `job_openings_designation_id_fkey`: `FOREIGN KEY (designation_id) REFERENCES designations(id) ON DELETE RESTRICT`
- `job_openings_job_requisition_id_fkey`: `FOREIGN KEY (job_requisition_id) REFERENCES job_requisitions(id) ON DELETE SET NULL`
- `job_openings_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `job_openings_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_job_openings_company_status`

## `job_positions`

**Business Purpose:** Budgeted organizational seats linking department, designation, and reporting line.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `department_id` | `UUID` | NO | `-` |
| `designation_id` | `UUID` | NO | `-` |
| `branch_id` | `UUID` | YES | `-` |
| `grade_id` | `UUID` | YES | `-` |
| `reports_to_pos_id` | `UUID` | YES | `-` |
| `code` | `VARCHAR(40)` | NO | `-` |
| `title` | `VARCHAR(150)` | NO | `-` |
| `headcount_budget` | `INTEGER` | NO | `1` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `job_positions_check`: `CHECK (((reports_to_pos_id IS NULL) OR (reports_to_pos_id <> id)))`
- `job_positions_headcount_budget_check`: `CHECK ((headcount_budget > 0))`
- `job_positions_branch_id_fkey`: `FOREIGN KEY (branch_id) REFERENCES branches(id) ON DELETE SET NULL`
- `job_positions_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `job_positions_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `job_positions_department_id_fkey`: `FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE RESTRICT`
- `job_positions_designation_id_fkey`: `FOREIGN KEY (designation_id) REFERENCES designations(id) ON DELETE RESTRICT`
- `job_positions_grade_id_fkey`: `FOREIGN KEY (grade_id) REFERENCES employee_grades(id) ON DELETE SET NULL`
- `job_positions_reports_to_pos_id_fkey`: `FOREIGN KEY (reports_to_pos_id) REFERENCES job_positions(id) ON DELETE SET NULL`
- `job_positions_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `job_positions_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `job_positions_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_job_positions_company_dept`
- `uq_job_positions_company_code_active`

## `job_requisitions`

**Business Purpose:** Hiring headcount and budget approval requests.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `department_id` | `UUID` | NO | `-` |
| `designation_id` | `UUID` | NO | `-` |
| `job_position_id` | `UUID` | YES | `-` |
| `requested_by` | `UUID` | NO | `-` |
| `requisition_code` | `VARCHAR(40)` | NO | `-` |
| `title` | `VARCHAR(180)` | NO | `-` |
| `headcount` | `INTEGER` | NO | `1` |
| `budget_min` | `NUMERIC(15,2)` | YES | `-` |
| `budget_max` | `NUMERIC(15,2)` | YES | `-` |
| `target_hire_date` | `DATE` | YES | `-` |
| `justification` | `TEXT` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `workflow_instance_id` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `job_requisitions_budget_max_check`: `CHECK (((budget_max IS NULL) OR (budget_max >= (0)::numeric)))`
- `job_requisitions_budget_min_check`: `CHECK (((budget_min IS NULL) OR (budget_min >= (0)::numeric)))`
- `job_requisitions_check`: `CHECK (((budget_min IS NULL) OR (budget_max IS NULL) OR (budget_max >= budget_min)))`
- `job_requisitions_headcount_check`: `CHECK ((headcount > 0))`
- `job_requisitions_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'pending_approval'::character varying, 'approved'::character varying, 'rejected'::character varying, 'closed'::character varying, 'cancelled'::character varying])::text[])))`
- `job_requisitions_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `job_requisitions_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `job_requisitions_department_id_fkey`: `FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE RESTRICT`
- `job_requisitions_designation_id_fkey`: `FOREIGN KEY (designation_id) REFERENCES designations(id) ON DELETE RESTRICT`
- `job_requisitions_job_position_id_fkey`: `FOREIGN KEY (job_position_id) REFERENCES job_positions(id) ON DELETE SET NULL`
- `job_requisitions_requested_by_fkey`: `FOREIGN KEY (requested_by) REFERENCES employees(id) ON DELETE RESTRICT`
- `job_requisitions_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `job_requisitions_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE SET NULL`
- `job_requisitions_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_job_requisitions_company_code_active`

## `leave_allocations`

**Business Purpose:** Period-scoped leave grants assigned to employees.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `leave_type_id` | `UUID` | NO | `-` |
| `leave_policy_id` | `UUID` | YES | `-` |
| `period_start` | `DATE` | NO | `-` |
| `period_end` | `DATE` | NO | `-` |
| `allocated_days` | `NUMERIC(6,2)` | NO | `-` |
| `carry_forward_days` | `NUMERIC(6,2)` | NO | `0` |
| `status` | `VARCHAR(24)` | NO | `'active'::character varying` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_allocations_allocated_days_check`: `CHECK ((allocated_days >= (0)::numeric))`
- `leave_allocations_carry_forward_days_check`: `CHECK ((carry_forward_days >= (0)::numeric))`
- `leave_allocations_check`: `CHECK ((period_end >= period_start))`
- `leave_allocations_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'active'::character varying, 'expired'::character varying, 'cancelled'::character varying])::text[])))`
- `leave_allocations_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `leave_allocations_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `leave_allocations_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `leave_allocations_leave_policy_id_fkey`: `FOREIGN KEY (leave_policy_id) REFERENCES leave_policies(id) ON DELETE SET NULL`
- `leave_allocations_leave_type_id_fkey`: `FOREIGN KEY (leave_type_id) REFERENCES leave_types(id) ON DELETE RESTRICT`
- `leave_allocations_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_allocations_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_leave_allocations_emp`

## `leave_application_days`

**Business Purpose:** Explicit per-date and half-day breakdown for multi-day leave requests.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `leave_application_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `leave_date` | `DATE` | NO | `-` |
| `day_portion` | `NUMERIC(3,2)` | NO | `1.00` |
| `half_day_period` | `VARCHAR(16)` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_application_days_day_portion_check`: `CHECK ((day_portion = ANY (ARRAY[0.50, 1.00])))`
- `leave_application_days_half_day_period_check`: `CHECK (((half_day_period IS NULL) OR ((half_day_period)::text = ANY ((ARRAY['morning'::character varying, 'afternoon'::character varying])::text[]))))`
- `leave_application_days_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `leave_application_days_leave_application_id_fkey`: `FOREIGN KEY (leave_application_id) REFERENCES leave_applications(id) ON DELETE CASCADE`
- `leave_application_days_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_application_days_pkey`: `PRIMARY KEY (id)`
- `leave_application_days_leave_application_id_leave_date_key`: `UNIQUE (leave_application_id, leave_date)`

**Secondary & Unique Indexes:**
- `idx_leave_app_days_emp_date`
- `leave_application_days_leave_application_id_leave_date_key`

## `leave_applications`

**Business Purpose:** Employee leave requests routed through approval workflow.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `leave_type_id` | `UUID` | NO | `-` |
| `start_date` | `DATE` | NO | `-` |
| `end_date` | `DATE` | NO | `-` |
| `total_days` | `NUMERIC(6,2)` | NO | `-` |
| `reason` | `TEXT` | NO | `-` |
| `attachment_key` | `TEXT` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'submitted'::character varying` |
| `workflow_instance_id` | `UUID` | YES | `-` |
| `approved_by` | `UUID` | YES | `-` |
| `approved_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_applications_check`: `CHECK ((end_date >= start_date))`
- `leave_applications_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'submitted'::character varying, 'approved'::character varying, 'rejected'::character varying, 'cancelled'::character varying])::text[])))`
- `leave_applications_total_days_check`: `CHECK ((total_days > (0)::numeric))`
- `leave_applications_approved_by_fkey`: `FOREIGN KEY (approved_by) REFERENCES users(id) ON DELETE SET NULL`
- `leave_applications_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `leave_applications_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `leave_applications_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `leave_applications_leave_type_id_fkey`: `FOREIGN KEY (leave_type_id) REFERENCES leave_types(id) ON DELETE RESTRICT`
- `leave_applications_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_applications_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE SET NULL`
- `leave_applications_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_leave_apps_company_status`
- `idx_leave_apps_emp_dates`

## `leave_balances`

**Business Purpose:** Transactional balance projection synchronized atomically with leave_ledger_entries.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `leave_type_id` | `UUID` | NO | `-` |
| `period_year` | `SMALLINT` | NO | `-` |
| `opening_days` | `NUMERIC(6,2)` | NO | `0` |
| `allocated_days` | `NUMERIC(6,2)` | NO | `0` |
| `used_days` | `NUMERIC(6,2)` | NO | `0` |
| `pending_days` | `NUMERIC(6,2)` | NO | `0` |
| `encashed_days` | `NUMERIC(6,2)` | NO | `0` |
| `available_days` | `NUMERIC(6,2)` | NO | `0` |
| `last_ledger_entry_id` | `UUID` | YES | `-` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_balances_period_year_check`: `CHECK (((period_year >= 2000) AND (period_year <= 2100)))`
- `leave_balances_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `leave_balances_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `leave_balances_last_ledger_entry_id_fkey`: `FOREIGN KEY (last_ledger_entry_id) REFERENCES leave_ledger_entries(id) ON DELETE SET NULL`
- `leave_balances_leave_type_id_fkey`: `FOREIGN KEY (leave_type_id) REFERENCES leave_types(id) ON DELETE RESTRICT`
- `leave_balances_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_balances_pkey`: `PRIMARY KEY (id)`
- `leave_balances_employee_id_leave_type_id_period_year_key`: `UNIQUE (employee_id, leave_type_id, period_year)`

**Secondary & Unique Indexes:**
- `idx_leave_balances_company_emp`
- `leave_balances_employee_id_leave_type_id_period_year_key`

## `leave_ledger_entries`

**Business Purpose:** Immutable append-only auditable source of truth for all leave balance changes.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `leave_type_id` | `UUID` | NO | `-` |
| `entry_type` | `VARCHAR(24)` | NO | `-` |
| `days_delta` | `NUMERIC(6,2)` | NO | `-` |
| `effective_date` | `DATE` | NO | `-` |
| `expires_on` | `DATE` | YES | `-` |
| `reference_type` | `VARCHAR(48)` | YES | `-` |
| `reference_id` | `UUID` | YES | `-` |
| `notes` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_ledger_entries_days_delta_check`: `CHECK ((days_delta <> (0)::numeric))`
- `leave_ledger_entries_entry_type_check`: `CHECK (((entry_type)::text = ANY ((ARRAY['allocation'::character varying, 'accrual'::character varying, 'usage'::character varying, 'carry_forward'::character varying, 'encashment'::character varying, 'adjustment'::character varying, 'expiry'::character varying, 'reversal'::character varying])::text[])))`
- `leave_ledger_entries_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `leave_ledger_entries_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `leave_ledger_entries_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `leave_ledger_entries_leave_type_id_fkey`: `FOREIGN KEY (leave_type_id) REFERENCES leave_types(id) ON DELETE RESTRICT`
- `leave_ledger_entries_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_ledger_entries_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_leave_ledger_emp_type`
- `idx_leave_ledger_ref`

## `leave_policies`

**Business Purpose:** Company leave policy bundles.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_policies_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `leave_policies_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_policies_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_leave_policies_company_code_active`

## `leave_policy_rules`

**Business Purpose:** Per-leave-type annual allocation, accrual frequency, and carry-forward rules.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `leave_policy_id` | `UUID` | NO | `-` |
| `leave_type_id` | `UUID` | NO | `-` |
| `annual_allocation` | `NUMERIC(6,2)` | NO | `-` |
| `accrual_frequency` | `VARCHAR(24)` | NO | `'annual'::character varying` |
| `min_tenure_months` | `SMALLINT` | NO | `0` |
| `carry_forward_expiry_months` | `SMALLINT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_policy_rules_accrual_frequency_check`: `CHECK (((accrual_frequency)::text = ANY ((ARRAY['annual'::character varying, 'monthly'::character varying, 'biweekly'::character varying, 'none'::character varying])::text[])))`
- `leave_policy_rules_annual_allocation_check`: `CHECK ((annual_allocation >= (0)::numeric))`
- `leave_policy_rules_carry_forward_expiry_months_check`: `CHECK (((carry_forward_expiry_months IS NULL) OR (carry_forward_expiry_months > 0)))`
- `leave_policy_rules_min_tenure_months_check`: `CHECK ((min_tenure_months >= 0))`
- `leave_policy_rules_leave_policy_id_fkey`: `FOREIGN KEY (leave_policy_id) REFERENCES leave_policies(id) ON DELETE CASCADE`
- `leave_policy_rules_leave_type_id_fkey`: `FOREIGN KEY (leave_type_id) REFERENCES leave_types(id) ON DELETE RESTRICT`
- `leave_policy_rules_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_policy_rules_pkey`: `PRIMARY KEY (id)`
- `leave_policy_rules_leave_policy_id_leave_type_id_key`: `UNIQUE (leave_policy_id, leave_type_id)`

**Secondary & Unique Indexes:**
- `leave_policy_rules_leave_policy_id_leave_type_id_key`

## `leave_types`

**Business Purpose:** Configurable leave categories (paid, half-day, carry-forward, encashment).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `is_paid` | `BOOLEAN` | NO | `true` |
| `allow_negative_balance` | `BOOLEAN` | NO | `false` |
| `allow_half_day` | `BOOLEAN` | NO | `true` |
| `allow_carry_forward` | `BOOLEAN` | NO | `false` |
| `max_carry_forward_days` | `NUMERIC(6,2)` | NO | `0` |
| `allow_encashment` | `BOOLEAN` | NO | `false` |
| `requires_attachment` | `BOOLEAN` | NO | `false` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `leave_types_max_carry_forward_days_check`: `CHECK ((max_carry_forward_days >= (0)::numeric))`
- `leave_types_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `leave_types_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `leave_types_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `leave_types_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_leave_types_company_code_active`

## `notification_preferences`

**Business Purpose:** Per-user event and channel notification toggles.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `user_id` | `UUID` | NO | `-` |
| `event_code` | `VARCHAR(64)` | NO | `-` |
| `channel` | `VARCHAR(24)` | NO | `-` |
| `is_enabled` | `BOOLEAN` | NO | `true` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `notification_preferences_channel_check`: `CHECK (((channel)::text = ANY ((ARRAY['in_app'::character varying, 'email'::character varying, 'push'::character varying, 'whatsapp'::character varying])::text[])))`
- `notification_preferences_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `notification_preferences_user_id_fkey`: `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`
- `notification_preferences_pkey`: `PRIMARY KEY (id)`
- `notification_preferences_user_id_event_code_channel_key`: `UNIQUE (user_id, event_code, channel)`

**Secondary & Unique Indexes:**
- `notification_preferences_user_id_event_code_channel_key`

## `notification_templates`

**Business Purpose:** Multi-channel notification templates.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(64)` | NO | `-` |
| `channel` | `VARCHAR(24)` | NO | `-` |
| `subject` | `VARCHAR(200)` | YES | `-` |
| `body_template` | `TEXT` | NO | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `notification_templates_channel_check`: `CHECK (((channel)::text = ANY ((ARRAY['in_app'::character varying, 'email'::character varying, 'push'::character varying, 'whatsapp'::character varying])::text[])))`
- `notification_templates_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `notification_templates_pkey`: `PRIMARY KEY (id)`
- `notification_templates_tenant_id_code_channel_key`: `UNIQUE (tenant_id, code, channel)`

**Secondary & Unique Indexes:**
- `notification_templates_tenant_id_code_channel_key`

## `notifications`

**Business Purpose:** User notification inbox and delivery log.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | YES | `-` |
| `user_id` | `UUID` | NO | `-` |
| `channel` | `VARCHAR(24)` | NO | `'in_app'::character varying` |
| `title` | `VARCHAR(200)` | NO | `-` |
| `body` | `TEXT` | NO | `-` |
| `entity_type` | `VARCHAR(48)` | YES | `-` |
| `entity_id` | `UUID` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'unread'::character varying` |
| `read_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `notifications_channel_check`: `CHECK (((channel)::text = ANY ((ARRAY['in_app'::character varying, 'email'::character varying, 'push'::character varying, 'whatsapp'::character varying])::text[])))`
- `notifications_status_check`: `CHECK (((status)::text = ANY ((ARRAY['unread'::character varying, 'read'::character varying, 'sent'::character varying, 'failed'::character varying])::text[])))`
- `notifications_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE SET NULL`
- `notifications_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `notifications_user_id_fkey`: `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`
- `notifications_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_notifications_user_unread`

## `onboarding_tasks`

**Business Purpose:** Interactive onboarding checklist items (Rukuno UI alignment).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `title` | `VARCHAR(180)` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `due_at` | `TIMESTAMPTZ` | YES | `-` |
| `is_completed` | `BOOLEAN` | NO | `false` |
| `completed_at` | `TIMESTAMPTZ` | YES | `-` |
| `sort_order` | `SMALLINT` | NO | `1` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `onboarding_tasks_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `onboarding_tasks_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `onboarding_tasks_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `onboarding_tasks_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_onboarding_tasks_emp`

## `password_reset_tokens`

**Business Purpose:** One-time hashed password reset tokens with expiry.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `user_id` | `UUID` | NO | `-` |
| `token_hash` | `CHAR(64)` | NO | `-` |
| `expires_at` | `TIMESTAMPTZ` | NO | `-` |
| `used_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `password_reset_tokens_check`: `CHECK ((expires_at > created_at))`
- `password_reset_tokens_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `password_reset_tokens_user_id_fkey`: `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`
- `password_reset_tokens_pkey`: `PRIMARY KEY (id)`
- `password_reset_tokens_token_hash_key`: `UNIQUE (token_hash)`

**Secondary & Unique Indexes:**
- `idx_password_reset_tokens_user`
- `password_reset_tokens_token_hash_key`

## `payroll_adjustments`

**Business Purpose:** Retroactive or off-cycle pay adjustments referencing prior finalized slips.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `payroll_period_id` | `UUID` | NO | `-` |
| `salary_component_id` | `UUID` | NO | `-` |
| `reference_slip_id` | `UUID` | YES | `-` |
| `adjustment_type` | `VARCHAR(24)` | NO | `-` |
| `amount` | `NUMERIC(15,2)` | NO | `-` |
| `reason` | `TEXT` | NO | `-` |
| `status` | `VARCHAR(24)` | NO | `'pending'::character varying` |
| `applied_in_run_id` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `payroll_adjustments_adjustment_type_check`: `CHECK (((adjustment_type)::text = ANY ((ARRAY['bonus'::character varying, 'retro_pay'::character varying, 'reimbursement'::character varying, 'deduction'::character varying, 'correction'::character varying])::text[])))`
- `payroll_adjustments_amount_check`: `CHECK ((amount <> (0)::numeric))`
- `payroll_adjustments_status_check`: `CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'applied'::character varying, 'cancelled'::character varying])::text[])))`
- `payroll_adjustments_applied_in_run_id_fkey`: `FOREIGN KEY (applied_in_run_id) REFERENCES payroll_runs(id) ON DELETE SET NULL`
- `payroll_adjustments_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `payroll_adjustments_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `payroll_adjustments_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `payroll_adjustments_payroll_period_id_fkey`: `FOREIGN KEY (payroll_period_id) REFERENCES payroll_periods(id) ON DELETE RESTRICT`
- `payroll_adjustments_reference_slip_id_fkey`: `FOREIGN KEY (reference_slip_id) REFERENCES salary_slips(id) ON DELETE RESTRICT`
- `payroll_adjustments_salary_component_id_fkey`: `FOREIGN KEY (salary_component_id) REFERENCES salary_components(id) ON DELETE RESTRICT`
- `payroll_adjustments_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `payroll_adjustments_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_payroll_adjustments_period`

## `payroll_periods`

**Business Purpose:** Company payroll calendar periods (open, locked, closed).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(100)` | NO | `-` |
| `start_date` | `DATE` | NO | `-` |
| `end_date` | `DATE` | NO | `-` |
| `pay_date` | `DATE` | NO | `-` |
| `status` | `VARCHAR(24)` | NO | `'open'::character varying` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `payroll_periods_check`: `CHECK ((end_date >= start_date))`
- `payroll_periods_status_check`: `CHECK (((status)::text = ANY ((ARRAY['open'::character varying, 'locked'::character varying, 'closed'::character varying])::text[])))`
- `payroll_periods_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `payroll_periods_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `payroll_periods_pkey`: `PRIMARY KEY (id)`
- `payroll_periods_company_id_code_key`: `UNIQUE (company_id, code)`

**Secondary & Unique Indexes:**
- `idx_payroll_periods_company`
- `payroll_periods_company_id_code_key`

## `payroll_run_employees`

**Business Purpose:** Per-employee processing status and salary assignment pin within a run.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `payroll_run_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `salary_assignment_id` | `UUID` | NO | `-` |
| `status` | `VARCHAR(24)` | NO | `'queued'::character varying` |
| `error_message` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `payroll_run_employees_status_check`: `CHECK (((status)::text = ANY ((ARRAY['queued'::character varying, 'calculated'::character varying, 'failed'::character varying, 'excluded'::character varying])::text[])))`
- `payroll_run_employees_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `payroll_run_employees_payroll_run_id_fkey`: `FOREIGN KEY (payroll_run_id) REFERENCES payroll_runs(id) ON DELETE CASCADE`
- `payroll_run_employees_salary_assignment_id_fkey`: `FOREIGN KEY (salary_assignment_id) REFERENCES salary_assignments(id) ON DELETE RESTRICT`
- `payroll_run_employees_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `payroll_run_employees_pkey`: `PRIMARY KEY (id)`
- `payroll_run_employees_payroll_run_id_employee_id_key`: `UNIQUE (payroll_run_id, employee_id)`

**Secondary & Unique Indexes:**
- `payroll_run_employees_payroll_run_id_employee_id_key`

## `payroll_runs`

**Business Purpose:** Batch payroll execution records (regular, THR, off-cycle, final settlement).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `payroll_period_id` | `UUID` | NO | `-` |
| `run_code` | `VARCHAR(40)` | NO | `-` |
| `run_type` | `VARCHAR(24)` | NO | `'regular'::character varying` |
| `include_thr` | `BOOLEAN` | NO | `false` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `workflow_instance_id` | `UUID` | YES | `-` |
| `total_gross` | `NUMERIC(18,2)` | NO | `0` |
| `total_deductions` | `NUMERIC(18,2)` | NO | `0` |
| `total_net` | `NUMERIC(18,2)` | NO | `0` |
| `finalized_at` | `TIMESTAMPTZ` | YES | `-` |
| `finalized_by` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `payroll_runs_run_type_check`: `CHECK (((run_type)::text = ANY ((ARRAY['regular'::character varying, 'thr'::character varying, 'off_cycle'::character varying, 'final_settlement'::character varying])::text[])))`
- `payroll_runs_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'processing'::character varying, 'pending_approval'::character varying, 'approved'::character varying, 'finalized'::character varying, 'cancelled'::character varying])::text[])))`
- `payroll_runs_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `payroll_runs_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `payroll_runs_finalized_by_fkey`: `FOREIGN KEY (finalized_by) REFERENCES users(id) ON DELETE SET NULL`
- `payroll_runs_payroll_period_id_fkey`: `FOREIGN KEY (payroll_period_id) REFERENCES payroll_periods(id) ON DELETE RESTRICT`
- `payroll_runs_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `payroll_runs_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE SET NULL`
- `payroll_runs_pkey`: `PRIMARY KEY (id)`
- `payroll_runs_company_id_run_code_key`: `UNIQUE (company_id, run_code)`

**Secondary & Unique Indexes:**
- `idx_payroll_runs_company_period`
- `payroll_runs_company_id_run_code_key`

## `performance_cycles`

**Business Purpose:** Appraisal cycles with start/end dates and lifecycle status.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `start_date` | `DATE` | NO | `-` |
| `end_date` | `DATE` | NO | `-` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `performance_cycles_check`: `CHECK ((end_date >= start_date))`
- `performance_cycles_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'active'::character varying, 'review'::character varying, 'closed'::character varying])::text[])))`
- `performance_cycles_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `performance_cycles_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `performance_cycles_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `performance_cycles_pkey`: `PRIMARY KEY (id)`
- `performance_cycles_company_id_code_key`: `UNIQUE (company_id, code)`

**Secondary & Unique Indexes:**
- `performance_cycles_company_id_code_key`

## `performance_feedback`

**Business Purpose:** Multi-source (self, manager, peer, subordinate) feedback entries.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `performance_review_id` | `UUID` | NO | `-` |
| `author_employee_id` | `UUID` | NO | `-` |
| `feedback_type` | `VARCHAR(24)` | NO | `-` |
| `content` | `TEXT` | NO | `-` |
| `is_anonymous` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `performance_feedback_feedback_type_check`: `CHECK (((feedback_type)::text = ANY ((ARRAY['self'::character varying, 'manager'::character varying, 'peer'::character varying, 'subordinate'::character varying])::text[])))`
- `performance_feedback_author_employee_id_fkey`: `FOREIGN KEY (author_employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `performance_feedback_performance_review_id_fkey`: `FOREIGN KEY (performance_review_id) REFERENCES performance_reviews(id) ON DELETE CASCADE`
- `performance_feedback_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `performance_feedback_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_perf_feedback_review`

## `performance_goals`

**Business Purpose:** Weighted employee goals/KPIs per performance cycle.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `performance_cycle_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `title` | `VARCHAR(200)` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `weight_percent` | `NUMERIC(5,2)` | NO | `-` |
| `target_value` | `VARCHAR(100)` | YES | `-` |
| `achieved_value` | `VARCHAR(100)` | YES | `-` |
| `progress_percent` | `NUMERIC(5,2)` | NO | `0` |
| `status` | `VARCHAR(24)` | NO | `'active'::character varying` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `performance_goals_progress_percent_check`: `CHECK (((progress_percent >= (0)::numeric) AND (progress_percent <= (100)::numeric)))`
- `performance_goals_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'active'::character varying, 'completed'::character varying, 'cancelled'::character varying])::text[])))`
- `performance_goals_weight_percent_check`: `CHECK (((weight_percent > (0)::numeric) AND (weight_percent <= (100)::numeric)))`
- `performance_goals_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `performance_goals_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `performance_goals_performance_cycle_id_fkey`: `FOREIGN KEY (performance_cycle_id) REFERENCES performance_cycles(id) ON DELETE RESTRICT`
- `performance_goals_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `performance_goals_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_perf_goals_cycle_emp`

## `performance_ratings`

**Business Purpose:** Company-configured rating scale bands.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `label` | `VARCHAR(100)` | NO | `-` |
| `min_score` | `NUMERIC(4,2)` | NO | `-` |
| `max_score` | `NUMERIC(4,2)` | NO | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `performance_ratings_check`: `CHECK ((max_score >= min_score))`
- `performance_ratings_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `performance_ratings_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `performance_ratings_pkey`: `PRIMARY KEY (id)`
- `performance_ratings_company_id_code_key`: `UNIQUE (company_id, code)`

**Secondary & Unique Indexes:**
- `performance_ratings_company_id_code_key`

## `performance_review_details`

**Business Purpose:** Criterion-level self and manager scores inside a review.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `performance_review_id` | `UUID` | NO | `-` |
| `performance_goal_id` | `UUID` | YES | `-` |
| `criterion_name` | `VARCHAR(150)` | NO | `-` |
| `weight_percent` | `NUMERIC(5,2)` | NO | `-` |
| `self_score` | `NUMERIC(4,2)` | YES | `-` |
| `manager_score` | `NUMERIC(4,2)` | YES | `-` |
| `comments` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `performance_review_details_manager_score_check`: `CHECK (((manager_score IS NULL) OR ((manager_score >= (0)::numeric) AND (manager_score <= (5)::numeric))))`
- `performance_review_details_self_score_check`: `CHECK (((self_score IS NULL) OR ((self_score >= (0)::numeric) AND (self_score <= (5)::numeric))))`
- `performance_review_details_weight_percent_check`: `CHECK (((weight_percent > (0)::numeric) AND (weight_percent <= (100)::numeric)))`
- `performance_review_details_performance_goal_id_fkey`: `FOREIGN KEY (performance_goal_id) REFERENCES performance_goals(id) ON DELETE SET NULL`
- `performance_review_details_performance_review_id_fkey`: `FOREIGN KEY (performance_review_id) REFERENCES performance_reviews(id) ON DELETE CASCADE`
- `performance_review_details_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `performance_review_details_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_perf_review_details_review`

## `performance_reviews`

**Business Purpose:** Employee appraisal records per cycle.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `performance_cycle_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `reviewer_employee_id` | `UUID` | NO | `-` |
| `final_score` | `NUMERIC(4,2)` | YES | `-` |
| `performance_rating_id` | `UUID` | YES | `-` |
| `summary` | `TEXT` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `completed_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `performance_reviews_final_score_check`: `CHECK (((final_score IS NULL) OR ((final_score >= (0)::numeric) AND (final_score <= (5)::numeric))))`
- `performance_reviews_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'self_review'::character varying, 'manager_review'::character varying, 'calibrated'::character varying, 'completed'::character varying])::text[])))`
- `performance_reviews_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `performance_reviews_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `performance_reviews_performance_cycle_id_fkey`: `FOREIGN KEY (performance_cycle_id) REFERENCES performance_cycles(id) ON DELETE RESTRICT`
- `performance_reviews_performance_rating_id_fkey`: `FOREIGN KEY (performance_rating_id) REFERENCES performance_ratings(id) ON DELETE RESTRICT`
- `performance_reviews_reviewer_employee_id_fkey`: `FOREIGN KEY (reviewer_employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `performance_reviews_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `performance_reviews_pkey`: `PRIMARY KEY (id)`
- `performance_reviews_performance_cycle_id_employee_id_key`: `UNIQUE (performance_cycle_id, employee_id)`

**Secondary & Unique Indexes:**
- `idx_perf_reviews_company_cycle`
- `performance_reviews_performance_cycle_id_employee_id_key`

## `permissions`

**Business Purpose:** Global catalog of granular module.action permissions.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `code` | `VARCHAR(100)` | NO | `-` |
| `module` | `VARCHAR(50)` | NO | `-` |
| `action` | `VARCHAR(50)` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `permissions_pkey`: `PRIMARY KEY (id)`
- `permissions_code_key`: `UNIQUE (code)`

**Secondary & Unique Indexes:**
- `idx_permissions_module`
- `permissions_code_key`

## `refresh_tokens`

**Business Purpose:** Hashed rotating refresh tokens with family_id reuse detection.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `user_id` | `UUID` | NO | `-` |
| `session_id` | `UUID` | YES | `-` |
| `token_hash` | `CHAR(64)` | NO | `-` |
| `family_id` | `UUID` | NO | `-` |
| `replaced_by_id` | `UUID` | YES | `-` |
| `expires_at` | `TIMESTAMPTZ` | NO | `-` |
| `revoked_at` | `TIMESTAMPTZ` | YES | `-` |
| `user_agent` | `TEXT` | YES | `-` |
| `ip_address` | `INET` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `refresh_tokens_check`: `CHECK ((expires_at > created_at))`
- `refresh_tokens_replaced_by_id_fkey`: `FOREIGN KEY (replaced_by_id) REFERENCES refresh_tokens(id) ON DELETE SET NULL`
- `refresh_tokens_session_id_fkey`: `FOREIGN KEY (session_id) REFERENCES user_sessions(id) ON DELETE CASCADE`
- `refresh_tokens_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `refresh_tokens_user_id_fkey`: `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`
- `refresh_tokens_pkey`: `PRIMARY KEY (id)`
- `refresh_tokens_token_hash_key`: `UNIQUE (token_hash)`

**Secondary & Unique Indexes:**
- `idx_refresh_tokens_family`
- `idx_refresh_tokens_user`
- `refresh_tokens_token_hash_key`

## `reporting_relationships`

**Business Purpose:** Effective-dated direct/dotted manager links (no overlapping direct managers).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `manager_id` | `UUID` | NO | `-` |
| `relationship_type` | `VARCHAR(24)` | NO | `'direct'::character varying` |
| `effective_from` | `DATE` | NO | `-` |
| `effective_to` | `DATE` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `reporting_relationships_check`: `CHECK ((employee_id <> manager_id))`
- `reporting_relationships_check1`: `CHECK (((effective_to IS NULL) OR (effective_to >= effective_from)))`
- `reporting_relationships_relationship_type_check`: `CHECK (((relationship_type)::text = ANY ((ARRAY['direct'::character varying, 'dotted'::character varying, 'functional'::character varying])::text[])))`
- `reporting_relationships_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `reporting_relationships_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `reporting_relationships_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE`
- `reporting_relationships_manager_id_fkey`: `FOREIGN KEY (manager_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `reporting_relationships_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `reporting_relationships_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `reporting_relationships_pkey`: `PRIMARY KEY (id)`
- `excl_reporting_direct_no_overlap`: `EXCLUDE USING gist (employee_id WITH =, daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]'::text) WITH &&) WHERE (((relationship_type)::text = 'direct'::text))`

**Secondary & Unique Indexes:**
- `excl_reporting_direct_no_overlap`
- `idx_reporting_employee`
- `idx_reporting_manager`

## `role_permissions`

**Business Purpose:** Many-to-many assignment of permissions to roles.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `role_id` | `UUID` | NO | `-` |
| `permission_id` | `UUID` | NO | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `role_permissions_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `role_permissions_permission_id_fkey`: `FOREIGN KEY (permission_id) REFERENCES permissions(id) ON DELETE CASCADE`
- `role_permissions_role_id_fkey`: `FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE`
- `role_permissions_pkey`: `PRIMARY KEY (role_id, permission_id)`

## `roles`

**Business Purpose:** Tenant-defined RBAC roles with data_scope levels.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(64)` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `data_scope` | `VARCHAR(24)` | NO | `'self'::character varying` |
| `is_system` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `roles_data_scope_check`: `CHECK (((data_scope)::text = ANY ((ARRAY['self'::character varying, 'department'::character varying, 'branch'::character varying, 'company'::character varying, 'tenant'::character varying])::text[])))`
- `roles_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `roles_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `roles_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `roles_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_roles_tenant_code_active`

## `salary_assignments`

**Business Purpose:** Non-overlapping effective-dated employee salary structure and base pay.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `salary_structure_id` | `UUID` | NO | `-` |
| `base_salary` | `NUMERIC(15,2)` | NO | `-` |
| `currency` | `CHAR(3)` | NO | `'IDR'::bpchar` |
| `tax_method` | `VARCHAR(16)` | NO | `'gross'::character varying` |
| `effective_from` | `DATE` | NO | `-` |
| `effective_to` | `DATE` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `salary_assignments_base_salary_check`: `CHECK ((base_salary >= (0)::numeric))`
- `salary_assignments_check`: `CHECK (((effective_to IS NULL) OR (effective_to >= effective_from)))`
- `salary_assignments_tax_method_check`: `CHECK (((tax_method)::text = ANY ((ARRAY['gross'::character varying, 'gross_up'::character varying, 'net'::character varying])::text[])))`
- `salary_assignments_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `salary_assignments_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `salary_assignments_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `salary_assignments_salary_structure_id_fkey`: `FOREIGN KEY (salary_structure_id) REFERENCES salary_structures(id) ON DELETE RESTRICT`
- `salary_assignments_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `salary_assignments_pkey`: `PRIMARY KEY (id)`
- `excl_salary_assignment_no_overlap`: `EXCLUDE USING gist (employee_id WITH =, daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]'::text) WITH &&)`

**Secondary & Unique Indexes:**
- `excl_salary_assignment_no_overlap`
- `idx_salary_assignments_emp`

## `salary_components`

**Business Purpose:** Reusable earning, deduction, and employer contribution definitions.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `component_type` | `VARCHAR(24)` | NO | `-` |
| `is_taxable` | `BOOLEAN` | NO | `true` |
| `is_fixed_for_thr` | `BOOLEAN` | NO | `false` |
| `is_bpjs_base` | `BOOLEAN` | NO | `false` |
| `is_statutory` | `BOOLEAN` | NO | `false` |
| `display_order` | `SMALLINT` | NO | `10` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `salary_components_component_type_check`: `CHECK (((component_type)::text = ANY ((ARRAY['earning'::character varying, 'deduction'::character varying, 'employer_contribution'::character varying])::text[])))`
- `salary_components_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `salary_components_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `salary_components_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_salary_components_company_code_active`

## `salary_slip_components`

**Business Purpose:** Normalized earning/deduction line items per salary slip.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `salary_slip_id` | `UUID` | NO | `-` |
| `salary_component_id` | `UUID` | YES | `-` |
| `component_code` | `VARCHAR(32)` | NO | `-` |
| `component_name` | `VARCHAR(150)` | NO | `-` |
| `component_type` | `VARCHAR(24)` | NO | `-` |
| `amount` | `NUMERIC(15,2)` | NO | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `salary_slip_components_component_type_check`: `CHECK (((component_type)::text = ANY ((ARRAY['earning'::character varying, 'deduction'::character varying, 'employer_contribution'::character varying])::text[])))`
- `salary_slip_components_salary_component_id_fkey`: `FOREIGN KEY (salary_component_id) REFERENCES salary_components(id) ON DELETE RESTRICT`
- `salary_slip_components_salary_slip_id_fkey`: `FOREIGN KEY (salary_slip_id) REFERENCES salary_slips(id) ON DELETE RESTRICT`
- `salary_slip_components_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `salary_slip_components_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_salary_slip_components_slip`

## `salary_slips`

**Business Purpose:** Immutable finalized employee payslips storing statutory calculation snapshots.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `payroll_run_id` | `UUID` | NO | `-` |
| `payroll_period_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `salary_structure_id` | `UUID` | NO | `-` |
| `slip_number` | `VARCHAR(48)` | NO | `-` |
| `currency` | `CHAR(3)` | NO | `'IDR'::bpchar` |
| `ptkp_status_snapshot` | `VARCHAR(12)` | NO | `-` |
| `tax_method_snapshot` | `VARCHAR(16)` | NO | `-` |
| `working_days` | `NUMERIC(5,2)` | NO | `0` |
| `paid_days` | `NUMERIC(5,2)` | NO | `0` |
| `base_salary` | `NUMERIC(15,2)` | NO | `0` |
| `thr_amount` | `NUMERIC(15,2)` | NO | `0` |
| `gross_pay` | `NUMERIC(15,2)` | NO | `0` |
| `total_deductions` | `NUMERIC(15,2)` | NO | `0` |
| `pph21_tax` | `NUMERIC(15,2)` | NO | `0` |
| `bpjs_employee_total` | `NUMERIC(15,2)` | NO | `0` |
| `bpjs_employer_total` | `NUMERIC(15,2)` | NO | `0` |
| `net_pay` | `NUMERIC(15,2)` | NO | `0` |
| `status` | `VARCHAR(24)` | NO | `'draft'::character varying` |
| `calculation_snapshot` | `JSONB` | NO | `'{}'::jsonb` |
| `finalized_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `salary_slips_status_check`: `CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'finalized'::character varying, 'voided'::character varying])::text[])))`
- `salary_slips_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `salary_slips_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `salary_slips_payroll_period_id_fkey`: `FOREIGN KEY (payroll_period_id) REFERENCES payroll_periods(id) ON DELETE RESTRICT`
- `salary_slips_payroll_run_id_fkey`: `FOREIGN KEY (payroll_run_id) REFERENCES payroll_runs(id) ON DELETE RESTRICT`
- `salary_slips_salary_structure_id_fkey`: `FOREIGN KEY (salary_structure_id) REFERENCES salary_structures(id) ON DELETE RESTRICT`
- `salary_slips_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `salary_slips_pkey`: `PRIMARY KEY (id)`
- `salary_slips_company_id_slip_number_key`: `UNIQUE (company_id, slip_number)`
- `salary_slips_payroll_run_id_employee_id_key`: `UNIQUE (payroll_run_id, employee_id)`

**Secondary & Unique Indexes:**
- `idx_salary_slips_emp_period`
- `idx_salary_slips_run`
- `salary_slips_company_id_slip_number_key`
- `salary_slips_payroll_run_id_employee_id_key`

## `salary_structure_components`

**Business Purpose:** Components and calculation rules belonging to a salary structure.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `salary_structure_id` | `UUID` | NO | `-` |
| `salary_component_id` | `UUID` | NO | `-` |
| `calculation_type` | `VARCHAR(24)` | NO | `'fixed'::character varying` |
| `amount` | `NUMERIC(15,2)` | NO | `0` |
| `percentage` | `NUMERIC(7,4)` | YES | `-` |
| `formula_expression` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `salary_structure_components_amount_check`: `CHECK ((amount >= (0)::numeric))`
- `salary_structure_components_calculation_type_check`: `CHECK (((calculation_type)::text = ANY ((ARRAY['fixed'::character varying, 'percent_of_base'::character varying, 'formula'::character varying])::text[])))`
- `salary_structure_components_percentage_check`: `CHECK (((percentage IS NULL) OR (percentage >= (0)::numeric)))`
- `salary_structure_components_salary_component_id_fkey`: `FOREIGN KEY (salary_component_id) REFERENCES salary_components(id) ON DELETE RESTRICT`
- `salary_structure_components_salary_structure_id_fkey`: `FOREIGN KEY (salary_structure_id) REFERENCES salary_structures(id) ON DELETE CASCADE`
- `salary_structure_components_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `salary_structure_components_pkey`: `PRIMARY KEY (id)`
- `salary_structure_components_salary_structure_id_salary_comp_key`: `UNIQUE (salary_structure_id, salary_component_id)`

**Secondary & Unique Indexes:**
- `salary_structure_components_salary_structure_id_salary_comp_key`

## `salary_structures`

**Business Purpose:** Reusable pay structure templates per frequency and currency.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `pay_frequency` | `VARCHAR(24)` | NO | `'monthly'::character varying` |
| `currency` | `CHAR(3)` | NO | `'IDR'::bpchar` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `salary_structures_pay_frequency_check`: `CHECK (((pay_frequency)::text = ANY ((ARRAY['monthly'::character varying, 'biweekly'::character varying, 'weekly'::character varying])::text[])))`
- `salary_structures_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `salary_structures_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `salary_structures_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `salary_structures_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_salary_structures_company_code_active`

## `shift_assignments`

**Business Purpose:** Effective-dated employee shift assignments with overlap prevention.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `employee_id` | `UUID` | NO | `-` |
| `shift_id` | `UUID` | YES | `-` |
| `shift_schedule_id` | `UUID` | YES | `-` |
| `effective_from` | `DATE` | NO | `-` |
| `effective_to` | `DATE` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'active'::character varying` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `shift_assignments_check`: `CHECK (((shift_id IS NOT NULL) OR (shift_schedule_id IS NOT NULL)))`
- `shift_assignments_check1`: `CHECK (((effective_to IS NULL) OR (effective_to >= effective_from)))`
- `shift_assignments_status_check`: `CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'inactive'::character varying])::text[])))`
- `shift_assignments_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `shift_assignments_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `shift_assignments_employee_id_fkey`: `FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `shift_assignments_shift_id_fkey`: `FOREIGN KEY (shift_id) REFERENCES shifts(id) ON DELETE RESTRICT`
- `shift_assignments_shift_schedule_id_fkey`: `FOREIGN KEY (shift_schedule_id) REFERENCES shift_schedules(id) ON DELETE RESTRICT`
- `shift_assignments_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `shift_assignments_pkey`: `PRIMARY KEY (id)`
- `excl_shift_assignment_no_overlap`: `EXCLUDE USING gist (employee_id WITH =, daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]'::text) WITH &&) WHERE (((status)::text = 'active'::text))`

**Secondary & Unique Indexes:**
- `excl_shift_assignment_no_overlap`
- `idx_shift_assignments_emp`

## `shift_schedule_details`

**Business Purpose:** Day-by-day shift or rest-day mapping inside a schedule cycle.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `shift_schedule_id` | `UUID` | NO | `-` |
| `day_index` | `SMALLINT` | NO | `-` |
| `shift_id` | `UUID` | YES | `-` |
| `is_rest_day` | `BOOLEAN` | NO | `false` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `shift_schedule_details_check`: `CHECK (((is_rest_day = true) OR (shift_id IS NOT NULL)))`
- `shift_schedule_details_day_index_check`: `CHECK ((day_index >= 1))`
- `shift_schedule_details_shift_id_fkey`: `FOREIGN KEY (shift_id) REFERENCES shifts(id) ON DELETE RESTRICT`
- `shift_schedule_details_shift_schedule_id_fkey`: `FOREIGN KEY (shift_schedule_id) REFERENCES shift_schedules(id) ON DELETE CASCADE`
- `shift_schedule_details_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `shift_schedule_details_pkey`: `PRIMARY KEY (id)`
- `shift_schedule_details_shift_schedule_id_day_index_key`: `UNIQUE (shift_schedule_id, day_index)`

**Secondary & Unique Indexes:**
- `shift_schedule_details_shift_schedule_id_day_index_key`

## `shift_schedules`

**Business Purpose:** Fixed or rotating multi-day shift schedule templates.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `schedule_type` | `VARCHAR(24)` | NO | `'fixed'::character varying` |
| `cycle_days` | `SMALLINT` | NO | `7` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `shift_schedules_cycle_days_check`: `CHECK ((cycle_days > 0))`
- `shift_schedules_schedule_type_check`: `CHECK (((schedule_type)::text = ANY ((ARRAY['fixed'::character varying, 'rotating'::character varying])::text[])))`
- `shift_schedules_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `shift_schedules_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `shift_schedules_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `shift_schedules_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_shift_schedules_company_code_active`

## `shift_swap_requests`

**Business Purpose:** Peer-to-peer shift swap requests routed through workflow.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `requester_employee_id` | `UUID` | NO | `-` |
| `target_employee_id` | `UUID` | NO | `-` |
| `swap_date` | `DATE` | NO | `-` |
| `requester_shift_id` | `UUID` | NO | `-` |
| `target_shift_id` | `UUID` | NO | `-` |
| `reason` | `TEXT` | YES | `-` |
| `status` | `VARCHAR(24)` | NO | `'pending'::character varying` |
| `workflow_instance_id` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `shift_swap_requests_check`: `CHECK ((requester_employee_id <> target_employee_id))`
- `shift_swap_requests_status_check`: `CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'approved'::character varying, 'rejected'::character varying, 'cancelled'::character varying])::text[])))`
- `shift_swap_requests_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `shift_swap_requests_requester_employee_id_fkey`: `FOREIGN KEY (requester_employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `shift_swap_requests_requester_shift_id_fkey`: `FOREIGN KEY (requester_shift_id) REFERENCES shifts(id) ON DELETE RESTRICT`
- `shift_swap_requests_target_employee_id_fkey`: `FOREIGN KEY (target_employee_id) REFERENCES employees(id) ON DELETE RESTRICT`
- `shift_swap_requests_target_shift_id_fkey`: `FOREIGN KEY (target_shift_id) REFERENCES shifts(id) ON DELETE RESTRICT`
- `shift_swap_requests_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `shift_swap_requests_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE SET NULL`
- `shift_swap_requests_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_shift_swap_company_date`

## `shifts`

**Business Purpose:** Shift definitions supporting overnight shifts, grace periods, and local timezones.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `start_time` | `TIME` | NO | `-` |
| `end_time` | `TIME` | NO | `-` |
| `is_overnight` | `BOOLEAN` | NO | `false` |
| `break_duration_minutes` | `SMALLINT` | NO | `60` |
| `grace_late_minutes` | `SMALLINT` | NO | `15` |
| `grace_early_out_minutes` | `SMALLINT` | NO | `0` |
| `timezone` | `VARCHAR(64)` | NO | `'Asia/Jakarta'::character varying` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `shifts_break_duration_minutes_check`: `CHECK ((break_duration_minutes >= 0))`
- `shifts_check`: `CHECK (((is_overnight = true) OR (end_time > start_time)))`
- `shifts_grace_early_out_minutes_check`: `CHECK ((grace_early_out_minutes >= 0))`
- `shifts_grace_late_minutes_check`: `CHECK ((grace_late_minutes >= 0))`
- `shifts_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `shifts_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `shifts_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `shifts_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `shifts_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_shifts_company_code_active`

## `system_settings`

**Business Purpose:** Tenant or company-scoped key-value configuration settings.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | YES | `-` |
| `setting_key` | `VARCHAR(100)` | NO | `-` |
| `setting_value` | `JSONB` | NO | `-` |
| `description` | `TEXT` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `system_settings_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE CASCADE`
- `system_settings_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `system_settings_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `system_settings_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_system_settings_scope`

## `tax_configurations`

**Business Purpose:** Effective-dated Indonesian PPh 21 TER and Pasal 17 brackets (zero hardcoded rates).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | YES | `-` |
| `country_code` | `CHAR(2)` | NO | `'ID'::bpchar` |
| `scheme` | `VARCHAR(24)` | NO | `-` |
| `ter_category` | `VARCHAR(8)` | YES | `-` |
| `min_income` | `NUMERIC(15,2)` | NO | `-` |
| `max_income` | `NUMERIC(15,2)` | YES | `-` |
| `rate_percent` | `NUMERIC(7,4)` | NO | `-` |
| `effective_from` | `DATE` | NO | `-` |
| `effective_to` | `DATE` | YES | `-` |
| `regulation_ref` | `VARCHAR(120)` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `tax_configurations_check`: `CHECK (((max_income IS NULL) OR (max_income >= min_income)))`
- `tax_configurations_check1`: `CHECK (((effective_to IS NULL) OR (effective_to >= effective_from)))`
- `tax_configurations_min_income_check`: `CHECK ((min_income >= (0)::numeric))`
- `tax_configurations_rate_percent_check`: `CHECK (((rate_percent >= (0)::numeric) AND (rate_percent <= (100)::numeric)))`
- `tax_configurations_scheme_check`: `CHECK (((scheme)::text = ANY ((ARRAY['pph21_ter'::character varying, 'pph21_pasal17'::character varying])::text[])))`
- `tax_configurations_ter_category_check`: `CHECK (((ter_category IS NULL) OR ((ter_category)::text = ANY ((ARRAY['A'::character varying, 'B'::character varying, 'C'::character varying])::text[]))))`
- `tax_configurations_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `tax_configurations_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `tax_configurations_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_tax_configs_lookup`

## `tenants`

**Business Purpose:** Top-level subscribing organization/holding group.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `slug` | `VARCHAR(80)` | NO | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `tenants_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_tenants_slug_active`

## `user_roles`

**Business Purpose:** Assigns roles to users per company (or tenant-wide when company_id is NULL).

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `user_id` | `UUID` | NO | `-` |
| `role_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `fk_user_roles_company`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE CASCADE`
- `user_roles_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `user_roles_role_id_fkey`: `FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE`
- `user_roles_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `user_roles_user_id_fkey`: `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`
- `user_roles_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_user_roles_user_company`
- `uq_user_roles_scope`

## `user_sessions`

**Business Purpose:** Active login sessions per device for revocation and security tracking.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `user_id` | `UUID` | NO | `-` |
| `device_label` | `VARCHAR(150)` | YES | `-` |
| `ip_address` | `INET` | YES | `-` |
| `user_agent` | `TEXT` | YES | `-` |
| `last_seen_at` | `TIMESTAMPTZ` | NO | `now()` |
| `expires_at` | `TIMESTAMPTZ` | NO | `-` |
| `revoked_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `user_sessions_check`: `CHECK ((expires_at > created_at))`
- `user_sessions_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `user_sessions_user_id_fkey`: `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`
- `user_sessions_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_user_sessions_user_active`

## `users`

**Business Purpose:** Authenticable user accounts scoped to a tenant.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `email` | `VARCHAR(255)` | NO | `-` |
| `password_hash` | `TEXT` | NO | `-` |
| `full_name` | `VARCHAR(150)` | NO | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `must_change_password` | `BOOLEAN` | NO | `false` |
| `last_login_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `users_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `users_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `users_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `users_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_users_tenant_active`
- `uq_users_tenant_email_active`

## `work_locations`

**Business Purpose:** Specific work sites with optional geofence coordinates and remote flag.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `branch_id` | `UUID` | YES | `-` |
| `code` | `VARCHAR(32)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `address_line` | `TEXT` | YES | `-` |
| `latitude` | `NUMERIC(9,6)` | YES | `-` |
| `longitude` | `NUMERIC(9,6)` | YES | `-` |
| `geofence_radius_m` | `INTEGER` | YES | `-` |
| `timezone` | `VARCHAR(64)` | NO | `'Asia/Jakarta'::character varying` |
| `is_remote` | `BOOLEAN` | NO | `false` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `work_locations_geofence_radius_m_check`: `CHECK (((geofence_radius_m IS NULL) OR (geofence_radius_m > 0)))`
- `work_locations_branch_id_fkey`: `FOREIGN KEY (branch_id) REFERENCES branches(id) ON DELETE SET NULL`
- `work_locations_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `work_locations_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `work_locations_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `work_locations_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `work_locations_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_work_locations_company_branch`
- `uq_work_locations_company_code_active`

## `workflow_approvals`

**Business Purpose:** Per-step approval tasks recording assigned approver, actual actor, and delegation.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `workflow_instance_id` | `UUID` | NO | `-` |
| `workflow_step_id` | `UUID` | NO | `-` |
| `step_order` | `SMALLINT` | NO | `-` |
| `assigned_approver_id` | `UUID` | NO | `-` |
| `acted_by_user_id` | `UUID` | YES | `-` |
| `delegation_id` | `UUID` | YES | `-` |
| `decision` | `VARCHAR(24)` | NO | `'pending'::character varying` |
| `comment` | `TEXT` | YES | `-` |
| `acted_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflow_approvals_decision_check`: `CHECK (((decision)::text = ANY ((ARRAY['pending'::character varying, 'approved'::character varying, 'rejected'::character varying, 'skipped'::character varying])::text[])))`
- `workflow_approvals_acted_by_user_id_fkey`: `FOREIGN KEY (acted_by_user_id) REFERENCES users(id) ON DELETE RESTRICT`
- `workflow_approvals_assigned_approver_id_fkey`: `FOREIGN KEY (assigned_approver_id) REFERENCES users(id) ON DELETE RESTRICT`
- `workflow_approvals_delegation_id_fkey`: `FOREIGN KEY (delegation_id) REFERENCES workflow_delegations(id) ON DELETE RESTRICT`
- `workflow_approvals_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflow_approvals_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE RESTRICT`
- `workflow_approvals_workflow_step_id_fkey`: `FOREIGN KEY (workflow_step_id) REFERENCES workflow_steps(id) ON DELETE RESTRICT`
- `workflow_approvals_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_workflow_approvals_inbox`
- `idx_workflow_approvals_instance`

## `workflow_conditions`

**Business Purpose:** Conditional routing rules evaluated per workflow version or step.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `workflow_version_id` | `UUID` | NO | `-` |
| `workflow_step_id` | `UUID` | YES | `-` |
| `field_name` | `VARCHAR(80)` | NO | `-` |
| `operator` | `VARCHAR(16)` | NO | `-` |
| `comparison_value` | `TEXT` | NO | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflow_conditions_operator_check`: `CHECK (((operator)::text = ANY ((ARRAY['eq'::character varying, 'neq'::character varying, 'gt'::character varying, 'gte'::character varying, 'lt'::character varying, 'lte'::character varying, 'in'::character varying])::text[])))`
- `workflow_conditions_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflow_conditions_workflow_step_id_fkey`: `FOREIGN KEY (workflow_step_id) REFERENCES workflow_steps(id) ON DELETE CASCADE`
- `workflow_conditions_workflow_version_id_fkey`: `FOREIGN KEY (workflow_version_id) REFERENCES workflow_versions(id) ON DELETE CASCADE`
- `workflow_conditions_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_workflow_conditions_version`

## `workflow_delegations`

**Business Purpose:** Time-bounded approver delegation rules.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `delegator_user_id` | `UUID` | NO | `-` |
| `delegate_user_id` | `UUID` | NO | `-` |
| `entity_type` | `VARCHAR(48)` | YES | `-` |
| `effective_from` | `TIMESTAMPTZ` | NO | `-` |
| `effective_to` | `TIMESTAMPTZ` | NO | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `reason` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflow_delegations_check`: `CHECK ((delegator_user_id <> delegate_user_id))`
- `workflow_delegations_check1`: `CHECK ((effective_to > effective_from))`
- `workflow_delegations_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `workflow_delegations_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `workflow_delegations_delegate_user_id_fkey`: `FOREIGN KEY (delegate_user_id) REFERENCES users(id) ON DELETE RESTRICT`
- `workflow_delegations_delegator_user_id_fkey`: `FOREIGN KEY (delegator_user_id) REFERENCES users(id) ON DELETE RESTRICT`
- `workflow_delegations_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflow_delegations_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_workflow_delegations_lookup`

## `workflow_histories`

**Business Purpose:** Immutable append-only history of every workflow state transition.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `workflow_instance_id` | `UUID` | NO | `-` |
| `actor_user_id` | `UUID` | YES | `-` |
| `delegation_id` | `UUID` | YES | `-` |
| `action` | `VARCHAR(32)` | NO | `-` |
| `from_status` | `VARCHAR(24)` | YES | `-` |
| `to_status` | `VARCHAR(24)` | NO | `-` |
| `comment` | `TEXT` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflow_histories_action_check`: `CHECK (((action)::text = ANY ((ARRAY['submitted'::character varying, 'approved'::character varying, 'rejected'::character varying, 'delegated'::character varying, 'cancelled'::character varying, 'escalated'::character varying])::text[])))`
- `workflow_histories_actor_user_id_fkey`: `FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE RESTRICT`
- `workflow_histories_delegation_id_fkey`: `FOREIGN KEY (delegation_id) REFERENCES workflow_delegations(id) ON DELETE RESTRICT`
- `workflow_histories_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflow_histories_workflow_instance_id_fkey`: `FOREIGN KEY (workflow_instance_id) REFERENCES workflow_instances(id) ON DELETE RESTRICT`
- `workflow_histories_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `idx_workflow_histories_instance`

## `workflow_instances`

**Business Purpose:** Running approval instance pinned to a specific workflow version and entity.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `workflow_version_id` | `UUID` | NO | `-` |
| `entity_type` | `VARCHAR(48)` | NO | `-` |
| `entity_id` | `UUID` | NO | `-` |
| `requester_user_id` | `UUID` | NO | `-` |
| `current_step_order` | `SMALLINT` | NO | `1` |
| `status` | `VARCHAR(24)` | NO | `'pending'::character varying` |
| `completed_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflow_instances_status_check`: `CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'approved'::character varying, 'rejected'::character varying, 'cancelled'::character varying])::text[])))`
- `workflow_instances_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `workflow_instances_requester_user_id_fkey`: `FOREIGN KEY (requester_user_id) REFERENCES users(id) ON DELETE RESTRICT`
- `workflow_instances_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflow_instances_workflow_version_id_fkey`: `FOREIGN KEY (workflow_version_id) REFERENCES workflow_versions(id) ON DELETE RESTRICT`
- `workflow_instances_pkey`: `PRIMARY KEY (id)`
- `workflow_instances_entity_type_entity_id_key`: `UNIQUE (entity_type, entity_id)`

**Secondary & Unique Indexes:**
- `idx_workflow_instances_company_status`
- `workflow_instances_entity_type_entity_id_key`

## `workflow_steps`

**Business Purpose:** Ordered approval stages supporting manager, role, or specific user routing.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `workflow_version_id` | `UUID` | NO | `-` |
| `step_order` | `SMALLINT` | NO | `-` |
| `name` | `VARCHAR(120)` | NO | `-` |
| `approver_type` | `VARCHAR(32)` | NO | `-` |
| `approver_role_id` | `UUID` | YES | `-` |
| `approver_user_id` | `UUID` | YES | `-` |
| `approval_mode` | `VARCHAR(16)` | NO | `'any'::character varying` |
| `sla_hours` | `INTEGER` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflow_steps_approval_mode_check`: `CHECK (((approval_mode)::text = ANY ((ARRAY['any'::character varying, 'all'::character varying])::text[])))`
- `workflow_steps_approver_type_check`: `CHECK (((approver_type)::text = ANY ((ARRAY['direct_manager'::character varying, 'department_head'::character varying, 'role'::character varying, 'specific_user'::character varying])::text[])))`
- `workflow_steps_sla_hours_check`: `CHECK (((sla_hours IS NULL) OR (sla_hours > 0)))`
- `workflow_steps_step_order_check`: `CHECK ((step_order > 0))`
- `workflow_steps_approver_role_id_fkey`: `FOREIGN KEY (approver_role_id) REFERENCES roles(id) ON DELETE RESTRICT`
- `workflow_steps_approver_user_id_fkey`: `FOREIGN KEY (approver_user_id) REFERENCES users(id) ON DELETE RESTRICT`
- `workflow_steps_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflow_steps_workflow_version_id_fkey`: `FOREIGN KEY (workflow_version_id) REFERENCES workflow_versions(id) ON DELETE CASCADE`
- `workflow_steps_pkey`: `PRIMARY KEY (id)`
- `workflow_steps_workflow_version_id_step_order_key`: `UNIQUE (workflow_version_id, step_order)`

**Secondary & Unique Indexes:**
- `workflow_steps_workflow_version_id_step_order_key`

## `workflow_versions`

**Business Purpose:** Immutable versioned workflow snapshots so historical approvals stay intact.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `workflow_id` | `UUID` | NO | `-` |
| `version_number` | `INTEGER` | NO | `-` |
| `is_published` | `BOOLEAN` | NO | `false` |
| `published_at` | `TIMESTAMPTZ` | YES | `-` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflow_versions_version_number_check`: `CHECK ((version_number > 0))`
- `workflow_versions_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `workflow_versions_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflow_versions_workflow_id_fkey`: `FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON DELETE RESTRICT`
- `workflow_versions_pkey`: `PRIMARY KEY (id)`
- `workflow_versions_workflow_id_version_number_key`: `UNIQUE (workflow_id, version_number)`

**Secondary & Unique Indexes:**
- `workflow_versions_workflow_id_version_number_key`

## `workflows`

**Business Purpose:** Configurable approval workflow definitions per entity type.

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `UUID` | NO | `gen_random_uuid()` |
| `tenant_id` | `UUID` | NO | `-` |
| `company_id` | `UUID` | NO | `-` |
| `code` | `VARCHAR(64)` | NO | `-` |
| `name` | `VARCHAR(150)` | NO | `-` |
| `entity_type` | `VARCHAR(48)` | NO | `-` |
| `is_active` | `BOOLEAN` | NO | `true` |
| `created_at` | `TIMESTAMPTZ` | NO | `now()` |
| `updated_at` | `TIMESTAMPTZ` | NO | `now()` |
| `created_by` | `UUID` | YES | `-` |
| `updated_by` | `UUID` | YES | `-` |
| `deleted_at` | `TIMESTAMPTZ` | YES | `-` |

**Constraints (PK / FK / Unique / Check / Exclusion):**
- `workflows_entity_type_check`: `CHECK (((entity_type)::text = ANY ((ARRAY['leave_application'::character varying, 'attendance_correction'::character varying, 'shift_swap'::character varying, 'expense_claim'::character varying, 'payroll_run'::character varying, 'employee_transfer'::character varying, 'job_requisition'::character varying])::text[])))`
- `workflows_company_id_fkey`: `FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT`
- `workflows_created_by_fkey`: `FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL`
- `workflows_tenant_id_fkey`: `FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT`
- `workflows_updated_by_fkey`: `FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL`
- `workflows_pkey`: `PRIMARY KEY (id)`

**Secondary & Unique Indexes:**
- `uq_workflows_company_code_active`
