"""Exercise the installer without a Docker daemon, a tailnet or network access."""
import hashlib
import json
import os
import pty
from pathlib import Path
import runpy
import subprocess
import tempfile
import unittest
from urllib.parse import parse_qs, urlsplit
import zipfile

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/install-online.sh'
COMPOSE = ROOT / 'deploy/compose.ghcr.yaml'
VERSION = COMPOSE.read_text().split('nodehub:')[-1].split()[0]
FUNNEL = ['--funnel', '--confirm-funnel']


def release_manifest(version):
    text = COMPOSE.read_text().replace('nodehub:'+VERSION, 'nodehub:'+version)
    if tuple(map(int,version.split('.'))) < (0,1,16):
        text = text.replace('read_only: '+chr(36)+'{NODEHUB_TLS_READ_ONLY:-true}', 'read_only: true')
    if tuple(map(int,version.split('.'))) < (0,1,13):
        text = ''.join(line for line in text.splitlines(keepends=True) if not line.lstrip().startswith(('ACME_EMAIL:', 'ACME_METHOD:')))
    if tuple(map(int,version.split('.'))) < (0,1,12):
        text = text.replace('      - type: bind\n        source: "${NODEHUB_TLS_DIR:-./tls}"\n        target: /tls\n        read_only: true\n', '')
        text = ''.join(line for line in text.splitlines(keepends=True) if not line.lstrip().startswith(('TLS_CERT_FILE:', 'TLS_KEY_FILE:', 'TLS_HOSTNAME:')))
    return text


