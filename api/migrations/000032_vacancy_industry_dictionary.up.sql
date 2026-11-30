-- phase: expand
-- Client industry spreadsheet (gid=0, row 2). Keep existing names, IDs and assignments.
-- Inactive matches stay inactive and may still be referenced by vacancies.
-- Only an already-selectable match suppresses a new active choice.
DO $$
BEGIN
    IF NOT (
        has_column_privilege('public.vacancy_industries', 'name', 'SELECT')
        AND has_column_privilege('public.vacancy_industries', 'active', 'SELECT')
        AND has_column_privilege('public.vacancy_industries', 'slug', 'INSERT')
        AND has_column_privilege('public.vacancy_industries', 'name', 'INSERT')
        AND has_column_privilege('public.vacancy_industries', 'active', 'INSERT')
    ) THEN
        RAISE insufficient_privilege USING
            MESSAGE = 'migration 000032: missing column privileges on public.vacancy_industries; see docs/runbooks/database-identities.md',
            HINT = 'The table owner can grant SELECT (name, active) and INSERT (slug, name, active) to the migrator.';
    END IF;
END $$;

INSERT INTO public.vacancy_industries (slug, name, active)
SELECT 'entry-' || gen_random_uuid()::text, seed.name, true
FROM (VALUES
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
) AS seed(name)
WHERE NOT EXISTS (
    SELECT 1 FROM public.vacancy_industries AS existing
    WHERE existing.active
      AND lower(btrim(regexp_replace(existing.name, '[[:space:]]+', ' ', 'g'))) = lower(seed.name)
);
