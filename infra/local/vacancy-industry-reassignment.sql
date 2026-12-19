-- psql. Default is read-only; the isolated rehearsal always rolls back.
\set ON_ERROR_STOP on
\set VERBOSITY terse
\if :{?rehearse}
\else
  \set rehearse off
\endif
\if :rehearse
  BEGIN ISOLATION LEVEL REPEATABLE READ;
  DO $$
  BEGIN
      IF current_database() <> 'openmentor_vacancy_map_rehearsal'
          OR current_user <> 'vacancy_rehearsal' OR inet_server_addr() IS NOT NULL THEN
          RAISE EXCEPTION 'reassignment rehearsal requires the disposable database and local socket';
      END IF;
  END $$;
\else
  BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
\endif
SET LOCAL statement_timeout = '5s';
SET LOCAL lock_timeout = '1s';

-- Exact evidence from infra/local/vacancies-seed.sql. Version 14 on 01 is the
-- reviewed local revision; the update does not replace the rest of its payload.
WITH manifest(id, slug, legacy_id, city_id, expected_status, expected_version, sheet_name, title, company, duty) AS (
    VALUES
    ('demo-vacancy-01', 'ecologist-consultant', 'consulting', 'city-1', 'published', 14, 'Услуги для бизнеса',
     'Эколог-консультант', 'Контур среды', 'Проверять проекты экологической документации для производственных площадок.'),
    ('demo-vacancy-05', 'energy-intern', 'energy', 'city-5', 'published', 1, 'Энергетика, ЖКХ',
     'Стажёр по энергоэффективности', 'Модель энергии', 'Помогать проводить энергетические обследования зданий.'),
    ('demo-vacancy-10', 'renewables-analyst', 'energy', 'city-10', 'draft', 1, 'Энергетика, ЖКХ',
     'Аналитик возобновляемой энергетики', 'Вектор мощности', 'Оценивать выработку и ограничения учебных проектов ВИЭ.')
), targets AS (
    SELECT c.sheet_name, min(c.industry_id) AS target_id
    FROM public.vacancy_industry_choices c JOIN public.vacancy_industries i ON i.id = c.industry_id
    WHERE c.sheet_name IN (SELECT sheet_name FROM manifest)
    GROUP BY c.sheet_name
    HAVING count(*) = 1 AND bool_and(i.active AND
        lower(btrim(regexp_replace(i.name, '[[:space:]]+', ' ', 'g'))) = lower(c.sheet_name))
), facts AS (
    SELECT m.*, t.target_id, v.payload, v.created_at, v.updated_at,
           v.version, v.industry_id,
           COALESCE(v.slug = m.slug AND v.city_id = m.city_id AND v.status = m.expected_status
              AND v.payload->>'provenance' = 'synthetic'
              AND v.payload->>'title' = m.title AND v.payload->>'company' = m.company
              AND v.payload->'responsibilities'->>0 = m.duty
              AND v.payload->>'industryId' = v.industry_id
              AND NOT EXISTS (SELECT FROM public.vacancy_applications a WHERE a.vacancy_id = v.id)
              AND NOT EXISTS (SELECT FROM public.telegram_vacancy_sources s WHERE s.vacancy_id = v.id)
              AND NOT EXISTS (SELECT FROM public.vacancy_telegram_publications p WHERE p.vacancy_id = v.id), false) AS identity_matches
    FROM manifest m
    LEFT JOIN public.vacancies v ON v.id = m.id
    LEFT JOIN targets t ON t.sheet_name = m.sheet_name
), plan AS (
    SELECT f.*,
           CASE
               WHEN NOT identity_matches THEN 'review_required'
               WHEN target_id IS NULL THEN 'target_unavailable'
               WHEN industry_id = target_id AND version > expected_version THEN 'already_assigned'
               WHEN industry_id = legacy_id AND version = expected_version
                    AND NOT EXISTS (SELECT FROM public.vacancy_industry_choices c WHERE c.industry_id = f.legacy_id)
                    THEN 'eligible'
               ELSE 'review_required'
           END AS readiness
    FROM facts f
)
\if :rehearse
, changed AS (
    UPDATE public.vacancies v
    SET industry_id = p.target_id,
        payload = jsonb_set(v.payload, '{industryId}', to_jsonb(p.target_id), false),
        version = v.version + 1, updated_at = clock_timestamp()
    FROM plan p
    WHERE p.readiness = 'eligible' AND v.id = p.id
      AND v.version = p.expected_version AND v.industry_id = p.legacy_id
      AND NOT EXISTS (SELECT FROM plan WHERE readiness NOT IN ('eligible', 'already_assigned'))
    RETURNING v.id, (v.industry_id = p.target_id
          AND v.payload = jsonb_set(p.payload, '{industryId}', to_jsonb(p.target_id), false)
          AND v.version = p.expected_version + 1 AND v.updated_at > p.updated_at
          AND v.slug = p.slug AND v.city_id = p.city_id AND v.status = p.expected_status
          AND v.created_at = p.created_at) AS verified
)
SELECT p.id AS fixture, p.sheet_name AS approved_direction, p.readiness,
       CASE WHEN c.id IS NULL THEN 'not_rehearsed' WHEN c.verified THEN 'rehearsed' ELSE 'verification_failed' END AS result
FROM plan p LEFT JOIN changed c ON c.id = p.id ORDER BY p.id;
\else
SELECT id AS fixture, sheet_name AS approved_direction, readiness, 'preview' AS result FROM plan ORDER BY id;
\endif
ROLLBACK;