class Installer(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.env = dict(PATH=str(self.root) + ':' + str(self.root/'.local/bin') + ':' + os.environ['PATH'], YAML=str(COMPOSE), V=VERSION,
                        HOME=str(self.root), TRACE=str(self.root/'docker.trace'))
        self.stub('id', 'echo 1000')
        self.stub('uname', 'echo Linux')
        self.stub('ss', 'for p in $LISTEN; do echo "LISTEN 0 128 0.0.0.0:$p 0.0.0.0:*"; done')
        self.stub('timeout', 'shift 2; exec "$@"')
        self.stub('sleep', 'exit 0')
        self.stub('sha256sum', 'exec shasum -a 256 "$@"')
        self.stub('docker', r'''
echo "$*" >> docker.log
echo "$*" >> "$TRACE"
if [ "$1" = --context ]; then shift 2; fi
case "$*" in
    'context show') echo default ;;
    'context inspect'*) echo unix:///var/run/docker.sock ;;
    *Server.Os*) echo linux/arm64 ;;
    *Server.Version*) echo 29.0 ;;
    'ps --no-trunc --format {{.Image}}') echo "$PROXY_IMAGES" ;;
    'ps --no-trunc --format'*) echo "$DOCKER_PORTS" ;;
    'exec '*-version) echo NodeHub "$V" ;;
    'ps '*volume=*) echo "$USERS" ;;
    'ps '*) echo "$EXISTING" ;;
    'volume ls -q'*) echo "$LABELED" ;;
    'volume inspect'*) echo nodehub-data ;;
    'network ls'*) echo "$NETWORK" ;;
    'network inspect'*) echo default ;;
    'inspect '*config_files*) echo "$ORIGINAL" ;;
    'inspect '*State.Running*) echo true ;;
    'inspect -f {{.Image}} '*) echo sha256:installed ;;
    'inspect '*PortBindings*) echo "${BINDING:-127.0.0.1:8969}" ;;
    'inspect '*COOKIE_SECURE*) echo COOKIE_SECURE="${LIVE_SECURE:-true}" ;;
    'inspect '*) echo "nodehub ${IMAGE_REF:-ghcr.io/mini3535/nodehub:0.1.2} $MOUNT" ;;
    'run --rm '*'-cloudflare-login '*) echo 'https://dash.cloudflare.com/oauth2/device'; exit "${LOGIN_RC:-0}" ;;
    'run --rm '*'-prepare-dns '*) exit "${DNS_RC:-0}" ;;
    'run --rm '*'-check-dns '*) exit "${DNS_READ_RC:-0}" ;;
    *' -cert-action '*) echo '证书管理' ;;
    'run --rm '*'-tls-name '*) exit "${TLS_CHECK_RC:-0}" ;;
    'load -i '*) test -s "$3"; exit "${LOAD_RC:-0}" ;;
    'image inspect '*'.Id}}'*) echo "${LOCAL_IMAGE_ID:-sha256:installed}" ;;
    *' config --images') if test "${STAGED_IMAGES:-}" = true; then sed -n 's/^    image: //p' compose.yaml; exit 0; fi; echo "${IMAGE_REF:-ghcr.io/mini3535/nodehub:0.1.2}" ;;
    'image inspect '*) echo "${IMAGE_PLATFORM:-linux/arm64}" ;;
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
case "$*" in
    *releases/latest) echo "https://github.com/mini3535/nodehub/releases/tag/v$V"; exit "${UPDATE_RC:-0}" ;;
    *install-online.sh) for prev do
        if test "$prev" = --output; then copy_next=true
        elif test "$copy_next" = true; then cp "$UPDATE_SCRIPT" "$prev"; exit 0; fi
    done ;;
    *SHA256SUMS) for prev do
        if test "$prev" = --output; then copy_next=true
        elif test "$copy_next" = true; then printf '%s  install-online.sh\n' "$UPDATE_SHA" > "$prev"; exit 0; fi
    done ;;
esac
case "$*" in
    *http://127.0.0.1:*|*--resolve*) V=$LOCAL_V; HTTP=$LOCAL_HTTP; TITLE=NodeHub; MARKER=${LOCAL_MARKER-0123456789abcdef0123456789abcdef} ;;
    *) test -z "$REMOTE_RC" || exit "$REMOTE_RC"; TITLE=${TITLE:-NodeHub} ;;
esac
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) cp "$YAML" "$2"; exit 0 ;;
    --output) if test "$2" != /dev/null; then printf '<title>%s</title>' "$TITLE" > "$2"; fi ;;
    --dump-header) printf 'X-NodeHub-Version: %s\r\nX-NodeHub-Instance: %s\r\n' "$V" "$MARKER" > "$2" ;;
    https://*|http://*) echo "$HTTP"; exit 0 ;;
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

    def install(self, *args, rc=0, answers=None, script=SCRIPT, **env):
        stdin = subprocess.DEVNULL
        if answers is not None:
            master, stdin = pty.openpty()
            self.addCleanup(os.close, master)
            self.addCleanup(os.close, stdin)
            os.write(master, (answers + '\n').encode())
        result = subprocess.run(['sh', str(script), *args], env={**self.env, 'PRE':'null', 'HTTP':'200', 'MARKER':'0123456789abcdef0123456789abcdef', 'LOCAL_V':VERSION, 'LOCAL_HTTP':'200', **env},
                                cwd=self.root, stdin=stdin, capture_output=True, text=True, timeout=12)
        self.assertEqual(result.returncode, rc, result.stdout + result.stderr)
        self.assertFalse((self.root / '.nodehub-install.lock').exists())
        return result.stdout + result.stderr

    def test_digest(self):
        self.assertIn('compose_sha256=' + hashlib.sha256(COMPOSE.read_bytes()).hexdigest(), SCRIPT.read_text())
        self.assertIn('校验失败', self.install('--local', YAML=str(SCRIPT), rc=1))
        self.assertFalse((self.root / 'compose.yaml').exists())

    def test_reject(self):
        for args in [[], ['--ip','192.0.2.1'], ['--funnel'], ['--ip','127.0.0.1','--confirm-ip'],
                     ['--domain','https://panel.example.org/path'], ['--local','--port','65536'],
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
        self.install('--upgrade')
        self.assertEqual(env.read_bytes(), saved)

    def test_installed_image_identity(self):
        env = self.deployment()
        for ref in ('nodehub:' + VERSION, 'ghcr.io/mini3535/nodehub:' + VERSION, 'ghcr.io/mini3535/nodehub:' + VERSION + '-cloudflare', 'nodehub:0.1.5', 'nodehub:0.1.6', 'nodehub:0.1.7', 'nodehub:0.1.8', 'nodehub:0.1.9', 'ghcr.io/mini3535/nodehub:0.1.9', 'ghcr.io/mini3535/nodehub:latest'):
            out = self.install('--upgrade', IMAGE_REF=ref)
            self.assertIn('升级完成', out)
            self.assertIn('正在运行', self.install('--status', IMAGE_REF=ref))
        saved = env.read_bytes()
        for ref in ('nodehub:0.1.999', 'nodehub:0.1.00', 'nodehub:0.2.1', 'nodehub:9.9.9', 'ghcrXio/mini3535/nodehub:' + VERSION, 'other/nodehub:' + VERSION):
            out = self.install('--upgrade', IMAGE_REF=ref, rc=1)
            self.assertIn('不匹配', out)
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

    def test_shortcut_keeps_existing_command(self):
        self.deployment()
        self.stub('id', 'echo 1000')
        self.stub('ln', 'test $1 = -T && shift; exec /bin/ln "$@"')
        home = self.root / 'home'
        folder = home / '.local/bin'
        folder.mkdir(parents=True)
        self.env.update(PATH=str(folder)+':'+self.env['PATH'], HOME=str(home))
        launcher = home / 'nodehub.sh'
        launcher.write_bytes(SCRIPT.read_bytes())
        (folder / 'nh').write_text('reserved')
        out = self.install(script=launcher, answers='n')
        self.assertIn('管理命令  nhub',out)
        self.assertIn('n. 修复快捷命令',out)
        self.assertEqual((folder / 'nh').read_text(),'reserved')
        self.assertTrue(os.access(folder / 'nhub',os.X_OK))
        self.assertTrue((home / 'nodehub').is_dir())
        self.install(script=launcher, answers='n')
        self.install(script=folder / 'nhub', answers='q')

    def test_menu_direct_retry_and_create_directory(self):
        directory = self.root / 'my nodehub'
        out = self.install(str(directory), answers='1\n192.0.2.1\n0\n80\n443\n8969\nyes', LISTEN='80 443 8787')
        self.assertIn('端口 80 已被占用', out)
        self.assertIn('端口 443 已被占用', out)
        self.assertIn('[8788]', out)
        self.assertIn('http://192.0.2.1:8969/', out)
        self.assertIn('NODEHUB_PORT=8969', (directory / '.env').read_text())
        self.assertIn('NODEHUB_HOST=192.0.2.1', (directory / '.env').read_text())
        self.assertNotIn('show-setup-key', (directory / 'docker.log').read_text())

    def offline(self):
        bundle = runpy.run_path(str(ROOT/'scripts/archive.py'))['offline_bundle']
        name = 'nodehub-v' + VERSION
        images = [self.root / f'{name}-linux-{arch}{suffix}.docker.tar.gz' for suffix in ('', '-cloudflare') for arch in ('arm64', 'amd64')]
        for file in images:
            file.write_bytes(b'fake image')
        with zipfile.ZipFile(bundle(self.root, name, images)) as package:
            package.extractall(self.root)
        return self.root / (name + '-docker') / 'install.sh'

    def test_single_menu(self):
        offline = self.offline()
        self.assertEqual(offline.read_bytes().replace(b'\noffline=true\n', b'\noffline=false\n'), SCRIPT.read_bytes())
        for script in (SCRIPT, offline):
            out = self.install(script=script, answers='9\nq')
            for label in ('1. IP 或域名 + HTTP 端口', '2. 已有 HTTPS 反代', '3. 独立 HTTPS 端口', '4. 免自有域名 HTTPS', 'q. 返回并退出'):
                self.assertIn(label, out)
            for label in ('5. ', '0. 保持', '选择访问方式 [4]', '仅服务器本机'):
                self.assertNotIn(label, out)
            self.assertIn('请选择菜单中列出的选项', out)
            self.install(script=script, answers='1\nq')
            self.install(script=script, answers='2\npanel.example.org\nq')
        self.assertFalse(list(self.root.rglob('.env')))
        self.assertFalse(list(self.root.rglob('curl.log')))

    def test_offline_menu_and_reconfigure(self):
        script = self.offline()
        out = self.install(script=script, answers='1\n192.0.2.1\n80\n443\n8969\nyes', LISTEN='80 443 8787')
        self.assertIn('http://192.0.2.1:8969/', out)
        project = self.root / 'nodehub'
        self.assertEqual((project / 'compose.yaml').read_bytes(), (ROOT/'compose.yaml').read_bytes())
        self.assertFalse((script.parent / '.env').exists())
        self.assertIn('NODEHUB_PORT=8969', (project / '.env').read_text())
        trace = (self.root/'docker.trace').read_text()
        self.assertIn('load -i ' + str(script.parent), trace)
        self.assertIn('linux-arm64.docker.tar.gz', trace)
        self.assertNotIn(' pull', trace)
        self.assertNotIn('github.com', (project/'curl.log').read_text())
        env = self.deployment()
        out = self.install(script=script, answers='c\n2\npanel.example.org\n8443\n8969')
        self.assertIn('https://panel.example.org:8443/', out)
        self.assertIn('PUBLIC_BASE_URL=https://sub.example.org', env.read_text())
        self.assertEqual((env.parent/'compose.yaml').read_bytes(), COMPOSE.read_bytes())
        out = self.install(script=script, answers='0')
        self.assertIn('https://panel.example.org:8443/', out)
        self.assertNotIn(' pull', (self.root/'docker.trace').read_text())

    def test_offline_errors_keep_original(self):
        env = self.deployment()
        before = env.read_bytes()
        script = self.offline()
        for extra in [dict(LOAD_RC='1'), dict(IMAGE_PLATFORM='linux/amd64'), dict(HEALTH_RC='1')]:
            self.install('--upgrade', '--port', '9898', script=script, rc=1, **extra)
            self.assertEqual(env.read_bytes(), before)
            self.assertEqual((env.parent/'compose.yaml').read_bytes(), COMPOSE.read_bytes())
        image = next(script.parent.glob('*arm64.docker.tar.gz'))
        image.write_bytes(b'broken')
        self.assertIn('校验失败', self.install('--upgrade', script=script, rc=1))
        image.unlink()
        self.assertIn('离线包不完整', self.install('--upgrade', script=script, rc=1))
        self.assertEqual(env.read_bytes(), before)
        self.assertNotIn(' pull', (self.root/'docker.trace').read_text())

    def test_existing_no_silent_upgrade_or_custom_launcher_changes(self):
        env = self.deployment()
        launcher = self.root/'nodehub.sh'
        launcher.write_bytes(SCRIPT.read_bytes())
        custom = env.parent/'install.sh'
        custom.write_text('user script')
        link = env.parent/'install-online.sh'
        link.symlink_to(custom)
        self.assertIn('--upgrade', self.install(script=launcher, rc=1))
        self.assertFalse((env.parent/'curl.log').exists())
        self.install('--upgrade', script=launcher)
        self.assertEqual(custom.read_text(), 'user script')
        self.assertTrue(link.is_symlink())
        self.assertEqual(link.resolve(), custom)

    def test_menu_reconfigure_and_lookup(self):
        env = self.deployment()
        out = self.install(answers='c\n1\n192.0.2.1\n\nyes', LISTEN='80 443 8969')
        self.assertIn('http://192.0.2.1:8969/', out)
        self.assertIn('COOKIE_SECURE=false', env.read_text())
        self.assertIn('NODEHUB_BIND=0.0.0.0', env.read_text())
        self.env.update(BINDING='0.0.0.0:8969', LIVE_SECURE='false')
        log = env.parent / 'docker.log'
        log.write_text('')
        for out in (self.install('--status'), self.install(answers='s')):
            self.assertIn('http://192.0.2.1:8969/', out)
        self.assertNotIn(' pull', log.read_text())
        self.assertNotIn(' up ', log.read_text())
        out = self.install('--upgrade', LISTEN='80 443 8969')
        self.assertIn('http://192.0.2.1:8969/', out)
        self.assertIn('PUBLIC_BASE_URL=https://sub.example.org', env.read_text())

    def test_menu_custom_https(self):
        env = self.deployment()
        out = self.install(answers='c\n2\npanel.example.org\n8443\n8443\n8969', LISTEN='80 443 8443 8969')
        self.assertIn('必须不同', out)
        self.assertIn('在浏览器打开 https://panel.example.org:8443/', out)
        self.assertIn('NODEHUB_PORT=8969', env.read_text())
        self.assertIn('NODEHUB_HTTPS_PORT=8443', env.read_text())
        self.assertIn('https://panel.example.org:8443/healthz', (env.parent / 'curl.log').read_text())
        self.assertIn('在浏览器打开 https://panel.example.org:8443/', self.install('--upgrade'))

    def test_occupied_ports(self):
        env = self.deployment()
        before = env.read_bytes()
        for opts in [dict(LISTEN='18789'),dict(DOCKER_PORTS='other 0.0.0.0:18789->80/tcp'),
                     dict(DOCKER_PORTS='other 0.0.0.0:18780-18790->20-30/tcp')]:
            self.assertIn('18789 已被占用', self.install('--upgrade', '--local', '--port', '18789', rc=1, **opts))
        self.assertEqual(env.read_bytes(), before)
        self.assertFalse((env.parent / 'curl.log').exists())
        self.assertIn('127.0.0.1:8969', self.install('--upgrade', '--local', '--port', '8969', LISTEN='8969'))

    def test_website_mismatch(self):
        env = self.deployment()
        for extra in [dict(V=''), dict(TITLE='Under construction'), dict(MARKER='a'*32), dict(HTTP='302')]:
            out = self.install('--upgrade','--domain','panel.example.org','--https-port','9443',rc=2,**extra)
            self.assertIn('HTTPS 网站尚未就绪',out)
            self.assertNotIn('在浏览器打开',out)
            self.assertNotIn('show-setup-key',out)
            self.assertIn('https://panel.example.org:9443/',out)
            self.assertIn('http://127.0.0.1:8969',out)
        self.assertIn('COOKIE_SECURE=true',env.read_text())

    def test_cancel_and_invalid(self):
        env = self.deployment()
        before = env.read_bytes()
        self.install(answers='q')
        self.install(answers='c\n1\n192.0.2.1\n8969\nno', rc=1)
        for args in [['--upgrade','--domain','panel.example.org','--https-port','65536'],
                     ['--upgrade','--local','--https-port','8969'], ['--status','--port','8969']]:
            self.install(*args,rc=1)
        self.assertEqual(env.read_bytes(),before)
        self.assertFalse((env.parent / 'curl.log').exists())

    def test_local_failure_rollback(self):
        env = self.deployment()
        before = env.read_bytes()
        for failure in [dict(LOCAL_HTTP='404'), dict(LOCAL_MARKER='')]:
            with self.subTest(failure=failure):
                out = self.install('--upgrade','--local','--port','18889',rc=1,**failure)
                self.assertIn('还原原配置',out)
                self.assertEqual(env.read_bytes(),before)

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
        out = self.install('--domain','panel.example.org', HTTP='302', rc=2)
        self.assertIn('HTTPS 网站尚未就绪',out)
        self.assertIn('http://127.0.0.1:8787',out)
        self.assertFalse((self.root / 'ts.log').exists())

    def test_ip(self):
        self.assertIn('http://192.0.2.1:8787/',self.install('--ip','192.0.2.1','--confirm-ip'))
        self.assertIn('NODEHUB_BIND=0.0.0.0',(self.root / '.env').read_text())
        self.assertFalse((self.root / 'ts.log').exists())


    def test_complete_https_addresses(self):
        for address in ['https://Panel.Example.org:8443/', 'panel.example.org:8443', '  https://panel.example.org:8443/  ']:
            with self.subTest(address=address):
                out = self.install('--domain',address)
                self.assertIn('https://panel.example.org:8443/',out)
                (self.root/'compose.yaml').unlink()
                (self.root/'.env').unlink()
        for address in ['https://user:pass@panel.example.org/', 'https://panel.example.org/a',
                        'https://panel.example.org/?x=1', 'https://panel.example.org/#x',
                        'http://panel.example.org/', 'https://panel.example.org:0/']:
            self.install('--domain',address,rc=1)
        self.install('--domain','https://panel.example.org:8443/','--https-port','9443',rc=1)

    def test_direct_domain_and_url(self):
        out = self.install('--direct','http://panel.example.org:4856/','--confirm-ip')
        self.assertIn('http://panel.example.org:4856/',out)
        env = (self.root/'.env').read_text()
        self.assertIn('NODEHUB_BIND=0.0.0.0',env)
        self.assertIn('NODEHUB_ENTRY=direct',env)
        self.assertIn('COOKIE_SECURE=false',env)
        self.install('--reconfigure','--direct','https://panel.example.org:4856/',rc=1)

    def test_management_default_does_not_deploy(self):
        env = self.deployment()
        saved = env.read_bytes()
        out = self.install(answers='')
        self.assertIn('选择管理操作 [s]',out)
        self.assertNotIn('选择浏览器访问方式',out)
        trace = (self.root/'docker.trace').read_text()
        for op in [' pull',' load ',' up -d',' restart ']:
            self.assertNotIn(op,trace)
        self.assertEqual(saved,env.read_bytes())

    def test_reconfigure_preserves_installed_version(self):
        env = self.deployment()
        manifest = env.parent/'compose.yaml'
        manifest.write_text(release_manifest('0.1.10'))
        saved = manifest.read_bytes()
        out = self.install('--reconfigure','--direct','panel.example.org','--port','4856','--confirm-ip',
                           V='0.1.10',LOCAL_V='0.1.10',IMAGE_REF='ghcr.io/mini3535/nodehub:0.1.10')
        self.assertIn('保留应用 v0.1.10',out)
        self.assertNotIn('升级完成',out)
        self.assertIn('http://panel.example.org:4856/',out)
        self.assertEqual(manifest.read_bytes(),saved)
        trace = (self.root/'docker.trace').read_text()
        self.assertNotIn(' pull',trace)
        self.assertNotIn(' load ',trace)
        self.assertNotIn('github.com',(env.parent/'curl.log').read_text())
        self.assertIn('PUBLIC_BASE_URL=https://sub.example.org',env.read_text())
        self.assertIn('nodehub-data',manifest.read_text())
        # Releases before v0.1.4 did not emit a process marker. Use the
        # installed version when checking a configuration-only operation.
        manifest.write_text(release_manifest('0.1.3'))
        saved = manifest.read_bytes()
        out = self.install('--reconfigure','--direct','panel.example.org','--port','4857','--confirm-ip',
                           V='0.1.3',LOCAL_V='0.1.3',LOCAL_MARKER='',IMAGE_REF='ghcr.io/mini3535/nodehub:0.1.3')
        self.assertIn('保留应用 v0.1.3',out)
        self.assertEqual(manifest.read_bytes(),saved)

    def test_reconfigure_noop_and_image_change(self):
        env = self.deployment()
        self.install('--reconfigure','--direct','panel.example.org','--port','4856','--confirm-ip')
        saved = env.read_bytes()
        self.env.update(BINDING='0.0.0.0:4856',LIVE_SECURE='false')
        (self.root/'docker.trace').write_text('')
        out = self.install('--reconfigure')
        self.assertIn('保持当前容器运行',out)
        self.assertNotIn(' up -d',(self.root/'docker.trace').read_text())
        self.assertEqual(saved,env.read_bytes())
        self.install('--reconfigure','--port','4857',LOCAL_IMAGE_ID='sha256:changed',rc=1)
        self.assertEqual(saved,env.read_bytes())

    def test_reconfigure_rollback(self):
        env = self.deployment()
        saved = env.read_bytes()
        self.install('--reconfigure','--direct','panel.example.org','--port','4856','--confirm-ip',HEALTH_RC='1',rc=1)
        self.assertEqual(saved,env.read_bytes())
        self.assertNotIn(' pull',(self.root/'docker.trace').read_text())

    def test_https_failure_diagnostics(self):
        env = self.deployment()
        env.write_text('NODEHUB_BIND=127.0.0.1\nNODEHUB_PORT=8969\nCOOKIE_SECURE=true\nNODEHUB_ENTRY=domain\nNODEHUB_HOST=panel.example.org\nNODEHUB_HTTPS_PORT=4856\n')
        for rc,detail in [('6','域名无法解析'),('7','没有接受连接'),('28','连接超时'),('35','TLS 握手失败'),('60','证书不受信任')]:
            out = self.install('--diagnose',REMOTE_RC=rc,rc=2)
            self.assertIn(detail,out)
            self.assertIn('c → 1',out)
            self.assertNotIn('在浏览器打开',out)
        self.assertNotIn(' up -d',(self.root/'docker.trace').read_text())

    def test_shortcut_survives_original_removal(self):
        self.deployment()
        launcher = self.root/'nodehub.sh'
        launcher.write_bytes(SCRIPT.read_bytes())
        self.install(script=launcher,answers='s')
        launcher.unlink()
        shortcut = self.root/'.local/bin/nh'
        self.assertTrue(shortcut.is_file())
        self.install(script=shortcut,answers='s')
        self.install(script=shortcut,answers='n')
        self.assertFalse((self.root/'.local/bin/nhub').exists())
        self.assertFalse(list(self.root.glob('.local/bin/.nodehub-launch.*')))

    def test_update_checks_release_and_checksum(self):
        env = self.deployment()
        saved = env.read_bytes()
        for value in ['1','7','28']:
            self.install('--update',UPDATE_RC=value,rc=1)
            self.assertEqual(saved,env.read_bytes())
        self.install('--update',UPDATE_SCRIPT=str(SCRIPT),UPDATE_SHA='0'*64,rc=1)
        self.assertEqual(saved,env.read_bytes())
        self.assertNotIn(' up -d',(self.root/'docker.trace').read_text())
        out = self.install('--update',UPDATE_SCRIPT=str(SCRIPT),UPDATE_SHA=hashlib.sha256(SCRIPT.read_bytes()).hexdigest())
        self.assertIn('最新正式版',out)
        self.assertIn('升级完成',out)


    def test_shortcut_quoted_project_path_and_collisions(self):
        env = self.deployment()
        folder = self.root / "node hub's project"
        env.parent.rename(folder)
        self.env['ORIGINAL'] = str(folder/'compose.yaml')
        self.install('--status')
        self.install('--status',script=self.root/'.local/bin/nh')
        (self.root/'.local/bin/nh').write_text('unrelated command')
        self.install('--status')
        self.assertEqual((self.root/'.local/bin/nh').read_text(),'unrelated command')
        self.assertTrue((self.root/'.local/bin/nhub').exists())
        (self.root/'.local/bin/nhub').write_text('also unrelated')
        self.install('--status')
        self.assertEqual((self.root/'.local/bin/nhub').read_text(),'also unrelated')

    def test_reconfigure_rejects_ambiguous_arguments(self):
        env = self.deployment()
        saved = env.read_bytes()
        for args in [ ['--reconfigure','--upgrade'], ['--reconfigure','--update'],
                      ['--status','--reconfigure'], ['--diagnose','--port','4856'],
                      ['--direct','http://panel.example.org:4856/','--port','4857'] ]:
            self.install(*args,rc=1)
        self.assertEqual(saved,env.read_bytes())


    def test_resume_preserved_volume_without_container(self):
        volume = 'nodehub_nodehub-data'
        out = self.install(answers='u\nc\n1\npanel.example.org\n8969\nyes',
                           VOLUME=volume,LABELED=volume)
        self.assertIn('仅发现保留的数据卷',out)
        self.assertIn('http://panel.example.org:8969/',out)
        self.assertIn('升级完成',out)
        self.assertIn('NODEHUB_PORT=8969',(self.root/'.env').read_text())



    def automatic(self, method='http', host='panel.example.org:18443'):
        args = ['--tls', host, '--acme', method, '--email', 'owner+panel@example.org', '--accept-terms']
        if method not in ('http', 'tls','cloudflare-device'):
            path = self.root / 'dns.secret'
            path.write_text('API_TOKEN=test-fixture\n' if method == 'cloudflare' else 'ACCESS_KEY_ID=fixture\nACCESS_KEY_SECRET=test-fixture\n')
            path.chmod(0o600)
            args.extend(['--dns-file', str(path)])
        return args

    def test_auto_http_install_upgrade(self):
        env = self.deployment()
        output = self.install('--upgrade', *self.automatic())
        self.assertIn('https://panel.example.org:18443/', output)
        original = env.read_bytes()
        for key in ['ACME_EMAIL=owner+panel@example.org','ACME_METHOD=http','COOKIE_SECURE=true','TLS_HOSTNAME=panel.example.org']:
            self.assertIn(key, env.read_text())
        self.assertNotIn('TLS_KEY_FILE',env.read_text())
        self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='true',LISTEN='80 18443')
        self.install('--upgrade')
        self.assertEqual(env.read_bytes(), original)
        manifest=env.parent/'compose.yaml'
        self.assertEqual(manifest.read_text().count('0.0.0.0:80:9080'),1)
        self.install('--reconfigure','--port','19443')
        self.assertIn('NODEHUB_HTTPS_PORT=19443',env.read_text())
        self.assertIn('ACME_METHOD=http',env.read_text())
        self.env.update(BINDING='0.0.0.0:19443',LISTEN='80 19443')
        self.install('--reconfigure','--local')
        self.assertNotIn('ACME_',env.read_text())
        self.assertEqual(manifest.read_bytes(),COMPOSE.read_bytes())

    def test_auto_tls_shared_or_separate(self):
        env=self.deployment();manifest=env.parent/'compose.yaml'
        self.install('--reconfigure',*self.automatic('tls','panel.example.org'),LISTEN='80')
        self.assertIn('NODEHUB_PORT=443',env.read_text())
        self.assertEqual(manifest.read_bytes(),COMPOSE.read_bytes())
        self.env.update(BINDING='0.0.0.0:443',LIVE_SECURE='true',LISTEN='80 443')
        self.install('--reconfigure','--port','18443')
        self.assertEqual(manifest.read_text().count('0.0.0.0:443:9443'),1)
        self.env.update(BINDING='0.0.0.0:18443',LISTEN='80 443 18443')
        self.install('--reconfigure','--port','443')
        self.assertEqual(manifest.read_bytes(),COMPOSE.read_bytes())

    def test_auto_conflicts_and_legacy_version(self):
        env=self.deployment();before=env.read_bytes()
        for method in ['http','tls']:
            out=self.install('--reconfigure',*self.automatic(method),LISTEN='80 443',rc=1)
            self.assertIn('已被占用',out)
        self.install('--reconfigure',*self.automatic('http','panel.example.org:80'),rc=1)
        self.install('--reconfigure',*self.automatic('http','192.0.2.24'),rc=1)
        self.install('--reconfigure',*self.automatic('http','test.local'),rc=1)
        self.install('--reconfigure',*self.automatic(),V='0.1.12',rc=1)
        for args in [self.automatic()[:-1],self.automatic()+self.tls_files(),self.automatic('cloudflare')[:-2],self.automatic('bad'),self.automatic()+['--dns-file',str(env)],['--local','--accept-terms'], ['--tls','panel.example.org','--email','a@b.c']]:
            self.install('--reconfigure',*args,rc=1)
        self.assertEqual(env.read_bytes(),before)
        self.assertNotIn(' up -d',(self.root/'docker.trace').read_text())

    def test_port_only_menu_preserves_certificate(self):
        env = self.deployment()
        self.install('--reconfigure',*self.automatic('tls'))
        self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='true',LISTEN='443 18443 18444')
        out=self.install(answers='a\n18444\n19443')
        self.assertIn('只改端口',out)
        self.assertIn('18444 已被占用',out)
        self.assertNotIn('证书联系邮箱',out)
        self.assertIn('NODEHUB_PORT=19443',env.read_text())
        self.assertIn('ACME_METHOD=tls',env.read_text())
        self.assertIn('0.0.0.0:443:9443',(env.parent/'compose.yaml').read_text())

    def test_upgrade_previous_automatic_https(self):
        env = self.deployment()
        self.install('--reconfigure', *self.automatic('http'))
        manifest = env.parent / 'compose.yaml'
        before = env.read_bytes()
        current = manifest.read_text()
        for previous_version in ('0.1.13', '0.1.14'):
            with self.subTest(version=previous_version):
                previous = release_manifest(previous_version).replace('    ports:\n','    ports:\n      - \"0.0.0.0:80:9080\"\n')
                self.assertIn('0.0.0.0:80:9080', previous)
                manifest.write_text(previous)
                self.env.update(BINDING='0.0.0.0:18443', LIVE_SECURE='true', LISTEN='80 18443',
                                IMAGE_REF='ghcr.io/mini3535/nodehub:'+previous_version)
                self.install('--upgrade')
                self.assertEqual(manifest.read_text(), current)
                self.assertEqual(env.read_bytes(), before)

    def test_upgrade_previous_tls_manifest(self):
        env = self.deployment();manifest=env.parent/'compose.yaml'
        self.install('--reconfigure','--tls','panel.example.org:18443',*self.tls_files())
        manifest.write_text(release_manifest('0.1.12'))
        before=env.read_bytes()
        self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='true',IMAGE_REF='ghcr.io/mini3535/nodehub:0.1.12')
        self.install('--upgrade')
        self.assertEqual(manifest.read_bytes(),COMPOSE.read_bytes())
        self.assertEqual(env.read_bytes(),before)

    def test_auto_dns_privacy_and_upgrade(self):
        env=self.deployment();before=env.read_bytes()
        self.install('--reconfigure',*self.automatic('cloudflare'),DNS_RC='1',rc=1)
        self.assertFalse(list(env.parent.glob('.nodehub-tls.*')))
        self.assertEqual(env.read_bytes(),before)
        for provider in ['cloudflare','alidns','tencentcloud','huaweicloud']:
            output=self.install('--reconfigure',*self.automatic(provider),LISTEN='80 443')
            self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='true')
            self.assertNotIn('test-fixture',output+env.read_text()+(self.root/'docker.trace').read_text())
            self.assertIn('ACME_METHOD='+provider,env.read_text())
            private=env.parent/env.read_text().split('NODEHUB_TLS_DIR=')[1].splitlines()[0]/'dns.env'
            self.assertIn('test-fixture',private.read_text())
            self.assertEqual(private.stat().st_mode & 0o077,0)
            self.assertEqual((env.parent/'compose.yaml').read_bytes(),COMPOSE.read_bytes())
        snapshot=env.read_bytes()
        self.install('--upgrade',LISTEN='80 443')
        self.assertEqual(env.read_bytes(),snapshot)
        for action in ['status','check','force','pause','resume']:
            self.install('--cert',action)
            self.assertIn('-cert-action '+action,(self.root/'docker.trace').read_text())
        self.assertIn('续期日志',self.install(answers='e\n2'))

    def test_auto_offline_dns_menu(self):
        script=self.offline();secret=self.automatic('cloudflare')[-1]
        out=self.install(script=script,answers='3\npanel.example.org\n1\n1\n2\n3\nf\n'+secret+'\nadmin@example.org\nyes\n18443\n19443\n',LISTEN='80 443 18443')
        self.assertIn('[8443]',out)
        self.assertIn('18443 已被占用',out)
        self.assertNotIn('permissionGroupKeys',out)
        self.assertIn('https://panel.example.org:19443/',out)
        self.assertIn('ACME_METHOD=cloudflare',(self.root/'nodehub/.env').read_text())
        self.assertNotIn(' pull',(self.root/'docker.trace').read_text())

    def test_hidden_dns_input(self):
        env = self.deployment()
        answers = 'c\n3\npanel.example.org:18443\n1\n3\n2\n\nadmin@example.org\nyes\n'
        out = self.install(answers=answers + 'test-identity\ntest-credential', LISTEN='80 443')
        self.assertIn('不回显', out)
        trace = (self.root/'docker.trace').read_text()
        self.assertIn('-check-dns alidns', trace)
        for value in ('test-identity','test-credential'):
            self.assertNotIn(value, out + trace + env.read_text())
        self.assertEqual(next(env.parent.glob('.nodehub-tls.*/dns.env')).read_text(),
                         'ACCESS_KEY_ID=test-identity\nACCESS_KEY_SECRET=test-credential\n')
        self.env.update(BINDING='0.0.0.0:18443', LIVE_SECURE='true')
        snapshot = env.read_bytes()
        self.install('--upgrade', DNS_READ_RC='1', rc=1)
        self.assertEqual(snapshot, env.read_bytes())

    def test_dns_file_and_cancel(self):
        args = self.automatic('cloudflare')
        Path(args[-1]).chmod(0o644)
        self.assertIn('chmod 600', self.install(*args, rc=1))
        answers = '3\npanel.example.org:18443\n1\n3\nt\nadmin@example.org\nyes\n\n'
        self.assertIn('已取消', self.install(answers=answers, rc=1))
        self.assertFalse(list(self.root.glob('.nodehub-tls.*')))
        self.assertFalse((self.root/'.env').exists())

    def test_switch_from_dns_to_hosted_https(self):
        env = self.deployment()
        for stage in ('', '1\n', '1\n3\n', '1\n3\n1\n'):
            with self.subTest(stage=stage):
                out = self.install(answers='c\n3\npanel.example.org:15846\n'+stage+'p\n\n8969', LISTEN='80 443')
                self.assertIn('沿用 panel.example.org', out)
                self.assertIn('https://panel.example.org/', out)
                self.assertIn('http://127.0.0.1:8969', out)
                self.assertIn('NODEHUB_ENTRY=domain', env.read_text())
                self.assertIn('NODEHUB_BIND=127.0.0.1', env.read_text())
                self.assertIn('NODEHUB_HTTPS_PORT=443', env.read_text())
                self.assertNotIn('15846', env.read_text())
                self.assertNotIn('ACME_', env.read_text())
                self.assertNotIn('API_TOKEN', out)
                self.assertNotIn('订户协议', out)
                self.assertNotIn('-prepare-dns', (self.root/'docker.trace').read_text())
                self.assertFalse(list(env.parent.glob('.nodehub-tls.*')))

    def test_cloudflare_template_and_default_port(self):
        answers = '3\npanel.example.org\n1\n\nt\nadmin@example.org\nyes\n\nAPI_TOKEN=cf-test-value'
        out = self.install(answers=answers, LISTEN='80 443')
        self.assertNotIn('凭据文件路径', out)
        self.assertIn('https://panel.example.org:8443/', out)
        self.assertIn('资源只选 panel.example.org 所在的区域', out)
        self.assertIn('不回显', out)
        self.assertNotIn('默认不支持', out)
        links = [line for line in out.splitlines() if line.startswith('https://dash.cloudflare.com/')]
        self.assertEqual(len(links), 1)
        url = urlsplit(links[0])
        self.assertEqual((url.scheme, url.netloc, url.path), ('https', 'dash.cloudflare.com', '/'))
        params = parse_qs(url.query, strict_parsing=True)
        self.assertEqual(set(params), {'to', 'name', 'permissionGroupKeys'})
        self.assertEqual(params['to'], ['/:account/api-tokens'])
        self.assertEqual(params['name'], ['NodeHub DNS'])
        self.assertEqual(json.loads(params['permissionGroupKeys'][0]),
                         [{'key':'zone', 'type':'read'}, {'key':'dns', 'type':'edit'}])
        for name in ('.env', 'docker.trace', 'curl.log'):
            self.assertNotIn('cf-test-value', out + (self.root/name).read_text())
        self.assertNotIn('dash.cloudflare.com', (self.root/'curl.log').read_text())
        self.assertEqual(next(self.root.glob('.nodehub-tls.*/dns.env')).read_text(), 'API_TOKEN=cf-test-value\n')

    def test_cloudflare_explicit_port_and_reuse(self):
        env = self.deployment()
        answers = 'c\n3\npanel.example.org:15846\n1\n3\nt\nadmin@example.org\nyes\n\nfixture-cf'
        out = self.install(answers=answers, LISTEN='80 443')
        self.assertIn('默认不支持 HTTPS 端口 15846', out)
        self.assertIn('https://panel.example.org:15846/', out)
        self.assertNotIn('fixture-cf', out)
        self.env.update(BINDING='0.0.0.0:15846', LIVE_SECURE='true', LISTEN='80 443 15846')
        saved = env.read_bytes()
        self.assertNotIn('API_TOKEN', self.install('--upgrade'))
        self.assertEqual(saved, env.read_bytes())
        out = self.install('--diagnose', REMOTE_RC='28', rc=2)
        self.assertIn('默认不支持 HTTPS 端口 15846', out)
        out = self.install(answers='a\n15846\n443\n8443')
        self.assertIn('443 已被占用', out)
        self.assertIn('https://panel.example.org:8443/', out)
        self.assertNotIn('API_TOKEN', out)
        self.assertEqual(len(list(env.parent.glob('.nodehub-tls.*/dns.env'))), 1)

    def test_cloudflare_busy_port_and_invalid_token(self):
        answers = '3\npanel.example.org\n1\n3\nt\nadmin@example.org\nyes\n\n'
        out = self.install(answers=answers+'bad value', LISTEN='80 443 8443', rc=1)
        self.assertIn('[2053]', out)
        self.assertIn('令牌为空或包含空格', out)
        self.assertNotIn('bad value', out)
        self.assertFalse(list(self.root.glob('.nodehub-tls.*')))
        self.assertFalse((self.root/'.env').exists())

    def test_saved_cloudflare_token_stays_with_same_host(self):
        env = self.deployment()
        self.install('--reconfigure', *self.automatic('cloudflare', 'panel.example.org:8443'), LISTEN='80 443')
        self.env.update(BINDING='0.0.0.0:8443', LIVE_SECURE='true', LISTEN='80 443 8443')
        out = self.install(answers='c\n3\npanel.example.org:2053\n')
        self.assertIn('沿用此域名的 Cloudflare 授权', out)
        self.assertNotIn('API_TOKEN', out)
        self.assertNotIn('证书联系邮箱', out)
        self.assertIn('NODEHUB_PORT=2053', env.read_text())
        self.assertIn('ACME_METHOD=cloudflare', env.read_text())
        self.assertEqual(len(list(env.parent.glob('.nodehub-tls.*/dns.env'))), 1)
        self.env.update(BINDING='0.0.0.0:2053', LISTEN='80 443 2053')
        before = env.read_bytes()
        out = self.install(answers='c\n3\nother.example.org\nr\nq')
        self.assertIn('没有可沿用', out)
        self.assertNotIn('选择证书来源 [r]', out)
        self.assertEqual(env.read_bytes(), before)
        out = self.install(answers='e\n6\n\n1\n3\nt\n\nyes\n', rc=1)
        self.assertIn('已取消', out)
        self.assertEqual(env.read_bytes(), before)
        self.assertEqual(len(list(env.parent.glob('.nodehub-tls.*/dns.env'))), 1)

    def test_browser_cloudflare_default_and_reuse(self):
        env=self.deployment()
        out=self.install(answers='c\n3\npanel.example.org\n1\n3\n1\nowner@example.org\nyes\n\n', LISTEN='80 443', STAGED_IMAGES='true')
        self.assertIn('无需创建令牌或回到终端粘贴',out)
        self.assertNotIn('输入 API_TOKEN',out)
        self.assertIn('ACME_METHOD=cloudflare-device',env.read_text())
        self.assertIn('NODEHUB_TLS_READ_ONLY=false',env.read_text())
        self.assertIn('-cloudflare',(env.parent/'compose.yaml').read_text())
        self.assertEqual(next(env.parent.glob('.nodehub-tls.*/dns.env')).read_text(),'BROWSER_AUTH=1\n')
        trace=(self.root/'docker.trace').read_text()
        self.assertIn(' pull',trace)
        self.assertIn('-cloudflare-login -tls-name panel.example.org',trace)
        self.assertNotIn('1888:',trace)
        before=env.read_bytes()
        self.env.update(BINDING='0.0.0.0:8443',LIVE_SECURE='true',IMAGE_REF='ghcr.io/mini3535/nodehub:'+VERSION+'-cloudflare',STAGED_IMAGES='true')
        self.install('--upgrade')
        self.assertEqual(env.read_bytes(),before)
        self.assertEqual((self.root/'docker.trace').read_text().count('-cloudflare-login'),1)
        out=self.install(answers='c\n3\npanel.example.org:2053\n')
        self.assertNotIn('证书联系邮箱',out)
        self.assertEqual((self.root/'docker.trace').read_text().count('-cloudflare-login'),1)
        self.assertIn('NODEHUB_PORT=2053',env.read_text())

    def test_browser_cloudflare_cancel_preserves_original(self):
        env=self.deployment();before=env.read_bytes();manifest=(env.parent/'compose.yaml').read_bytes()
        out=self.install('--reconfigure',*self.automatic('cloudflare-device','panel.example.org:8443'), LOGIN_RC='1', STAGED_IMAGES='true',rc=1)
        self.assertIn('浏览器授权未完成',out)
        self.assertEqual(env.read_bytes(),before)
        self.assertEqual((env.parent/'compose.yaml').read_bytes(),manifest)
        self.assertFalse(list(env.parent.glob('.nodehub-tls.*')))
        self.assertNotIn(' up -d',(self.root/'docker.trace').read_text())

    def test_browser_cloudflare_requires_new_image(self):
        env=self.deployment();before=env.read_bytes()
        out=self.install('--reconfigure',*self.automatic('cloudflare-device','panel.example.org:8443'),V='0.1.15',rc=1)
        self.assertIn('nh --update',out)
        self.assertEqual(env.read_bytes(),before)
        self.install('--reconfigure',*self.automatic('cloudflare-device','panel.example.org:8443'),PULL_RC='1',STAGED_IMAGES='true',rc=1)
        self.assertEqual(env.read_bytes(),before)
        self.assertFalse(list(env.parent.glob('.nodehub-tls.*')))

    def test_browser_cloudflare_offline_image_and_tamper(self):
        script=self.offline()
        self.install(script=script,answers='3\npanel.example.org\n1\n3\n1\nowner@example.org\nyes\n\n',LISTEN='80 443',STAGED_IMAGES='true')
        self.assertIn('-cloudflare.docker.tar.gz',(self.root/'docker.trace').read_text())
        self.assertNotIn(' pull',(self.root/'docker.trace').read_text())
        env=self.root/'nodehub/.env'
        manifest=env.parent/'compose.yaml'
        self.env.update(EXISTING='abc',USERS='abc',ORIGINAL=str(manifest),VOLUME='nodehub_nodehub-data',LABELED='nodehub_nodehub-data',MOUNT='nodehub_nodehub-data:/data',NETWORK='nodehub_default',BINDING='0.0.0.0:8443',LIVE_SECURE='true',IMAGE_REF='nodehub:'+VERSION+'-cloudflare')
        self.install('--reconfigure','--tls','panel.example.org:8443',*self.tls_files(),script=script,STAGED_IMAGES='true')
        before=env.read_bytes()
        next(script.parent.glob('*-arm64-cloudflare.docker.tar.gz')).write_bytes(b'tampered')
        self.install('--reconfigure',*self.automatic('cloudflare-device','panel.example.org:8443'),script=script,STAGED_IMAGES='true',rc=1)
        self.assertEqual(env.read_bytes(),before)

    def test_auto_first_failure_recovery(self):
        out = self.install(*self.automatic(), HEALTH_RC='1', rc=1)
        self.assertIn('首次签发尚未完成', out)
        self.assertIn('nh --cert logs', out)
        self.assertTrue((self.root/'.local/bin/nh').is_file())
        self.assertIn('ACME_METHOD=http', (self.root/'.env').read_text())
        self.assertNotIn('在浏览器打开', out)

    def test_http_port_change_confirmation_and_restore_after_upgrade(self):
        env = self.deployment()
        self.install('--reconfigure','--direct','192.0.2.10:18443','--confirm-ip')
        self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='false')
        snapshot = env.read_bytes()
        self.assertIn('--confirm-ip', self.install('--reconfigure','--port','18444',rc=1))
        self.assertEqual(snapshot,env.read_bytes())
        out = self.install('--reconfigure','--port','18444','--confirm-ip')
        self.assertIn('保留原订阅路径',out)
        self.env.update(BINDING='0.0.0.0:18444')
        # Changing only the order of settings must not replace the restore point.
        env.write_text('# comment\n' + ''.join(reversed(env.read_text().splitlines(keepends=True))))
        self.install('--upgrade')
        self.install('--restore-entry','--confirm-ip')
        self.assertIn('NODEHUB_PORT=18443', env.read_text())

    def test_auto_offline_http_menu(self):
        script=self.offline()
        out=self.install(script=script,answers='3\npanel.example.org\n\n\nowner@example.org\nyes\n')
        self.assertIn('https://panel.example.org/',out)
        self.assertIn('0.0.0.0:80:9080',(self.root/'nodehub/compose.yaml').read_text())

    def test_auto_rollback_and_restore(self):
        env=self.deployment();manifest=env.parent/'compose.yaml'
        self.install('--reconfigure','--domain','panel.example.org:8443')
        saved=env.read_bytes()
        self.install('--reconfigure',*self.automatic('tls'),HEALTH_RC='1',rc=1)
        self.assertEqual(saved,env.read_bytes())
        self.assertEqual(manifest.read_bytes(),COMPOSE.read_bytes())
        self.install('--reconfigure',*self.automatic('tls'))
        self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='true')
        previous=env.read_bytes()
        self.install('--restore-entry',LISTEN='8969',rc=1)
        self.assertEqual(previous,env.read_bytes())
        self.install('--restore-entry')
        self.assertEqual(saved,env.read_bytes())
        self.assertEqual(manifest.read_bytes(),COMPOSE.read_bytes())
        self.env.update(BINDING='127.0.0.1:8969')
        self.install(answers='v\nyes')
        self.assertEqual(previous,env.read_bytes())
        self.assertIn('0.0.0.0:443:9443',manifest.read_text())
        self.assertNotIn(' pull',(self.root/'docker.trace').read_text())

    def test_restore_entry_protection(self):
        env=self.deployment()
        self.install('--restore-entry',rc=1)
        self.install('--reconfigure','--local')
        self.env.update(BINDING='127.0.0.1:8969',LIVE_SECURE='false')
        self.install('--reconfigure',*self.automatic())
        self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='true')
        marker=env.parent/'.nodehub-last-entry'
        stored=env.parent/marker.read_text().split()[0]/'.env'
        stored.write_text('NODEHUB_PORT=22\n')
        self.assertIn('备份已变更',self.install('--restore-entry',rc=1))
        marker.write_text('../outside other\n')
        self.assertIn('目录无效',self.install('--restore-entry',rc=1))
        self.assertIn('ACME_METHOD=http',env.read_text())

    def test_proxy_guide_and_recommendation(self):
        env=self.deployment()
        out=self.install(answers='c\n\npanel.example.org:8443\n8969',PROXY_IMAGES='library/nginx:alpine',LISTEN='80 443')
        self.assertIn('推荐选 2',out)
        snapshot=env.read_bytes()
        for out in (self.install('--proxy'), self.install(answers='p')):
            for label in ['listen 8443 ssl','proxy_set_header Host $http_host','https://panel.example.org:8443 {','reverse_proxy 127.0.0.1:8969','宝塔','http://nodehub:8787']:
                self.assertIn(label,out)
        self.assertEqual(snapshot,env.read_bytes())

    def test_secure_local_default_and_lan(self):
        out=self.install(answers='3\nexample.org\n0\n1\n\n')
        self.assertIn('127.0.0.1:8787',out)
        self.assertIn('NODEHUB_BIND=127.0.0.1',(self.root/'.env').read_text())
        env=self.deployment()
        out=self.install(answers='c\n1\nlan\n192.0.2.9\n8969\nyes')
        self.assertIn('NODEHUB_BIND=192.0.2.9',env.read_text())
        self.env.update(BINDING='192.0.2.9:8969',LIVE_SECURE='false')
        self.assertIn('http://192.0.2.9:8969/',self.install('--status'))
        self.install('--reconfigure','--local','--bind','0.0.0.0',rc=1)
        self.install('--reconfigure','--direct','192.0.2.9','--bind','invalid',rc=1)

    def test_ipv4_certificate(self):
        self.install('--tls','192.0.2.40:18443',*self.tls_files())
        self.assertIn('TLS_HOSTNAME=192.0.2.40',(self.root/'.env').read_text())


    def tls_files(self):
        cert,key = self.root/'fullchain.pem',self.root/'private.pem'
        cert.write_text('fixture certificate')
        key.write_text('fixture private key')
        return ['--tls-cert',str(cert),'--tls-key',str(key)]

    def test_native_tls_and_port(self):
        out = self.install('--tls','https://panel.example.org:18443/',*self.tls_files())
        self.assertIn('https://panel.example.org:18443/',out)
        settings = (self.root/'.env').read_text()
        for entry in ['NODEHUB_BIND=0.0.0.0','NODEHUB_PORT=18443','COOKIE_SECURE=true','TLS_HOSTNAME=panel.example.org','TLS_CERT_FILE=/tls/cert.pem']:
            self.assertIn(entry,settings)
        folder = settings.split('NODEHUB_TLS_DIR=')[1].splitlines()[0]
        self.assertEqual((self.root/folder/'key.pem').read_text(),'fixture private key')
        self.assertIn('--network none',(self.root/'docker.trace').read_text())
        self.assertIn('--prepare-tls',(self.root/'docker.trace').read_text())
        self.assertIn('--resolve panel.example.org:18443:127.0.0.1',(self.root/'curl.log').read_text())
        self.assertTrue(any(line.startswith('-q --resolve panel.example.org:18443:127.0.0.1') for line in (self.root/'curl.log').read_text().splitlines()))
        self.assertNotIn('fixture private key',out)

    def test_native_tls_menu_conflict(self):
        files = self.tls_files()
        out = self.install(answers='3\npanel.example.org\n2\n'+files[1]+'\n'+files[3]+'\n80\n443\n18443',LISTEN='80 443 8787')
        self.assertIn('80 已被占用',out)
        self.assertIn('443 已被占用',out)
        self.assertIn('https://panel.example.org:18443/',out)

    def test_native_tls_validation_preserves_live_settings(self):
        env = self.deployment();saved=env.read_bytes()
        self.install('--reconfigure','--tls','panel.example.org:18443',*self.tls_files(),TLS_CHECK_RC='1',rc=1)
        self.assertEqual(saved,env.read_bytes())
        trace=(self.root/'docker.trace').read_text()
        self.assertNotIn(' up -d',trace)
        self.assertNotIn(' pull',trace)
        self.install('--reconfigure','--tls','panel.example.org:18443',*self.tls_files(),V='0.1.11',IMAGE_REF='ghcr.io/mini3535/nodehub:0.1.11',rc=1)
        self.assertEqual(saved,env.read_bytes())
        self.install('--reconfigure','--tls','panel.example.org:18443','--port','19443',*self.tls_files(),rc=1)
        self.assertEqual(saved,env.read_bytes())

    def test_native_tls_rejects_ambiguous_arguments(self):
        env = self.deployment()
        saved = env.read_bytes()
        files = self.tls_files()
        for args in [ ['--update', *files], ['--status', *files],
                      ['--reconfigure', '--domain', 'panel.example.org', *files],
                      ['--reconfigure', '--tls', 'panel.example.org', '--tls-cert', files[1]],
                      ['--reconfigure', '--tls', 'panel.example.org', *files, '--tls-key', files[3]] ]:
            self.install(*args,rc=1)
            self.assertEqual(saved,env.read_bytes())
        self.assertNotIn(' up -d',(self.root/'docker.trace').read_text())

    def test_native_tls_preserve_renew_and_switch(self):
        env=self.deployment()
        args=self.tls_files()
        self.install('--reconfigure','--tls','panel.example.org:18443',*args)
        self.env.update(BINDING='0.0.0.0:18443',LIVE_SECURE='true',IMAGE_REF='ghcr.io/mini3535/nodehub:'+VERSION)
        first=env.read_bytes()
        self.assertIn('PUBLIC_BASE_URL=https://sub.example.org',env.read_text())
        self.install('--status')
        self.install('--reconfigure')
        self.assertEqual(first,env.read_bytes())
        self.install('--reconfigure','--port','19443')
        self.assertIn('NODEHUB_HTTPS_PORT=19443',env.read_text())
        self.env['BINDING']='0.0.0.0:19443'
        self.install('--reconfigure',*args)
        self.assertNotEqual(first,env.read_bytes())
        saved=env.read_bytes()
        self.install('--upgrade')
        self.assertEqual(saved,env.read_bytes())
        self.install('--reconfigure','--direct','192.0.2.10:8969','--confirm-ip')
        self.assertNotIn('TLS_CERT_FILE',env.read_text())
        self.assertIn('COOKIE_SECURE=false',env.read_text())

    def test_legacy_shortcut_is_migrated(self):
        self.deployment()
        launcher=self.root/'nodehub.sh'
        launcher.write_bytes(SCRIPT.read_bytes())
        folder=self.root/'.local/bin';folder.mkdir(parents=True)
        legacy=folder/'nh'
        legacy.write_text('#!/bin/sh\nexec sh "$HOME/nodehub.sh" "$@"\n')
        legacy.chmod(0o700)
        self.install('--status',script=launcher)
        self.assertIn('nodehub-managed-launcher-v1',legacy.read_text())
        self.assertFalse((folder/'nhub').exists())
        launcher.unlink()
        self.install('--status',script=legacy)

    def test_stable_bootstrap_validates_and_opens_manager(self):
        env=self.deployment();saved=env.read_bytes()
        launcher=ROOT/'install.sh'
        self.install('--status',script=launcher,UPDATE_SCRIPT=str(SCRIPT),UPDATE_SHA='0'*64,rc=1)
        self.assertEqual(saved,env.read_bytes())
        out=self.install('--status',script=launcher,UPDATE_SCRIPT=str(SCRIPT),UPDATE_SHA=hashlib.sha256(SCRIPT.read_bytes()).hexdigest())
        self.assertIn('已校验 NodeHub',out)
        self.assertIn('正在运行',out)
        self.assertEqual(saved,env.read_bytes())


if __name__ == '__main__':
    unittest.main()
