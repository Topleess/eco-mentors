"""PostgreSQL-only acceptance tests for the rollback-only vacancy mapping.

Run from any directory: python3 infra/local/test_vacancy_industry_reassignment.py
"""
import json
from pathlib import Path
import subprocess
import time
import unittest
from uuid import uuid4

LOCAL = Path(__file__).resolve().parent
ROOT = LOCAL.parents[1]
DB = 'openmentor_vacancy_map_rehearsal'
USER = 'vacancy_rehearsal'
ENERGY = 'Энергетика, ЖКХ'
SERVICES = 'Услуги для бизнеса'
PLAN = LOCAL / 'vacancy-industry-reassignment.sql'


class ReassignmentTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.container = f'om-vacancy-map-test-{uuid4().hex[:12]}'
        subprocess.run([
            'docker', 'run', '--detach', '--name', cls.container, '--network', 'none',
            '--label', 'org.openmentor.purpose=vacancy-map-rehearsal',
            '-e', f'POSTGRES_DB={DB}', '-e', f'POSTGRES_USER={USER}',
            '-e', 'POSTGRES_HOST_AUTH_METHOD=trust', 'postgres:16-alpine',
        ], check=True, capture_output=True, text=True, timeout=60)
        cls.addClassCleanup(subprocess.run,
                            ['docker', 'rm', '--force', '--volumes', cls.container],
                            check=True, capture_output=True, timeout=30)
        info, = json.loads(subprocess.check_output(['docker', 'inspect', cls.container], text=True))
        if (info['HostConfig']['NetworkMode'] != 'none' or info['NetworkSettings']['Ports']
                or info['Config']['Labels']['org.openmentor.purpose'] != 'vacancy-map-rehearsal'):
            raise AssertionError('unsafe database container')
        # Wait for final server startup, not the temporary initdb socket server.
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline:
            ready = subprocess.run(['docker', 'exec', cls.container, 'pg_isready',
                                    '-h', '127.0.0.1', '-d', DB, '-U', USER], capture_output=True)
            if ready.returncode == 0:
                break
            time.sleep(0.15)
        else:
            raise AssertionError('disposable PostgreSQL did not become ready')
        if cls.psql('SELECT current_database(), current_user, inet_server_addr() IS NULL;') != f'{DB}|{USER}|t':
            raise AssertionError('unsafe database identity')
        migrations = sorted((ROOT / 'api' / 'migrations').glob('*.up.sql'))
        stage = [p for p in migrations if int(p.name.split('_')[0]) <= 33]
        if [int(p.name.split('_')[0]) for p in stage] != list(range(1, 34)):
            raise AssertionError('expected schema migrations 1–33')
        for migration in stage:
            cls.psql(migration.read_text())
        cls.seed = (LOCAL / 'vacancies-seed.sql').read_text()

    @classmethod
    def run_psql(cls, sql, *args):
        return subprocess.run([
            'docker', 'exec', '-i', cls.container, 'psql', '-XqAt', '-v', 'ON_ERROR_STOP=1',
            '-U', USER, '-d', DB, *args,
        ], input=sql, capture_output=True, text=True, timeout=30)

    @classmethod
    def psql(cls, sql, *args):
        result = cls.run_psql(sql, *args)
        if result.returncode:
            raise AssertionError(result.stderr)
        return result.stdout.strip()

    def setUp(self):
        self.psql('TRUNCATE vacancy_telegram_publications, telegram_vacancy_sources, vacancy_applications, vacancies;')
        self.psql(self.seed)
        self.psql("""
            UPDATE vacancies SET version=14, payload=payload || '{"sourceUrl":"https://example.test/qa-only"}'
            WHERE id='demo-vacancy-01';
            INSERT INTO vacancies (id,slug,industry_id,city_id,status,payload)
            SELECT 'unlisted-synthetic','unlisted-synthetic',industry_id,city_id,status,
                jsonb_set(payload,'{slug}','"unlisted-synthetic"') FROM vacancies WHERE id='demo-vacancy-05';
            INSERT INTO vacancies (id,slug,status,payload) VALUES
                ('qa-telegram-import','qa-telegram-import','draft','{"provenance":"manual","title":"QA ESG"}');
            INSERT INTO telegram_vacancy_sources (channel_id,message_id,vacancy_id,raw_text,photo_ids,source_url)
            VALUES (-1,1,'qa-telegram-import','Synthetic test','[]','');
        """)

    def report(self, *args):
        self.assertTrue(PLAN.is_file(), 'No reviewable reassignment plan exists')
        rows = self.psql(PLAN.read_text(), *args).splitlines()
        parsed = [line.split('|') for line in rows]
        self.assertEqual([row[0] for row in parsed], ['demo-vacancy-01', 'demo-vacancy-05', 'demo-vacancy-10'])
        return {row[0]: tuple(row[1:]) for row in parsed}

    def snapshot(self):
        return self.psql("""
            SELECT md5(jsonb_build_array(
                (SELECT jsonb_agg(to_jsonb(v) ORDER BY id) FROM vacancies v),
                (SELECT jsonb_agg(to_jsonb(i) ORDER BY id) FROM vacancy_industries i),
                (SELECT jsonb_agg(to_jsonb(c) ORDER BY industry_id) FROM vacancy_industry_choices c),
                (SELECT jsonb_agg(to_jsonb(t) ORDER BY vacancy_id) FROM telegram_vacancy_sources t),
                (SELECT jsonb_agg(to_jsonb(a) ORDER BY vacancy_id) FROM vacancy_applications a),
                (SELECT jsonb_agg(to_jsonb(p) ORDER BY vacancy_id) FROM vacancy_telegram_publications p)
            )::text);
        """)

    def test_report_only_has_exact_evidence_backed_seeds(self):
        before = self.snapshot()
        self.assertEqual(self.report(), {
            'demo-vacancy-01': (SERVICES, 'eligible', 'preview'),
            'demo-vacancy-05': (ENERGY, 'eligible', 'preview'),
            'demo-vacancy-10': (ENERGY, 'eligible', 'preview'),
        })
        self.assertEqual(self.snapshot(), before)

    def test_rehearsal_applies_and_verifies_each_exact_row_then_rolls_back(self):
        before = self.snapshot()
        report = self.report('-v', 'rehearse=on')
        self.assertTrue(all(r[1:] == ('eligible', 'rehearsed') for r in report.values()), report)
        self.assertEqual(self.snapshot(), before)
        self.assertEqual(self.report('-v', 'rehearse=on'), report)

    def test_drift_and_linked_sources_block_the_entire_batch(self):
        for change in (
            "UPDATE vacancies SET version=2 WHERE id='demo-vacancy-05'",
            "UPDATE vacancies SET payload=jsonb_set(payload,'{title}','\"Changed\"') WHERE id='demo-vacancy-05'",
            "UPDATE vacancies SET payload=jsonb_set(payload,'{provenance}','\"manual\"') WHERE id='demo-vacancy-05'",
            "UPDATE vacancies SET payload=payload - 'industryId' WHERE id='demo-vacancy-05'",
            "INSERT INTO vacancy_applications VALUES ('demo-vacancy-05','Synthetic test contact')",
            "INSERT INTO telegram_vacancy_sources VALUES (-1,2,'demo-vacancy-05','Synthetic test','[]','')",
            "INSERT INTO vacancy_telegram_publications(vacancy_id,version) VALUES ('demo-vacancy-05',1)",
            "UPDATE vacancies SET industry_id='consulting' WHERE id='demo-vacancy-05'",
            "DELETE FROM vacancies WHERE id='demo-vacancy-05'",
        ):
            with self.subTest(change=change):
                self.setUp()
                self.psql(change)
                report = self.report('-v', 'rehearse=on')
                self.assertEqual(report['demo-vacancy-05'][1], 'review_required')
                self.assertTrue(all(r[2] == 'not_rehearsed' for r in report.values()), report)

    def test_already_assigned_is_noop(self):
        self.psql("""
            UPDATE vacancies v SET industry_id=c.industry_id,
                payload=jsonb_set(v.payload,'{industryId}',to_jsonb(c.industry_id)),version=2
            FROM vacancy_industry_choices c WHERE c.sheet_name='Энергетика, ЖКХ'
              AND v.id='demo-vacancy-05';
        """)
        report = self.report('-v', 'rehearse=on')
        self.assertEqual(report['demo-vacancy-05'], (ENERGY, 'already_assigned', 'not_rehearsed'))
        self.assertEqual(report['demo-vacancy-10'], (ENERGY, 'eligible', 'rehearsed'))

    def test_bad_target_blocks_the_batch_and_does_not_fall_back(self):
        for change, undo in (
            ("UPDATE vacancy_industries i SET active=false FROM vacancy_industry_choices c WHERE c.sheet_name='Энергетика, ЖКХ' AND i.id=c.industry_id",
             "UPDATE vacancy_industries i SET active=true FROM vacancy_industry_choices c WHERE c.sheet_name='Энергетика, ЖКХ' AND i.id=c.industry_id"),
            ("UPDATE vacancy_industries i SET name='Different sector' FROM vacancy_industry_choices c WHERE c.sheet_name='Энергетика, ЖКХ' AND i.id=c.industry_id",
             "UPDATE vacancy_industries i SET name=c.sheet_name FROM vacancy_industry_choices c WHERE c.sheet_name='Энергетика, ЖКХ' AND i.id=c.industry_id"),
            ("INSERT INTO vacancy_industry_choices (industry_id,sheet_name) VALUES ('energy','Энергетика, ЖКХ')",
             "DELETE FROM vacancy_industry_choices WHERE industry_id='energy'"),
            ("UPDATE vacancy_industry_choices SET sheet_name=NULL WHERE sheet_name='Энергетика, ЖКХ'",
             "UPDATE vacancy_industry_choices c SET sheet_name=i.name FROM vacancy_industries i WHERE i.id=c.industry_id AND c.sheet_name IS NULL AND i.name='Энергетика, ЖКХ'"),
        ):
            with self.subTest(change=change):
                try:
                    self.psql(change)
                    report = self.report('-v', 'rehearse=on')
                    self.assertEqual(report['demo-vacancy-05'][1], 'target_unavailable')
                    self.assertTrue(all(r[2] == 'not_rehearsed' for r in report.values()), report)
                finally:
                    self.psql(undo)

    def test_wrong_environment_rehearsal_is_rejected(self):
        self.assertTrue(PLAN.is_file(), 'No guarded reassignment plan exists')
        before = self.snapshot()
        for prefix, options in (('SET ROLE om_api;\n', []), ('', ['-d', 'postgres']),
                                ('', ['-h', '127.0.0.1'])):
            with self.subTest(prefix=prefix, options=options):
                result = self.run_psql(prefix + PLAN.read_text(), '-v', 'rehearse=on', *options)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn('reassignment rehearsal requires the disposable database', result.stderr)
                self.assertEqual(self.snapshot(), before)


if __name__ == '__main__':
    unittest.main(verbosity=2)
