DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['attendance_records','attendance_checkins','attendance_corrections',
    'leave_applications','leave_balances','leave_allocations','leave_ledger_entries',
    'expense_claims','salary_slips','payroll_runs'] LOOP
    EXECUTE format('DROP POLICY company_boundary ON %I',t);
    EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY',t);
  END LOOP;
END $$;
