INSERT INTO stocks (symbol, name)
VALUES ('RELIANCE', 'Reliance Industries Limited'),
       ('TCS', 'Tata Consultancy Services Limited'),
       ('INFOSYS', 'Infosys Limited') ON CONFLICT (symbol) DO NOTHING;


INSERT INTO users (id)
VALUES ('00000000-0000-0000-0000-000000000001'),
       ('00000000-0000-0000-0000-000000000002') ON CONFLICT (id) DO NOTHING;


INSERT INTO ledger_accounts (code, name, account_type)
VALUES ('USER_STOCK_HOLDINGS',
        'User Stock Holdings',
        'ASSET'),
       ('STOCKY_STOCK_INVENTORY',
        'Stocky Stock Inventory',
        'ASSET'),
       ('BROKERAGE_EXPENSE',
        'Brokerage Expense',
        'EXPENSE'),
       ('STT_EXPENSE',
        'STT Expense',
        'EXPENSE'),
       ('GST_EXPENSE',
        'GST Expense',
        'EXPENSE'),
       ('STOCKY_CASH',
        'Stocky Cash',
        'ASSET') ON CONFLICT (code) DO NOTHING;