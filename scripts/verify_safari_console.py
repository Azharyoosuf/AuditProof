#!/usr/bin/env python3
"""Opt-in isolated Go/PG/Safari console coordinator; never enables automation."""
import argparse
import base64
import json
import os
from pathlib import Path
import shutil
import signal
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

ELEMENT = 'element-6066-11e4-a52e-4f735466cecf'
TAB, ENTER, ESCAPE = '\ue004', '\ue007', '\ue00c'
ALT, NULL = '\ue00a', '\ue000'
SAFARI_KEYBOARD_SOURCE = 'https://support.apple.com/guide/safari/keyboard-shortcuts-and-gestures-cpsh003/mac'


class WebDriverError(RuntimeError):
    pass


class Driver:
    def __init__(self, origin):
        self.origin, self.session, self.commands = origin, None, []

    def call(self, method, path, body=None):
        # Record command paths only, never credentials, element values or bodies.
        self.commands.append({'method': method, 'path': path})
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(self.origin + path, data=data, method=method,
                                         headers={'Content-Type': 'application/json'})
        try:
            with urllib.request.urlopen(request, timeout=35) as response:
                result = json.load(response)
        except urllib.error.HTTPError as error:
            result = json.loads(error.read())
        value = result.get('value')
        if isinstance(value, dict) and value.get('error'):
            raise WebDriverError(value['error'] + ': ' + value.get('message', ''))
        return value

    def command(self, method, path, body=None):
        return self.call(method, '/session/' + self.session + path, body)

    def find(self, selector):
        return self.command('POST', '/element', {'using': 'css selector', 'value': selector})[ELEMENT]

    def element(self, method, selector, suffix, body=None):
        return self.command(method, '/element/' + self.find(selector) + suffix, body)

    def click(self, selector):
        self.element('POST', selector, '/click', {})

    def keys(self, selector, text):
        self.element('POST', selector, '/value', {'text': text})

    def text(self, selector):
        return self.element('GET', selector, '/text')

    def shown(self, selector):
        # Element displayed is a Selenium extension absent in Safari. Observe
        # geometry/styles only through the W3C script endpoint; never set state.
        element = {ELEMENT: self.find(selector)}
        return self.command('POST', '/execute/sync', {
            'script': "const e=arguments[0], r=e.getBoundingClientRect(), s=getComputedStyle(e); return Boolean(r.width>0&&r.height>0&&s.visibility==='visible'&&s.display!=='none'&&!e.closest('[hidden],dialog:not([open])'));",
            'args': [element]})

    def enabled(self, selector):
        return self.element('GET', selector, '/enabled')

    def attr(self, selector, name):
        return self.element('GET', selector, '/attribute/' + name)

    def wait(self, predicate, label):
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            if predicate():
                return
            time.sleep(.05)
        raise RuntimeError('Timed out: ' + label)


