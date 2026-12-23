import json
import os
import subprocess
import tempfile
import threading
import unittest
import uuid
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from unittest.mock import patch
from urllib.parse import urlsplit, parse_qs

import help_seed as app


class TestSeed(unittest.TestCase):
    def test_partial_retry_publish_and_noop(self):
        path = 'db/seeds/prod/help-capabilities.v1.json'
        seed = json.loads(Path(path).read_text())
        status = dict(draft_version=39, release_version=1)
        category = dict(seed['categories'][0], status='ACTIVE')
        category['translations'].reverse()
        rows = {'categories': [dict(id=str(uuid.uuid4()), draft=category, published_revision=False)],
                'topics': [], 'articles': []}

        class API(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def reply(self, result):
                self.send_response(200)
                self.end_headers()
                self.wfile.write(json.dumps(result).encode())

            def do_GET(self):
                url = urlsplit(self.path)
                name = url.path.split('/')[-1]
                if name == 'status':
                    return self.reply(status)
                if name == 'capability-registry':
                    return self.reply(dict(actor_type='teacher', policy_release=5,
                        entries=[dict(code=t['capabilities'][0]['code'], configured=True) for t in seed['topics']]))
                offset = int(parse_qs(url.query)['offset'][0])
                self.reply(dict(status, items=rows[name][offset:offset+10], truncated=len(rows[name])>offset+10))

            def do_POST(self):
                name = self.path.split('/')[-1]
                if name == 'validate':
                    return self.reply(status)
                data = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
                if data['expected_draft_version'] != status['draft_version']:
                    return self.send_error(409)
                if name == 'capability-preview':
                    return self.reply(dict(status, body='preview'))
                if name == 'publish':
                    status['release_version'] += 1
                    for group in rows.values():
                        for row in group:
                            row['published_revision'] = True
                    return self.reply(status)
                item = data[{'topics':'topic','articles':'article'}[name]]
                ident = str(uuid.uuid4())
                rows[name].append(dict(id=ident, draft=item, published_revision=False))
                status['draft_version'] += 1
                self.reply(dict(status, id=ident))

        with tempfile.TemporaryDirectory() as tmp, HTTPServer(('127.0.0.1',0),API) as server:
            app.binary = tmp+'/cli'
            subprocess.run(['go','build','-o',app.binary,'./cmd/ms-go-help-cli'],check=True)
            threading.Thread(target=server.serve_forever,daemon=True).start()
            try:
                with patch.dict(os.environ, SEED_FILE=path, HELP_ACCESS_TOKEN='fixture',
                                HELP_API_ORIGIN='http://127.0.0.1:'+str(server.server_port)):
                    app.run('seed-import')
                    self.assertEqual((61,1),app.versions(status))
                    rows['categories'].append(dict(draft=dict(code='other'),published_revision=False))
                    with self.assertRaisesRegex(ValueError,'Unrelated'):
                        app.run('seed-publish')
                    rows['categories'].pop()
                    app.run('seed-publish')
                    app.run('seed')
                    self.assertEqual((61,2),app.versions(status))
                    category['status']='ARCHIVED'
                    with self.assertRaisesRegex(ValueError,'Conflicting'):
                        app.run('seed')
            finally:
                server.shutdown()


class TestLogin(unittest.TestCase):
    def test_local_login_once(self):
        app.local_session.cache_clear()
        self.addCleanup(app.local_session.cache_clear)
        with patch.dict(os.environ, HELP_CONTAINER="learning-workspace-local-help-1"), \
             patch("sys.stdin.isatty", return_value=True), \
             patch("builtins.input", return_value="admin@example.invalid"), \
             patch("getpass.getpass", return_value="fixture"), \
             patch("http.client.HTTPConnection") as connection:
            response = connection.return_value.getresponse.return_value
            response.status = 200
            response.read.return_value = b'{"access_token":"test-only"}'
            for _ in range(2):
                self.assertEqual(app.local_session(), "test-only")
            connection.return_value.request.assert_called_once()

    def test_no_prompt_in_automation(self):
        with patch("sys.stdin.isatty", return_value=False):
            with self.assertRaisesRegex(ValueError, "HELP_ACCESS_TOKEN"):
                app.local_session()
