DROP TABLE IF EXISTS trip_settlements;
DROP TABLE IF EXISTS trip_expense_shares;
DROP TABLE IF EXISTS trip_expenses;
DROP TABLE IF EXISTS trip_participants;
DROP TABLE IF EXISTS trips;

ALTER TABLE transactions DROP CONSTRAINT IF EXISTS transactions_source_check;
ALTER TABLE transactions
    ADD CONSTRAINT transactions_source_check
    CHECK (source IN ('MANUAL', 'RECURRING', 'IMPORT'));
