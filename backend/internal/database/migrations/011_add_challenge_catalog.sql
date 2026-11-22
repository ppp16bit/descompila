CREATE TABLE challenge_catalog_templates (
    key TEXT PRIMARY KEY,
    seed_title TEXT NOT NULL UNIQUE,
    position INTEGER UNIQUE CHECK (position IS NULL OR position > 0)
);

INSERT INTO challenge_catalog_templates (key, seed_title, position) VALUES
    ('hello', 'Olá, mundo', 1),
    ('sum', 'Somando dois números', 2),
    ('variables', 'Variáveis e tipos', 3),
    ('swap', 'Troca de valores', 4),
    ('parity', 'Par ou ímpar', 5),
    ('maximum', 'Maior de dois números', 6),
    ('eligibility', 'Pode participar?', 7),
    ('table', 'Tabuada', 8),
    ('grade', 'Nota e conceito', 9),
    ('series_sum', 'Soma até N', 10),
    ('prime', 'Número primo', 11),
    ('factorial', 'Fatorial', 12),
    ('fibonacci', 'Sequência de Fibonacci', 13),
    ('average', 'Média de notas', 14),
    ('countdown', 'Contagem regressiva', 15),
    ('even_sum', 'Soma dos pares', 16),
    ('double', 'Dobro de um número', NULL),
    ('triple', 'Triplo de um número', NULL);

ALTER TABLE challenges ADD COLUMN catalog_key TEXT REFERENCES challenge_catalog_templates(key);

UPDATE challenges
SET catalog_key = (SELECT key FROM challenge_catalog_templates WHERE seed_title = challenges.title)
WHERE class_id IS NULL AND title IN (SELECT seed_title FROM challenge_catalog_templates);
