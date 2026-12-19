"""仅在一次性 CI 数据库中验证历史表和历史用户完全沿用。"""
import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

if os.environ.get('GITHUB_ACTIONS') != 'true':
    raise SystemExit('只能用于一次性 GitHub Actions 数据库')
container = os.environ.get('MYSQL_TEST_CONTAINER_ID')
if not container:
    raise SystemExit('缺少测试数据库容器标识')


def query(statement):
    result = subprocess.run(['docker', 'exec', '-i', '-e', 'MYSQL_PWD=installer-database-test-only', container,
                             'mysql', '-uroot', '--batch', '--raw', '--skip-column-names', 'trojan_installer_test'],
                            input=statement, text=True, capture_output=True, check=True)
    return result.stdout


def snapshot():
    return {'schema': query('SHOW CREATE TABLE users;'), 'rows': query('SELECT * FROM users ORDER BY id;')}


path = Path(sys.argv[2])
if sys.argv[1] == 'seed':
    password_hash = hashlib.sha224(b'historical-client-password').hexdigest()
    shown = base64.b64encode(b'historical-client-password').decode()
    query('''CREATE TABLE users (
        id INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
        legacy_note VARCHAR(80) NOT NULL DEFAULT '',
        username VARCHAR(64) NOT NULL,
        password CHAR(56) NOT NULL,
        passwordShow VARCHAR(255) NOT NULL,
        quota BIGINT NOT NULL DEFAULT 0,
        download BIGINT UNSIGNED NOT NULL DEFAULT 0,
        upload BIGINT UNSIGNED NOT NULL DEFAULT 0,
        useDays INT DEFAULT 0,
        expiryDate CHAR(10) DEFAULT '', INDEX(password)
    ) DEFAULT CHARSET=utf8mb4;
    INSERT INTO users(id,legacy_note,username,password,passwordShow,quota,download,upload,useDays,expiryDate)
    VALUES (41,'unchanged legacy metadata','historical_user','%s','%s',-1,123456,654321,30,'2099-12-31');
    ''' % (password_hash, shown))
    path.write_text(json.dumps(snapshot()))
    print('已准备带历史流量、配额、到期日期及自定义字段的旧用户表。')
elif sys.argv[1] == 'verify':
    assert snapshot() == json.loads(path.read_text()), '安装或迁移改变了历史表结构或用户记录'
    print('历史 users 表结构及全部用户字段保持完全一致。')
else:
    raise SystemExit('不支持的检查操作')
