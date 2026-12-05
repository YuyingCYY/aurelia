-- Rollback Aurelia Initial Database Schema (reverse dependency order)

DROP TABLE IF EXISTS job_runs;
DROP TABLE IF EXISTS ai_messages;
DROP TABLE IF EXISTS ai_conversations;
DROP TABLE IF EXISTS net_worth_snapshots;
DROP TABLE IF EXISTS fx_rates;
DROP TABLE IF EXISTS stock_watchlist;
DROP TABLE IF EXISTS stock_daily_prices;
DROP TABLE IF EXISTS stock_transactions;
DROP TABLE IF EXISTS stock_securities;
DROP TABLE IF EXISTS budgets;
DROP TABLE IF EXISTS monthly_incomes;
DROP TABLE IF EXISTS income_profiles;
DROP TABLE IF EXISTS transaction_tags;
DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS recurring_rules;
DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS accounts;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS users;
