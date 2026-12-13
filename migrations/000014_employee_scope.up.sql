DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['attendance_records','attendance_checkins','attendance_corrections',
    'leave_applications','leave_balances','leave_allocations','leave_ledger_entries',
    'expense_claims','salary_slips','payroll_runs'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
    EXECUTE format('CREATE POLICY company_boundary ON %I USING (
      tenant_id = nullif(split_part(current_setting(''rukuno.company_scope'',true),'':'',1),'''')::uuid
      AND company_id = nullif(split_part(current_setting(''rukuno.company_scope'',true),'':'',2),'''')::uuid
    )',t);
  END LOOP;
END $$;