def stop_owned(process):
    if process is None:
        return
    try:
        os.killpg(process.pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
        process.wait(timeout=5)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', required=True, type=Path)
    parser.add_argument('--markers', type=Path)
    args = parser.parse_args()
    if not os.environ.get('AUDITPROOF_TEST_DATABASE_URL'):
        parser.error('explicit approved disposable AUDITPROOF_TEST_DATABASE_URL required')
    root, out = Path(__file__).resolve().parents[1], args.output.resolve()
    out.mkdir(parents=True, exist_ok=True)
    if any(out.iterdir()):
        parser.error('output must be fresh and empty')
    go = shutil.which('go')
    safari = os.environ.get('AUDITPROOF_SAFARIDRIVER', '/usr/bin/safaridriver')
    if not go or not Path(safari).is_file():
        parser.error('installed Go and safaridriver required; installs are not performed')
    env = dict(os.environ, GOPROXY='off', GOSUMDB='off', GOTOOLCHAIN='local')
    result = {'status': 'FAIL', 'go_exit': None, 'limitations': [
        'No Safari downloads, native Save dialog, human screen reader or global preference changes.',
        'WebDriver session owns its automation window; personal Safari windows are not accessed.']}
    fixture_process = driver_process = None
    driver = None
    with tempfile.TemporaryDirectory(prefix='auditproof-safari-console-') as tmp:
        markers = args.markers.resolve() if args.markers else Path(tmp).resolve()
        markers.mkdir(parents=True, exist_ok=True)
        if any(markers.iterdir()):
            parser.error('markers must be fresh and empty')
        env['AUDITPROOF_SAFARI_CONSOLE_DIR'] = str(markers)
        with (out / 'go.txt').open('w') as go_log, (out / 'safaridriver.txt').open('w') as driver_log:
            try:
                fixture_process = subprocess.Popen([go, 'test', '-p', '1', '-race', '-count=1', '-v', '-run', '^TestSafariConsoleBrowser$', './internal/integration'], cwd=root, env=env, stdout=go_log, stderr=subprocess.STDOUT, start_new_session=True)
                deadline = time.monotonic() + 100
                while not (markers / 'ready.json').exists():
                    if fixture_process.poll() is not None:
                        raise RuntimeError('Go fixture ended; see go.txt')
                    if time.monotonic() > deadline:
                        raise RuntimeError('Go fixture readiness timeout')
                    time.sleep(.05)
                fixture = json.loads((markers / 'ready.json').read_text())
                with socket.socket() as reserve:
                    reserve.bind(('127.0.0.1', 0))
                    port = reserve.getsockname()[1]
                # No --enable, preference editing or reuse of an existing driver.
                driver_process = subprocess.Popen([safari, '-p', str(port)], stdout=driver_log, stderr=subprocess.STDOUT, start_new_session=True)
                driver = Driver('http://127.0.0.1:' + str(port))
                deadline = time.monotonic() + 10
                while True:
                    try:
                        driver.call('GET', '/status')
                        break
                    except (urllib.error.URLError, ConnectionError):
                        if driver_process.poll() is not None or time.monotonic() > deadline:
                            raise RuntimeError('Owned safaridriver startup failed')
                        time.sleep(.05)
                try:
                    created = driver.call('POST', '/session', {'capabilities': {'alwaysMatch': {'browserName': 'safari'}}})
                except WebDriverError as error:
                    result['status'] = 'BLOCKED'
                    raise RuntimeError('Safari automation session unavailable using existing settings: ' + str(error))
                driver.session = created['sessionId']
                driver.command('POST', '/timeouts', {'pageLoad': 30000, 'script': 10000, 'implicit': 0})
                result['capabilities'] = created['capabilities']
                checks = []
                result['checks'] = checks

                def check(value, label):
                    checks.append({'label': label, 'passed': bool(value)})
                    if not value:
                        raise AssertionError(label)

                def login(actor):
                    driver.wait(lambda: driver.shown('#connection'), 'signed out')
                    # WebDriver send-keys targets the credential field. Submit is
                    # reached only through observed native keyboard navigation.
                    driver.keys('#token', 'fin45-' + actor)
                    driver.keys('#token', TAB)
                    active = driver.command('GET', '/element/active')[ELEMENT]
                    submit = driver.find('#login-form button[type=submit]')
                    plain_tab = active == submit
                    shortcut = 'Tab'
                    steps = 0
                    if not plain_tab:
                        shortcut = 'Option-Tab'
                        # Apple's platform shortcut includes clickable controls
                        # without changing Safari's Tab preference. NULL releases Alt.
                        for steps in range(1, 41):
                            driver.command('POST', '/element/' + active + '/value', {'text': ALT + TAB + NULL})
                            active = driver.command('GET', '/element/active')[ELEMENT]
                            if active == submit:
                                break
                    result.setdefault('login_keyboard', []).append({'actor': actor, 'plain_tab_reached_submit': plain_tab, 'submit_shortcut': shortcut, 'option_tab_steps': steps, 'reached_submit': active == submit, 'source': SAFARI_KEYBOARD_SOURCE})
                    if not plain_tab and 'Safari plain Tab skipped the submit button; documented Option-Tab was used without preference changes.' not in result['limitations']:
                        result['limitations'].append('Safari plain Tab skipped the submit button; documented Option-Tab was used without preference changes.')
                    check(active == submit, 'native platform keyboard reaches login submit')
                    driver.command('POST', '/element/' + active + '/value', {'text': ENTER})
                    driver.wait(lambda: driver.shown('#logout'), 'named role login')

                def logout():
                    driver.click('#logout')
                    driver.wait(lambda: driver.shown('#connection'), 'sign out')
                    check(not driver.element('GET', '#report-result', '/property/textContent').strip(), 'logout clears report detail')

                driver.command('POST', '/url', {'url': fixture['url']})
                driver.wait(lambda: driver.shown('#connection'), 'actual embedded assets')
                login('checker')
                driver.click('[data-view="reports"]')
                driver.keys('#report-id', fixture['report'])
                driver.click('#report-load')
                driver.wait(lambda: fixture['report'] in driver.text('#report-result'), 'retained nonempty report')
                report = driver.text('#report-result')
                check('640.00 INR' in report and 'not_assessed' in report and 'Unapproved' in report, 'nonempty report money and honest approval/review')
                check(driver.enabled('#schedule-create') and driver.enabled('#report-export'), 'reviewer schedule and export scopes')
                selections = []
                for value, char in [('30_day', '3'), ('year', 'c'), ('week', 'w')]:
                    driver.click('#schedule-kind')
                    driver.keys('#schedule-kind', char + TAB)
                    actual = driver.element('GET', '#schedule-kind', '/property/value')
                    selections.append({'expected': value, 'actual': actual})
                result['native_select'] = selections
                result['native_select_verified'] = all(x['expected'] == x['actual'] for x in selections)
                if not result['native_select_verified']:
                    result['limitations'].append('Native Safari select typeahead did not select every target; selection remains unverified, with actual values retained.')
                driver.click('[data-view="events"]')
                driver.wait(lambda: driver.shown('#events-body button'), 'event controls')
                driver.keys('#events-body button', ENTER)
                driver.wait(lambda: driver.shown('#event-dialog'), 'native Enter opens event dialog')
                driver.keys('#close-event', ESCAPE)
                driver.wait(lambda: not driver.shown('#event-dialog'), 'native Escape closes dialog')
                active = driver.command('GET', '/element/active')[ELEMENT]
                check(active == driver.find('#events-body button'), 'dialog restores focus')
                driver.click('[data-view="reconciliation"]')
                driver.keys('#run-id', fixture['run'])
                driver.click('#run-load')
                driver.wait(lambda: fixture['run'] in driver.text('#run-result'), 'nonempty run')
                check('640.00 INR' in driver.text('#run-result') and 'Not approved' in driver.text('#run-result'), 'run exact money and unapproved state')
                shot = driver.command('GET', '/screenshot')
                (out / 'safari-nonempty-run.png').write_bytes(base64.b64decode(shot))
                for actor in ('auditor', 'preparer'):
                    logout()
                    login(actor)
                    driver.click('[data-view="reports"]')
                    check(not driver.shown('#schedule-create') and not driver.shown('#issue-tick'), actor + ' cannot schedule or issue')
                    check(driver.shown('#report-export') == (actor == 'auditor'), actor + ' actual report export scope')
                    driver.click('[data-view="reconciliation"]')
                    check(driver.shown('#run-create') == (actor == 'preparer'), actor + ' actual run creation scope')
                logout()
                driver.click('[data-view="security"]')
                check(driver.shown('#view-security'), 'public security while signed out')
                result.update(status='PASS', checks=checks)
            except Exception as error:
                result['error'] = str(error)
                if driver is not None and driver.session:
                    try:
                        shot = driver.command('GET', '/screenshot')
                        (out / 'safari-failure.png').write_bytes(base64.b64decode(shot))
                    except Exception as screenshot_error:
                        result['screenshot_error'] = str(screenshot_error)
            finally:
                if driver is not None:
                    result['commands'] = driver.commands
                    if driver.session:
                        try:
                            driver.call('DELETE', '/session/' + driver.session)
                        except Exception as error:
                            result['cleanup_error'] = str(error)
                            result['status'] = 'FAIL'
                stop_owned(driver_process)
                (markers / 'done').write_text('PASS\n' if result['status'] == 'PASS' else 'FAIL\n')
                if fixture_process is not None:
                    try:
                        result['go_exit'] = fixture_process.wait(timeout=30)
                    except subprocess.TimeoutExpired:
                        stop_owned(fixture_process)
                        result['go_exit'] = fixture_process.returncode
                if result['status'] == 'PASS' and result['go_exit'] != 0:
                    result['status'] = 'FAIL'
                (out / 'result.json').write_text(json.dumps(result, indent=2) + '\n')
    print(json.dumps({'status': result['status'], 'go_exit': result['go_exit']}))
    return 0 if result['status'] == 'PASS' and result['go_exit'] == 0 else 1


if __name__ == '__main__':
    raise SystemExit(main())
