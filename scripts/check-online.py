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
        self.stub('sha256sum', """python3 -c 'import sys,hashlib; sys.exit(hashlib.sha256(open("compose.yaml","rb").read()).hexdigest()!=sys.stdin.read().split()[0])'""")
        self.stub('docker', r'''
echo "$*" >> docker.log
if [ "$1" = --context ]; then shift 2; fi
case "$*" in
    'context show') echo default ;;
    'context inspect'*) echo unix:///var/run/docker.sock ;;
    *Server.Os*) echo linux/arm64 ;;
    *Server.Version*) echo 29.0 ;;
    'ps '*) echo "$EXISTING" ;;
    'volume ls --format'*) echo "$VOLUME" ;;
    'volume ls '*|'network ls '*|'compose version') : ;;
    *' port nodehub 8787') . ./.env; echo "$NODEHUB_BIND:$NODEHUB_PORT" ;;
    *' config --quiet'|*' pull'|*' up -d '*|*' -healthcheck') : ;;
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
        self.assertFalse((self.root / 'docker.log').exists())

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
