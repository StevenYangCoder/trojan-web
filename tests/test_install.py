"""使用临时目录和模拟 systemd 验证安装事务，不触碰宿主服务。"""
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import tarfile
import tempfile
import unittest
import zipfile

REPO = Path(__file__).resolve().parents[1]


class InstallerTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='trojan-installer-')
        self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name)
        self.root = self.base / 'root'
        self.work = self.base / 'work'
        self.tools = self.base / 'tools'
        self.work.mkdir()
        self.tools.mkdir()
        self.state = self.base / 'services.json'
        self.state.write_text(json.dumps({'trojan': {'active': True, 'enabled': True}, 'trojan-web': {'active': True, 'enabled': True}, 'trojan-fallback': {'active': True, 'enabled': True}}))
        systemctl = self.tools / 'systemctl'
        systemctl.write_text('''#!/usr/bin/env python3
import json,os,pathlib,sys
p=pathlib.Path(os.environ['TEST_SERVICE_STATE']); data=json.loads(p.read_text())
action=sys.argv[1]; names=[n for n in sys.argv[2:] if not n.startswith('-')]
if action=='reset-failed' and any(not (pathlib.Path(os.environ['TEST_ROOT'])/'etc/systemd/system'/(n+'.service')).exists() for n in names):sys.exit(5)
if action=='stop' and any(not (pathlib.Path(os.environ['TEST_ROOT'])/'etc/systemd/system'/(n+'.service')).exists() and not data[n]['active'] for n in names):sys.exit(5)
if action in ('is-active','is-enabled'):
    field='active' if action=='is-active' else 'enabled'
    sys.exit(0 if all(data[n][field] for n in names) else 1)
if action in ('start','stop','enable','disable'):
    field='active' if action in ('start','stop') else 'enabled'
    for n in names:data[n][field]=action in ('start','enable')
p.write_text(json.dumps(data))
''')
        systemctl.chmod(0o700)
        self.env = dict(os.environ, PATH=str(self.tools) + os.pathsep + os.environ['PATH'], TEST_SERVICE_STATE=str(self.state), TEST_ROOT=str(self.root), TEST_WORK=str(self.work), INSTALLER=str(REPO / 'install.sh'))
        self.old = {
            'usr/local/bin/trojan': b'old-manager',
            'usr/bin/trojan/trojan': b'old-core',
            'usr/local/lib/trojan-web/install.sh': b'old-installer',
            'usr/local/etc/trojan/config.json': b'{"mysql":{"password":"keep-password"},"web_user_routing":{"keep":true}}\n',
            'etc/trojan-web/service.env': b'TROJAN_WEB_ORIGINS=https://panel.example.com\nCUSTOM_VALUE=keep\n',
            'etc/trojan-web/install-state.json': b'{"bind":"127.0.0.1","port":"8080","mode":"bundled"}\n',
            'etc/systemd/system/trojan-web.service': b'old-web-service\n',
            'etc/systemd/system/trojan.service': b'old-core-service\n',
            'etc/systemd/system/trojan-fallback.service': b'old-fallback-service\n',
            'var/lib/trojan-manager/state': b'keep-admin-and-jwt',
        }

    def run_shell(self, script, success=True, allow_stderr=False):
        prelude = '''source "$INSTALLER"
set_paths "$TEST_ROOT"
TASK_TEMP="$TEST_WORK"
WEB_VERSION=v0.1.0-user-routing.2
CORE_VERSION=v0.1.0-user-routing.1
WEB_BIND=127.0.0.1
WEB_PORT=8080
WEB_MODE=bundled
FALLBACK_PORT=18080
FALLBACK_ENABLED=true
CANDIDATE_CONFIG="$TASK_TEMP/config.json"
'''
        result = subprocess.run(['bash', '-c', prelude + script], env=self.env, text=True, capture_output=True)
        if success:
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            if not allow_stderr:
                self.assertEqual(result.stderr, "", result.stderr)
        else:
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
        return result

    def old_install(self):
        for name, data in self.old.items():
            path = self.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)

    def candidates(self):
        (self.work / 'manager').write_bytes(b'new-manager')
        (self.work / 'core').write_bytes(b'new-core')
        (self.work / 'installer').write_bytes(b'new-installer')
        (self.work / 'config.json').write_text('{"mysql":{"password":"initial-secret"}}\n')

    def seed_backups(self):
        root=self.root / 'var/backups/trojan-web'
        root.mkdir(parents=True,exist_ok=True)
        for i in range(5):
            folder=root / f'2020010{i+1}T000000Z.ABC123'
            folder.mkdir()
            (folder / 'MANAGER_BIN').write_text('old binary')
        return root

    def test_success_prunes_only_old_backups(self):
        self.old_install()
        self.candidates()
        root=self.seed_backups()
        (root / 'manual-copy').mkdir()
        outside=self.base / 'outside'
        outside.mkdir()
        (outside / 'keep').write_text('keep')
        (root / '20190101T000000Z.LINK00').symlink_to(outside,target_is_directory=True)
        self.run_shell('ACTION=update\ntrap cleanup EXIT\nhealth_check() { return 0; }\napply_install\n')
        backups=[p for p in root.iterdir() if p.is_dir() and not p.is_symlink() and p.name!='manual-copy']
        self.assertEqual(len(backups),3)
        self.assertTrue((root/'20200104T000000Z.ABC123').exists())
        self.assertTrue((root/'20200105T000000Z.ABC123').exists())
        self.assertTrue((root/'manual-copy').exists())
        self.assertTrue((outside/'keep').exists())

    def test_cleanup_failure_does_not_rollback_success(self):
        self.old_install()
        self.candidates()
        self.seed_backups()
        script='ACTION=update\ntrap cleanup EXIT\nhealth_check() { return 0; }\nprune_backups() { return 1; }\napply_install\n'
        result=self.run_shell(script,allow_stderr=True)
        self.assertEqual(result.returncode,0,result.stderr)
        self.assertIn('旧备份清理失败',result.stderr)
        self.assertEqual((self.root/'usr/local/bin/trojan').read_bytes(),b'new-manager')

    def test_failed_update_keeps_all_backups(self):
        self.old_install()
        self.candidates()
        root=self.seed_backups()
        self.run_shell('ACTION=update\ntrap cleanup EXIT\nhealth_check() { return 1; }\napply_install\n',success=False)
        self.assertEqual(len(list(root.iterdir())),6)
        self.assertEqual((self.root/'usr/local/bin/trojan').read_bytes(),b'old-manager')

    def test_without_health_check_keeps_all_backups(self):
        self.old_install()
        self.candidates()
        root=self.seed_backups()
        self.state.write_text(json.dumps({name:{'active':False,'enabled':False} for name in ('trojan','trojan-web','trojan-fallback')}))
        self.run_shell('ACTION=update\nNO_START=1\ntrap cleanup EXIT\nhealth_check() { exit 99; }\napply_install\n')
        self.assertEqual(len(list(root.iterdir())),6)

    def test_update_preserves_config_accounts_and_routing(self):
        self.old_install()
        self.candidates()
        self.run_shell('''ACTION=update
trap cleanup EXIT
health_check() { return 0; }
prepare_config
apply_install
''')
        self.assertEqual((self.root / 'usr/local/bin/trojan').read_bytes(), b'new-manager')
        self.assertEqual((self.root / 'usr/local/etc/trojan/config.json').read_bytes(), self.old['usr/local/etc/trojan/config.json'])
        self.assertEqual((self.root / 'var/lib/trojan-manager/state').read_bytes(), b'keep-admin-and-jwt')
        self.assertIn('TROJAN_CORE_BIN=', (self.root / 'etc/trojan-web/service.env').read_text())
        self.assertIn('TROJAN_WEB_ORIGINS=https://panel.example.com', (self.root / 'etc/trojan-web/service.env').read_text())
        self.assertIn('CUSTOM_VALUE=keep', (self.root / 'etc/trojan-web/service.env').read_text())
        backups = list((self.root / 'var/backups/trojan-web').iterdir())
        self.assertEqual(len(backups), 1)
        self.assertEqual(stat.S_IMODE(backups[0].stat().st_mode), 0o700)
        self.assertEqual((backups[0] / 'CONFIG_FILE').read_bytes(), self.old['usr/local/etc/trojan/config.json'])

    def test_failed_health_check_restores_entire_install(self):
        self.old_install()
        self.candidates()
        result = self.run_shell('''ACTION=update
trap cleanup EXIT
health_check() { return 1; }
apply_install
''', success=False)
        self.assertIn('正在恢复', result.stderr)
        for name, expected in self.old.items():
            self.assertEqual((self.root / name).read_bytes(), expected, name)
        self.assertTrue(all(v['active'] and v['enabled'] for v in json.loads(self.state.read_text()).values()))
        self.assertTrue(list((self.root / 'var/backups/trojan-web').glob('*/failed/MANAGER_BIN')))

    def test_first_install_registers_services_and_initial_admin_data(self):
        self.state.write_text(json.dumps({n: {'active': False, 'enabled': False} for n in ('trojan', 'trojan-web', 'trojan-fallback')}))
        self.candidates()
        data = self.work / 'initial-data'
        data.mkdir()
        (data / 'admin').write_bytes(b'initial-admin-hash')
        self.run_shell('''ACTION=install
trap cleanup EXIT
health_check() { return 0; }
apply_install
''')
        self.assertEqual((self.root / 'var/lib/trojan-manager/admin').read_bytes(), b'initial-admin-hash')
        self.assertEqual(stat.S_IMODE((self.root / 'usr/local/etc/trojan/config.json').stat().st_mode), 0o600)
        self.assertIn('web --host 127.0.0.1 --port 8080', (self.root / 'etc/systemd/system/trojan-web.service').read_text())
        self.assertEqual(json.loads((self.root / 'etc/trojan-web/install-state.json').read_text())['web_version'], 'v0.1.0-user-routing.2')

    def test_failed_first_install_quarantines_new_state(self):
        self.state.write_text(json.dumps({n: {'active': False, 'enabled': False} for n in ('trojan', 'trojan-web', 'trojan-fallback')}))
        self.candidates()
        (self.work / 'initial-data').mkdir()
        (self.work / 'initial-data/admin').write_bytes(b'new-admin')
        self.run_shell('''ACTION=install
trap cleanup EXIT
health_check() { return 1; }
apply_install
''', success=False)
        self.assertFalse((self.root / 'usr/local/bin/trojan').exists())
        self.assertFalse((self.root / 'usr/local/etc/trojan/config.json').exists())
        self.assertTrue(list((self.root / 'var/backups/trojan-web').glob('*/failed/DATA_DIR/admin')))
        self.assertTrue(all(not v['active'] and not v['enabled'] for v in json.loads(self.state.read_text()).values()))

    def test_no_start_update_preserves_stopped_services(self):
        self.old_install()
        self.candidates()
        self.state.write_text(json.dumps({n: {'active': False, 'enabled': False} for n in ('trojan', 'trojan-web', 'trojan-fallback')}))
        self.run_shell("ACTION=update\nNO_START=1\ntrap cleanup EXIT\napply_install\n")
        self.assertTrue(all(not v['active'] and not v['enabled'] for v in json.loads(self.state.read_text()).values()))

    def test_failure_during_replacement_restores_old_files(self):
        self.old_install()
        self.candidates()
        self.run_shell("ACTION=update\ntrap cleanup EXIT\nwrite_services() { return 1; }\napply_install\n", success=False)
        for name, expected in self.old.items():
            self.assertEqual((self.root / name).read_bytes(), expected, name)

    def test_checksum_failure_happens_before_service_changes(self):
        self.old_install()
        (self.work / 'manifest').write_text('0' * 64 + '  package.tar.gz\n')
        (self.work / 'payload').write_bytes(b'tampered')
        self.run_shell('''download() {
case "$1" in */SHA256SUMS) cp "$TASK_TEMP/manifest" "$2" ;; *) cp "$TASK_TEMP/payload" "$2" ;; esac
}
download_verified StevenYangCoder/trojan-web v0.1.0-user-routing.2 package.tar.gz "$TASK_TEMP/download"
''', success=False)
        for name, expected in self.old.items():
            self.assertEqual((self.root / name).read_bytes(), expected)
        self.assertTrue(all(v['active'] for v in json.loads(self.state.read_text()).values()))

    def test_symlink_archive_is_not_executed_or_extracted(self):
        with tarfile.open(self.work / 'unsafe.tar.gz', 'w:gz') as archive:
            member = tarfile.TarInfo('./trojan')
            member.type = tarfile.SYMTYPE
            member.linkname = '/etc/passwd'
            archive.addfile(member)
        self.run_shell('extract_binary "$TASK_TEMP/unsafe.tar.gz" tar trojan "$TASK_TEMP/manager"\n', success=False)
        self.assertFalse((self.work / 'manager').exists())

    def test_zip_selects_only_regular_core_binary(self):
        with zipfile.ZipFile(self.work / 'safe.zip', 'w') as archive:
            archive.writestr('trojan-go', b'core')
            archive.writestr('../../outside', b'not extracted')
        self.run_shell('extract_binary "$TASK_TEMP/safe.zip" zip trojan-go "$TASK_TEMP/core"\n')
        self.assertEqual((self.work / 'core').read_bytes(), b'core')
        self.assertFalse((self.base / 'outside').exists())

    def release_row(self, tag, preview=False, draft=False, complete=True):
        names = ['package', 'SHA256SUMS', 'install.sh'] if complete else ['package']
        return {'tag_name': tag, 'prerelease': preview, 'draft': draft,
                'assets': [{'name': name, 'state': 'uploaded'} for name in names]}

    def selection_candidates(self, rows, menu=False, success=True):
        (self.work / 'metadata').write_text(json.dumps(rows))
        return self.run_shell('release_candidates "$TASK_TEMP/metadata" package "" StevenYangCoder/trojan-web '+str(int(menu))+'\n', success=success)

    def test_default_latest_complete_stable_ignores_preview_draft_and_missing_assets(self):
        rows = [self.release_row('v9.0.0', draft=True), self.release_row('v8.0.0', complete=False),
                self.release_row('v2.0.0-dev.1', preview=True), self.release_row('v1.0.0')]
        self.assertEqual(self.selection_candidates(rows).stdout.strip(), 'v1.0.0')

    def test_latest_stable_uses_numeric_semver_instead_of_api_or_lexical_order(self):
        rows = [self.release_row('v1.9.0'), self.release_row('v1.10.0'), self.release_row('v1.2.0')]
        rows[0]['published_at'] = '2026-12-20T00:00:00Z'
        self.assertEqual(self.selection_candidates(rows).stdout.strip(), 'v1.10.0')

    def test_preview_menu_only_contains_versions_above_latest_complete_stable(self):
        rows = [self.release_row('v1.2.0'), self.release_row('v1.3.0', complete=False),
                self.release_row('v1.1.0-dev.9', preview=True), self.release_row('v1.2.0-dev.10', preview=True),
                self.release_row('v1.2.1-dev.1', preview=True), self.release_row('v1.3.0-dev.9', preview=True),
                self.release_row('v1.3.0-dev.10', preview=True), self.release_row('v1.4.0-dev.1', preview=True, draft=True),
                self.release_row('v1.5.0-dev.1', preview=True, complete=False), self.release_row('v9.0.0-dev.1')]
        tags = [line.split('|')[0] for line in self.selection_candidates(rows, menu=True).stdout.splitlines()]
        self.assertEqual(tags, ['v1.2.0', 'v1.3.0-dev.10', 'v1.3.0-dev.9', 'v1.2.1-dev.1'])

    def test_no_stable_does_not_implicitly_install_preview(self):
        self.selection_candidates([self.release_row('v2.0.0-dev.1', preview=True)], success=False)

    def test_explicit_historical_version_remains_available_and_exact(self):
        (self.work / 'metadata').write_text(json.dumps(self.release_row('v0.1.0-user-routing.10', preview=True)))
        result = self.run_shell('release_candidates "$TASK_TEMP/metadata" package v0.1.0-user-routing.10 StevenYangCoder/trojan-web\n')
        self.assertEqual(result.stdout.strip(), 'v0.1.0-user-routing.10')
        self.run_shell('release_candidates "$TASK_TEMP/metadata" package v0.1.0-user-routing.9 StevenYangCoder/trojan-web\n', success=False)

    def test_interactive_selection_defaults_stable_and_can_choose_newer_preview(self):
        rows = [self.release_row('v1.0.0'), self.release_row('v1.1.0-dev.1', preview=True)]
        (self.work / 'metadata').write_text(json.dumps(rows))
        script = """SELECT_VERSION=1
download() { cp "$TASK_TEMP/metadata" "$2"; }
prompt() { printf -v "$1" '%s' "$TEST_SELECTION"; }
resolve_version StevenYangCoder/trojan-web "" package 2>"$TASK_TEMP/menu"
"""
        for choice, expected in [('1','v1.0.0'),('2','v1.1.0-dev.1')]:
            self.env['TEST_SELECTION'] = choice
            self.assertEqual(self.run_shell(script).stdout.strip(), expected)
        self.env['TEST_SELECTION'] = '3'
        self.run_shell(script, success=False)

    def test_pagination_finds_stable_after_full_page_of_previews(self):
        (self.work / 'page1').write_text(json.dumps([self.release_row('v2.0.0-dev.'+str(i+1), preview=True) for i in range(100)]))
        (self.work / 'page2').write_text(json.dumps([self.release_row('v1.0.0')]))
        script = """download() {
case "$1" in
*'&page=1') cp "$TASK_TEMP/page1" "$2" ;;
*'&page=2') cp "$TASK_TEMP/page2" "$2" ;;
*) return 1 ;;
esac
}
resolve_version StevenYangCoder/trojan-web "" package
"""
        self.assertEqual(self.run_shell(script).stdout.strip(), 'v1.0.0')

    def test_release_version_accepts_stable_and_dev_preview(self):
        script = REPO / 'scripts/validate-release-version.py'
        for value in ['v1.2.3', 'v0.2.0', 'v10.23.16', 'v1.3.0-dev.1']:
            result = subprocess.run(['python3', str(script), value], text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout.strip(), value)
        for value in ['v0.1.0-user-routing.10', 'v1.2', 'v1.2.3.20260413125912', 'v1.2.3-beta', 'v01.2.3']:
            result = subprocess.run(['python3', str(script), value], text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0, value)

    def test_interactive_configuration_uses_private_fallback_and_escapes_password(self):
        self.env['TEST_PASSWORD'] = "special'\"!$汉字"
        self.run_shell('''prompt() {
case "$1" in
certificate) printf -v "$1" '%s' /etc/example.crt ;;
private_key) printf -v "$1" '%s' /etc/example.key ;;
domain) printf -v "$1" '%s' example.com ;;
core_port) printf -v "$1" '%s' 443 ;;
db_host) printf -v "$1" '%s' 127.0.0.1 ;;
db_port) printf -v "$1" '%s' 3306 ;;
db_name|db_user) printf -v "$1" '%s' trojan ;;
db_password) printf -v "$1" '%s' "$TEST_PASSWORD" ;;
esac
}
prepare_config
''')
        config = json.loads((self.work / 'config.json').read_text())
        self.assertEqual(config['remote_addr'], '127.0.0.1')
        self.assertEqual(config['remote_port'], 18080)
        self.assertEqual(config['mysql']['password'], self.env['TEST_PASSWORD'])

    def test_migration_cleanup_preserves_database_directories_config_and_admin(self):
        self.old_install()
        mysql_directory = self.root / 'home/mariadb'
        mysql_directory.mkdir(parents=True)
        (mysql_directory / 'db-data').write_bytes(b'never-delete-mysql')
        dropin = self.root / 'etc/systemd/system/trojan.service.d'
        dropin.mkdir()
        (dropin / 'legacy.conf').write_text('legacy override')
        self.env['MIGRATION'] = str(REPO / 'migrate.sh')
        self.run_shell('''source "$MIGRATION"
backup_files
migration_clean_old_files
''')
        self.assertFalse((self.root / 'usr/local/bin/trojan').exists())
        self.assertFalse(dropin.exists())
        self.assertEqual((self.root / 'usr/local/etc/trojan/config.json').read_bytes(), self.old['usr/local/etc/trojan/config.json'])
        self.assertEqual((self.root / 'var/lib/trojan-manager/state').read_bytes(), b'keep-admin-and-jwt')
        self.assertEqual((mysql_directory / 'db-data').read_bytes(), b'never-delete-mysql')

    def test_failed_migration_restores_legacy_install_and_dropins(self):
        self.old_install()
        self.env['MIGRATION'] = str(REPO / 'migrate.sh')
        dropin = self.root / 'etc/systemd/system/trojan.service.d'
        dropin.mkdir()
        (dropin / 'legacy.conf').write_text('legacy override')
        (self.work / 'retained-config.json').write_bytes(self.old['usr/local/etc/trojan/config.json'])
        self.run_shell('''source "$MIGRATION"
MIG_TEMP="$TASK_TEMP"
MIG_SOURCE_DATA="$DATA_DIR"
trap migration_cleanup EXIT
migration_execute() { return 1; }
migration_apply
''', success=False)
        for name, expected in self.old.items():
            self.assertEqual((self.root / name).read_bytes(), expected, name)
        self.assertEqual((dropin / 'legacy.conf').read_text(), 'legacy override')

    def test_migration_identifies_db_alias_without_printing_password(self):
        source = self.work / 'old-config.json'
        source.write_text(json.dumps({'mysql': {'enabled': True, 'db': 'original_database', 'server_addr': 'db.example.com', 'server_port': 3306, 'username': 'old_user', 'password': 'private-never-print'}, 'local_port': 443, 'ssl': {'cert': '/cert.pem', 'key': '/key.pem'}}))
        self.env['MIGRATION'] = str(REPO / 'migrate.sh')
        self.env['OLD_CONFIG'] = str(source)
        result = self.run_shell('''source "$MIGRATION"
MIG_TEMP="$TASK_TEMP"
MIG_SOURCE_CONFIG="$OLD_CONFIG"
MIG_NEW_WEB_PORT=8081
migration_config
''')
        self.assertIn('original_database', result.stdout)
        self.assertNotIn('private-never-print', result.stdout + result.stderr)
        retained = json.loads((self.work / 'retained-config.json').read_text())
        self.assertEqual(retained['mysql']['database'], 'original_database')
        self.assertEqual(retained['mysql']['password'], 'private-never-print')
        self.assertEqual(json.loads(source.read_text())['mysql']['db'], 'original_database')

    def test_migration_remaps_old_management_fallback_only(self):
        source = self.work / 'old-config.json'
        config = {'mysql': {'enabled': True, 'database': 'same_database', 'server_addr': 'db.example.com', 'username': 'old_user', 'password': 'kept'}, 'local_port': 443, 'remote_addr': '127.0.0.1', 'remote_port': 80, 'ssl': {'cert': '/same-cert.pem', 'key': '/same-key.pem'}}
        source.write_text(json.dumps(config))
        self.env['MIGRATION'] = str(REPO / 'migrate.sh')
        self.env['OLD_CONFIG'] = str(source)
        self.run_shell('''source "$MIGRATION"
MIG_TEMP="$TASK_TEMP"
MIG_SOURCE_CONFIG="$OLD_CONFIG"
MIG_LEGACY_WEB_PORT=80
MIG_NEW_WEB_PORT=80
MIG_LEGACY_WEB_HOST=0.0.0.0
MIG_FALLBACK_PORT=18080
migration_config
''')
        retained = json.loads((self.work / 'retained-config.json').read_text())
        self.assertEqual(retained['remote_port'], 80)
        self.assertEqual(retained['local_port'], 443)
        self.assertEqual(retained['mysql'], config['mysql'])
        self.assertEqual(retained['ssl'], config['ssl'])
        self.assertEqual(json.loads(source.read_text()), config)
        self.run_shell('''source "$MIGRATION"
MIG_TEMP="$TASK_TEMP"
MIG_SOURCE_CONFIG="$OLD_CONFIG"
MIG_LEGACY_WEB_PORT=80
MIG_NEW_WEB_PORT=8080
MIG_LEGACY_WEB_HOST=192.0.2.1
MIG_FALLBACK_PORT=18080
migration_config
''')
        self.assertEqual(json.loads((self.work / 'retained-config.json').read_text())['remote_port'], 80)

    def test_migration_detects_original_management_endpoint(self):
        self.env['MIGRATION'] = str(REPO / 'migrate.sh')
        result = self.run_shell('''source "$MIGRATION"
systemctl() { printf '%s' '{ path=/usr/local/bin/trojan ; argv[]=/usr/local/bin/trojan web --host 127.0.0.1 --port 8081 ; }'; }
migration_detect_web_port
printf '%s:%s' "$MIG_NEW_WEB_HOST" "$MIG_NEW_WEB_PORT"
''')
        self.assertEqual(result.stdout, '127.0.0.1:8081')

    def test_explicit_migration_management_port_updates_only_matching_fallback(self):
        source = self.work / 'config.json'
        source.write_text(json.dumps({'mysql': {'enabled': True, 'database': 'same', 'server_addr': '127.0.0.1', 'username': 'same'}, 'local_port': 8443, 'remote_addr': '127.0.0.1', 'remote_port': 8081}))
        self.env['MIGRATION'] = str(REPO / 'migrate.sh')
        self.env['OLD_CONFIG'] = str(source)
        self.run_shell('''source "$MIGRATION"
MIG_TEMP="$TASK_TEMP"
MIG_SOURCE_CONFIG="$OLD_CONFIG"
MIG_LEGACY_WEB_HOST=127.0.0.1
MIG_LEGACY_WEB_PORT=8081
MIG_NEW_WEB_PORT=8082
migration_config
''')
        retained = json.loads((self.work / 'retained-config.json').read_text())
        self.assertEqual(retained['remote_port'], 8082)
        self.assertEqual(retained['local_port'], 8443)

    def test_piped_entrypoints_and_file_entrypoints_show_help(self):
        for name in ('install.sh', 'migrate.sh'):
            script = (REPO / name).read_text()
            for command, stdin in ((['bash', '-s', '--', '--help'], script), (['bash', str(REPO / name), '--help'], None)):
                with self.subTest(script=name, command=command):
                    result = subprocess.run(command, input=stdin, env=self.env, text=True, capture_output=True)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertIn('用法', result.stdout)
                    self.assertEqual(result.stderr, '')

    def test_sourcing_entrypoints_does_not_execute_installation(self):
        for name in ('install.sh', 'migrate.sh'):
            with self.subTest(script=name):
                result = subprocess.run(['bash', '-c', 'source "$1"; printf "sourced-only"', 'test', str(REPO / name)], env=self.env, text=True, capture_output=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout, 'sourced-only')
                self.assertEqual(result.stderr, '')

    def test_migration_style_install_adds_no_fallback_listener(self):
        self.old_install()
        self.candidates()
        self.run_shell('ACTION=update\nFALLBACK_ENABLED=false\nWEB_PORT=8081\ntrap cleanup EXIT\nhealth_check() { return 0; }\napply_install\n')
        self.assertIn('--port 8081', (self.root / 'etc/systemd/system/trojan-web.service').read_text())
        self.assertNotIn('trojan-fallback.service', (self.root / 'etc/systemd/system/trojan.service').read_text())
        self.assertFalse(json.loads(self.state.read_text())['trojan-fallback']['active'])
        self.assertEqual(json.loads((self.root / 'etc/trojan-web/install-state.json').read_text())['fallback_enabled'], 'false')

    def test_update_rejects_config_overwrite(self):
        self.old_install()
        self.run_shell('CONFIG_SOURCE=/a/new/config\nprepare_config\n', success=False)
        self.assertEqual((self.root / 'usr/local/etc/trojan/config.json').read_bytes(), self.old['usr/local/etc/trojan/config.json'])


if __name__ == '__main__':
    unittest.main()
