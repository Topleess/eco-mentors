#!/usr/bin/env python3
"""Opt-in release announcement after an explicitly verified deployment."""
import argparse
import json
import os
import re
import subprocess
import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


def render(version, changelog):
    if not re.fullmatch(r"(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)", version):
        raise ValueError("Use a canonical release version, e.g. 0.9.0")
    sections = re.findall(r"^## ([^\n]+)\n(.*?)(?=^## |\Z)", changelog, re.M | re.S)
    notes = [body.strip() for key, body in sections if key.strip() == version]
    if len(notes) != 1 or not notes[0]:
        raise ValueError("Changelog must have one nonempty section for this version")
    text = f"EcoMentors {version}\n\n{notes[0]}"
    if len(text.encode('utf-16-le')) // 2 > 4000:
        raise ValueError("Release notes too long")
    return text


def announce_once(state, version, send):
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    marker = state / version
    with marker.open('x') as out:
        out.write('pending: do not retry before checking the destination\n')
        out.flush()
        os.fsync(out.fileno())
    message_id = send()
    marker.write_text(f'sent: {message_id}\n', encoding='utf-8')
    return message_id


def verify_images(specs):
    if len(specs) != 2 or len({s.partition('=')[0] for s in specs}) != 2:
        raise ValueError("Supply the running web and API container and expected image IDs")
    for spec in specs:
        name, _, expected = spec.partition('=')
        if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.-]*', name) or not re.fullmatch(r'sha256:[a-f0-9]{64}', expected):
            raise ValueError("Expected CONTAINER=sha256:... from the built artifacts")
        result = subprocess.run(['docker','inspect','--type','container','--format','{{.State.Running}} {{.Image}}',name], capture_output=True, text=True, timeout=10)
        if result.returncode or result.stdout.strip() != f'true {expected}':
            raise ValueError("Running image does not match the expected release")


def deliver(token, chat, text):
    url = f'https://api.telegram.org/bot{token}/sendMessage'
    data = json.dumps({'chat_id': chat, 'text': text})
    config = 'url = ' + json.dumps(url) + '\ndata = ' + json.dumps(data) + '\n'
    result = subprocess.run(['curl','-fsS','--max-time','15','-H','Content-Type: application/json','--config','-'], input=config, text=True, capture_output=True, timeout=20)
    if result.returncode:
        raise ValueError('Telegram delivery unconfirmed; check chat before retry')
    body = json.loads(result.stdout)
    if not body.get('ok') or type(body.get('result', {}).get('message_id')) is not int:
        raise ValueError('Telegram delivery unconfirmed; check chat before retry')
    return body['result']['message_id']


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('version')
    p.add_argument('--send', action='store_true', help='send only after acceptance')
    p.add_argument('--container', action='append', default=[])
    p.add_argument('--state', type=Path)
    a = p.parse_args()
    text = render(a.version, (ROOT/'CHANGELOG.md').read_text(encoding='utf-8'))
    if not a.send:
        print(text)
        return
    if not a.state or not a.state.is_absolute():
        raise ValueError('Specify an absolute persistent --state path')
    token = os.environ.get('ECO_RELEASE_BOT_TOKEN','')
    dest = os.environ.get('ECO_RELEASE_CHAT_ID','')
    if not re.fullmatch(r'\d+:[A-Za-z0-9_-]+',token) or not re.fullmatch(r'-?[1-9]\d*',dest):
        raise ValueError('Provide private release bot and explicit chat configuration')
    verify_images(a.container)
    health = subprocess.run(['curl','--noproxy','*','-fsS','--max-time','10','-o','/dev/null','-w','%{http_code}','https://eco-mentors.ru/api/healthcheck'], capture_output=True, text=True, timeout=12)
    if health.returncode or health.stdout != '200':
        raise ValueError('Production health check did not pass')
    print('Telegram message:', announce_once(a.state,a.version,lambda: deliver(token,int(dest),text)))


if __name__ == '__main__':
    try:
        main()
    except FileExistsError:
        sys.exit('Release already sent or unconfirmed; read the marker and check Telegram')
    except (OSError, ValueError, subprocess.SubprocessError) as err:
        # Avoid disclosing raw Bot API responses or command/URL details.
        sys.exit(str(err) if type(err) is ValueError else 'Release announcement not confirmed')
