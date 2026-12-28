"""Exercise the installer without a Docker daemon, a tailnet or network access."""
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/install-online.sh'
COMPOSE = ROOT / 'deploy/compose.ghcr.yaml'
VERSION = COMPOSE.read_text().split('nodehub:')[-1].split()[0]
FUNNEL = ['--funnel', '--confirm-funnel']


class Installer(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.env = dict(PATH=str(self.root) + ':' + os.environ['PATH'], YAML=str(COMPOSE), V=VERSION)
        self.stub('uname', 'echo Linux')
        self.stub('timeout', 'shift 2; exec "$@"')
        self.stub('sleep', 'exit 0')
        self.stub('sha256sum', 'exec shasum -a 256 "$@"')
        self.stub('docker', r'''
echo "$*" >> docker.log
if [ "$1" = --context ]; then shift 2; fi
case "$*" in
    'context show') echo default ;;
    'context inspect'*) echo unix:///var/run/docker.sock ;;
    *Server.Os*) echo linux/arm64 ;;
    *Server.Version*) echo 29.0 ;;
    'ps '*volume=*) echo "$USERS" ;;
    'ps '*) echo "$EXISTING" ;;
    'volume ls -q'*) echo "$LABELED" ;;
    'volume inspect'*) echo nodehub-data ;;
    'network ls'*) echo "$NETWORK" ;;
    'network inspect'*) echo default ;;
    'inspect '*config_files*) echo "$ORIGINAL" ;;
    'inspect '*State.Running*) echo true ;;
    'inspect '*PortBindings*) echo 127.0.0.1:8969 ;;
    'inspect '*COOKIE_SECURE*) echo COOKIE_SECURE=true ;;
    'inspect '*) echo "nodehub ghcr.io/mini3535/nodehub:0.1.2 $MOUNT" ;;
    *' pull') exit "${PULL_RC:-0}" ;;
    *' -healthcheck') exit "${HEALTH_RC:-0}" ;;
    'volume ls --format'*) echo "$VOLUME" ;;
    'volume ls '*|'network ls '*|'compose version') : ;;
    *' port nodehub 8787') . ./.env; echo "$NODEHUB_BIND:$NODEHUB_PORT" ;;
    *' config --quiet'|*' up -d '*) : ;;
    *) echo "unexpected docker args $*" >&2; exit 1 ;;
esac
''')
        self.stub('curl', r'''
echo "$*" >> curl.log
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) cp "$YAML" "$2"; exit 0 ;;
    --dump-header) printf 'X-NodeHub-Version: %s\r\n' "$V" > "$2"; echo "$HTTP"; exit 0 ;;
  esac
  shift
done
exit 1
''')
        self.stub('tailscale', r'''
echo "$*" >> ts.log
case "$*" in
    'status --json --peers=false') echo '{"BackendState":"Running","Self":{"DNSName":"panel.example.ts.net."}}' ;;
    'serve status --json')
        if test -f enabled; then cat enabled; else echo "$PRE"; fi ;;
    'funnel --bg --https='*)
        test "$4" = --set-path=/
        p=$(echo "$3" | cut -d= -f2)
        hp=panel.example.ts.net:$p
        jq -n --arg p "$p" --arg hp "$hp" --arg proxy "$5" \
          '{TCP:{($p):{HTTPS:true}},AllowFunnel:{($hp):true},Web:{($hp):{Handlers:{"/":{Proxy:$proxy}}}}}' > enabled ;;
    *) exit 1 ;;
esac
''')

    def stub(self, name, script):
        file = self.root / name
        file.write_text('#!/bin/sh\nset -e\n' + script + '\n')
        file.chmod(0o700)

    def install(self, *args, rc=0, **env):
        result = subprocess.run(['sh', str(SCRIPT), *args], env={**self.env, 'PRE':'null', 'HTTP':'200', **env},
                                cwd=self.root, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=12)
        self.assertEqual(result.returncode, rc, result.stdout + result.stderr)
        self.assertFalse((self.root / '.nodehub-install.lock').exists())
        return result.stdout + result.stderr

    def test_digest(self):
        self.assertIn('compose_sha256=' + hashlib.sha256(COMPOSE.read_bytes()).hexdigest(), SCRIPT.read_text())
        self.assertIn('校验失败', self.install('--local', YAML=str(SCRIPT), rc=1))
        self.assertFalse((self.root / 'compose.yaml').exists())

    def test_reject(self):
        for args in [[], ['--ip','192.0.2.1'], ['--funnel'], ['--ip','127.0.0.1','--confirm-ip'],
                     ['--domain','https://panel.example.org'], ['--local','--port','65536'],
                     ['--local','--confirm-funnel'], FUNNEL+['--funnel-port','4430']]:
            self.install(*args, rc=1)
        self.assertFalse((self.root / 'curl.log').exists())

    def test_environment(self):
        for key in ['NODEHUB_BIND', 'COOKIE_SECURE', 'COMPOSE_FILE', 'DOCKER_HOST']:
            self.install('--local', rc=1, **{key:'override'})
        self.assertFalse((self.root / 'curl.log').exists())

    def test_existing(self):
        for values in [dict(EXISTING='old'),dict(VOLUME='nodehub_nodehub-data')]:
            self.assertIn('已有',self.install('--local', rc=1, **values))
        (self.root / '.env').symlink_to('missing')
        self.assertIn('已有',self.install('--local',rc=1))
        self.assertFalse((self.root / 'curl.log').exists())

    def deployment(self):
        original = self.root / 'previous'
        original.mkdir()
        manifest = original / 'compose.yaml'
        manifest.write_bytes(COMPOSE.read_bytes())
        env = original / '.env'
        env.write_text('NODEHUB_PORT=19123\nPUBLIC_BASE_URL=https://sub.example.org\nCOOKIE_SECURE=false\n')
        volume = 'nodehub_nodehub-data'
        self.env.update(EXISTING='abc', USERS='abc', ORIGINAL=str(manifest),
                        VOLUME=volume, LABELED=volume, MOUNT=volume+':/data', NETWORK='nodehub_default')
        return env

    def test_upgrade(self):
        env = self.deployment()
        initial = env.read_bytes()
        out = self.install('--upgrade','--domain','panel.example.org','--port','8969')
        self.assertIn('升级完成', out)
        self.assertFalse((self.root / 'compose.yaml').exists())
        self.assertEqual(next(env.parent.glob('.nodehub-backup.*/.env')).read_bytes(), initial)
        self.assertIn('NODEHUB_PORT=8969', env.read_text())
        self.assertIn('PUBLIC_BASE_URL=https://sub.example.org', env.read_text())
        self.assertIn('COOKIE_SECURE=true', env.read_text())
        saved = env.read_bytes()
        self.install()
        self.assertEqual(env.read_bytes(), saved)

    def test_rollback(self):
        env = self.deployment()
        before = env.read_bytes()
        self.install('--upgrade', '--port', '8969', PULL_RC='1', rc=1)
        self.assertEqual(env.read_bytes(), before)
        self.assertIn('还原原配置', self.install('--upgrade','--port','8969', HEALTH_RC='1', rc=1))
        self.assertEqual(env.read_bytes(), before)
        self.assertIn('compose -p nodehub -f compose.yaml up', (env.parent / 'docker.log').read_text())

    def test_conflicts(self):
        env = self.deployment()
        for extra in [dict(USERS='def'), dict(MOUNT='other:/data'), dict(NETWORK='custom')]:
            self.install('--upgrade', '--local', rc=1, **extra)
        env.write_text('COMPOSE_FILE=other.yml\n')
        self.install('--upgrade', '--local', rc=1)
        env.unlink()
        (env.parent / 'compose.yaml').write_text('services: {}')
        self.install('--upgrade', '--local', rc=1)
        self.assertFalse((env.parent / 'curl.log').exists())

    def test_volume_recovery(self):
        volume = 'nodehub_nodehub-data'
        self.install('--upgrade','--domain','panel.example.org','--port','8969',
                     VOLUME=volume, LABELED=volume)
        self.assertIn('NODEHUB_PORT=8969', (self.root / '.env').read_text())

    def test_funnel_conflicts(self):
        for config in ['{"TCP":{"443":{"HTTPS":true}}}', '{"Web":{"a:443":{}}}',
                       '{"AllowFunnel":{"a:443":true}}','{"Foreground":{"a":{"TCP":{"443":{}}}}}',
                       'invalid', '', 'null\n{}']:
            self.assertIn('已被占用',self.install(*FUNNEL, PRE=config, rc=1))
        self.assertFalse((self.root / 'curl.log').exists())
        self.assertFalse((self.root / 'enabled').exists())

    def test_funnel(self):
        out = self.install(*FUNNEL, '--port','19001','--funnel-port','8443', PRE='{"TCP":{"443":{"HTTPS":true}}}')
        self.assertIn('已通过 HTTPS 验证，在浏览器打开 https://panel.example.ts.net:8443/',out)
        self.assertIn('--https=8443 --set-path=/ off',out)
        self.assertIn('http://127.0.0.1:19001',(self.root / 'enabled').read_text())
        self.assertIn('COOKIE_SECURE=true',(self.root / '.env').read_text())
        self.assertNotIn('show-setup-key',(self.root / 'docker.log').read_text())
        self.assertIn('已有',self.install(*FUNNEL,rc=1))

    def test_funnel_pending(self):
        out = self.install(*FUNNEL, V='other',rc=2)
        self.assertIn('https://panel.example.ts.net/，HTTPS 尚未验证',out)
        self.assertNotIn('已通过 HTTPS',out)

    def test_domain(self):
        out = self.install('--domain','panel.example.org', HTTP='302')
        self.assertIn('尚未通过 HTTPS',out)
        self.assertIn('http://127.0.0.1:8787',out)
        self.assertFalse((self.root / 'ts.log').exists())

    def test_ip(self):
        self.assertIn('http://192.0.2.1:8787/',self.install('--ip','192.0.2.1','--confirm-ip'))
        self.assertIn('NODEHUB_BIND=0.0.0.0',(self.root / '.env').read_text())
        self.assertFalse((self.root / 'ts.log').exists())


if __name__ == '__main__':
    unittest.main()
