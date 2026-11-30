-- phase: expand
-- Separate new choices from historical assignments; never rewrite the dictionary or vacancy FKs.
-- On a bootstrap-owned dictionary, prepare the scoped migrator as the table owner:
-- GRANT REFERENCES (id), SELECT (id, name, active), INSERT (slug, name, active)
-- ON public.vacancy_industries TO om_migrate;
-- After verifying the clean version, revoke only the temporary grants added for this step.
-- The runner sends this file as a single batch; leave transaction control to the caller.

DO $$
BEGIN
    IF NOT (
        has_column_privilege('public.vacancy_industries', 'id', 'REFERENCES')
        AND has_column_privilege('public.vacancy_industries', 'id', 'SELECT')
        AND has_column_privilege('public.vacancy_industries', 'name', 'SELECT')
        AND has_column_privilege('public.vacancy_industries', 'active', 'SELECT')
        AND has_column_privilege('public.vacancy_industries', 'slug', 'INSERT')
        AND has_column_privilege('public.vacancy_industries', 'name', 'INSERT')
        AND has_column_privilege('public.vacancy_industries', 'active', 'INSERT')
    ) THEN
        RAISE insufficient_privilege USING
            MESSAGE = 'migration 000033: missing column privileges on public.vacancy_industries',
            HINT = 'The table owner can grant REFERENCES (id), SELECT (id, name, active) and INSERT (slug, name, active) to the migrator.';
    END IF;
END $$;

CREATE TABLE public.vacancy_industry_choices (
    industry_id text PRIMARY KEY REFERENCES public.vacancy_industries(id) ON DELETE CASCADE,
    sheet_name text
);
-- Override migration 000012's default DML. Only the API reads choices or adds IDs;
-- sheet_name is migration-owned provenance, not an application write field.
REVOKE ALL ON public.vacancy_industry_choices FROM PUBLIC, om_api, om_worker;
GRANT SELECT, INSERT (industry_id) ON public.vacancy_industry_choices TO om_api;

-- Prefer an exact active match, then a stable normalized active match. An inactive
-- match stays historical. The fallback covers rows edited since migration 000032.
WITH sheet(name) AS (VALUES
    ('Добывающая, Нефть и газ'),
    ('Нефть и газ'),
    ('Металургия'),
    ('Тяжелое машиностроение,промышленное оборудование'),
    ('Сельское хозяйство, продукты питания'),
    ('ESG'),
    ('Химическое производство, удобрения, медицина'),
    ('Строительство, недвижимость, эксплуатация, проектирование'),
    ('Логистика'),
    ('Энергетика, ЖКХ'),
    ('Услуги для бизнеса'),
    ('Государственные организации и образовательные учереждения')
), matches AS (
    SELECT s.name, existing.id
    FROM sheet s
    LEFT JOIN LATERAL (
        SELECT i.id
        FROM public.vacancy_industries i
        WHERE i.active AND lower(btrim(regexp_replace(i.name, '[[:space:]]+', ' ', 'g'))) = lower(s.name)
        ORDER BY (i.name = s.name) DESC, i.id
        LIMIT 1
    ) existing ON true
), added AS (
    INSERT INTO public.vacancy_industries (slug, name, active)
    SELECT 'entry-' || gen_random_uuid()::text, name, true FROM matches WHERE id IS NULL
    RETURNING id, name
)
INSERT INTO public.vacancy_industry_choices (industry_id, sheet_name)
SELECT id, name FROM matches WHERE id IS NOT NULL
UNION ALL
SELECT id, name FROM added;
