-- Down Migration 000011: Expense Management
DROP TABLE IF EXISTS expense_reimbursements;
DROP TABLE IF EXISTS expense_attachments;
DROP TABLE IF EXISTS expense_claim_items;
DROP TABLE IF EXISTS expense_claims;
DROP TABLE IF EXISTS expense_categories;
