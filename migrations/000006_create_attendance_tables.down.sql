-- Down Migration 000006: Attendance Management
DROP TABLE IF EXISTS attendance_exceptions;
DROP TABLE IF EXISTS attendance_corrections;
DROP TABLE IF EXISTS attendance_checkins;
DROP TABLE IF EXISTS attendance_records;
DROP TABLE IF EXISTS attendance_policy_rules;
DROP TABLE IF EXISTS attendance_policies;
