#!/usr/bin/env python3
"""What changed: a small program for Gidora, to read and to copy.

People sign in with Gidora (OAuth), and a page shows changes to issues as Gidora
reports them (webhooks). It needs Python 3.10 or later and nothing else.
docs/example-program.md explains it step by step.

Settings, from the environment:
  GIDORA_URL      address of Gidora, such as https://tracker.example.org
  PUBLIC_URL      address of this program, such as https://changes.example.org
  CLIENT_ID       from the page "OAuth programs" in Gidora
  CLIENT_SECRET   from the same page
  LISTEN          where to listen, 127.0.0.1:8090 if not set
  TLS_CERT, TLS_KEY   files, only if no proxy in front of it speaks HTTPS
"""

import base64
import hashlib
import hmac
import html
import json
import os
import secrets
import ssl
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from collections import OrderedDict, deque
from http.cookies import CookieError, SimpleCookie
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

SCOPES = "read:jira-work manage:jira-webhook offline_access"
EVENTS = ["jira:issue_created", "jira:issue_updated", "comment_created"]
MAX_BODY = 5 << 20


class NoRedirect(urllib.request.HTTPRedirectHandler):
    """Python would send the access token along to wherever a redirect leads."""

    def redirect_request(self, *_):
        return None


web = urllib.request.build_opener(NoRedirect)


def request(method, url, headers, body=None):
    """Sends a request and returns the JSON of the answer."""
    call = urllib.request.Request(url, body, headers, method=method)
    with web.open(call, timeout=15) as answer:
        text = answer.read()
    return json.loads(text) if text else None


class Connection:
    """What one person allowed: their tokens, and the changes they were sent."""

    def __init__(self, app):
        self.app = app
        # Nobody can guess this address. It also says whose key to check.
        self.hook_id = secrets.token_urlsafe(16)
        self.hook_url = f"{app.public}/events/{self.hook_id}"
        self.lock = threading.Lock()
        self.access = self.refresh = self.key = ""
        self.renew_at = 0.0
        self.webhooks = []
        self.changes = deque(maxlen=50)
        self.seen = OrderedDict()

    def take(self, tokens):
        self.access, self.refresh = tokens["access_token"], tokens["refresh_token"]
        self.renew_at = time.monotonic() + tokens["expires_in"] - 300

    def call(self, method, path, body=None):
        """Calls Gidora's API for this person."""
        # A refresh token works once. If two threads used the same one, Gidora
        # would take it for stolen and end the whole permission.
        with self.lock:
            if time.monotonic() > self.renew_at:
                self.take(self.app.token(grant_type="refresh_token", refresh_token=self.refresh))
            access = self.access
        headers = {"Authorization": f"Bearer {access}", "Content-Type": "application/json"}
        return request(method, self.app.gidora + path, headers, json.dumps(body).encode() if body else None)

    def subscribe(self):
        # The key comes from the token that registers the webhook, and stays the
        # same when the token is renewed. An event can arrive before the answer to
        # this request, so the key has to be known first.
        message = b"gidora-webhook-v1\n" + self.hook_url.encode()
        self.key = hmac.new(self.access.encode(), message, hashlib.sha256).hexdigest()
        # Gidora remembers a permission, together with webhooks from before this
        # program was restarted. All webhooks of one permission share one address.
        old = self.call("GET", "/rest/api/3/webhook")["values"]
        if old:
            self.call("DELETE", "/rest/api/3/webhook", {"webhookIds": [hook["id"] for hook in old]})
        answer = self.call("POST", "/rest/api/3/webhook", {
            "url": self.hook_url,
            "webhooks": [{"events": EVENTS, "jqlFilter": ""}],
        })
        for result in answer["webhookRegistrationResult"]:
            if "createdWebhookId" not in result:
                raise ValueError(f"Gidora refused the webhook: {result.get('errors')}")
            self.webhooks.append(result["createdWebhookId"])

    def receive(self, body, signature, identifier):
        """Keeps an event. Says False if Gidora didn't sign it."""
        expected = "sha256=" + hmac.new(self.key.encode(), body, hashlib.sha256).hexdigest()
        # Compare before reading the body, and in constant time.
        if not hmac.compare_digest(expected.encode(), signature.encode()):
            return False
        event = json.loads(body)
        with self.lock:
            if identifier in self.seen:  # an event can arrive twice
                return True
            self.seen[identifier] = True
            if len(self.seen) > 1000:
                self.seen.popitem(last=False)
            self.changes.appendleft(describe(event))
        return True


def describe(event):
    issue = event.get("issue") or {}
    return {
        "when": time.strftime("%Y-%m-%d %H:%M UTC", time.gmtime(event["timestamp"] / 1000)),
        "who": (event.get("user") or {}).get("displayName", "Someone"),
        "what": {"jira:issue_created": "created", "comment_created": "commented on"}.get(event["webhookEvent"], "changed"),
        "key": issue.get("key", ""),
        "title": (issue.get("fields") or {}).get("summary", ""),
        "fields": ", ".join(item["field"] for item in (event.get("changelog") or {}).get("items", [])),
    }


class App:
    def __init__(self, gidora, public, client_id, client_secret):
        self.gidora, self.public = gidora.rstrip("/"), public.rstrip("/")
        self.client_id, self.client_secret = client_id, client_secret
        self.back = self.public + "/back"
        self.lock = threading.Lock()
        self.waiting = OrderedDict()  # state -> (cookie, verifier, time)
        self.people = {}  # cookie -> Connection
        self.hooks = {}  # hook_id -> Connection
        self.server = request("GET", self.gidora + "/.well-known/oauth-authorization-server", {})
        if self.server["issuer"] != self.gidora:
            raise ValueError(f"GIDORA_URL is {self.gidora}, but Gidora says {self.server['issuer']}")

    def form(self, endpoint, fields):
        login = base64.b64encode(f"{self.client_id}:{self.client_secret}".encode()).decode()
        headers = {"Authorization": f"Basic {login}", "Content-Type": "application/x-www-form-urlencoded"}
        return request("POST", self.server[endpoint], headers, urllib.parse.urlencode(fields).encode())

    def token(self, **fields):
        return self.form("token_endpoint", {"client_id": self.client_id, **fields})

    def start(self, cookie):
        """Returns the address where Gidora asks the person for permission."""
        state, verifier = secrets.token_urlsafe(32), secrets.token_urlsafe(48)
        with self.lock:
            self.waiting[state] = (cookie, verifier, time.monotonic())
            if len(self.waiting) > 1000:
                self.waiting.popitem(last=False)
        digest = hashlib.sha256(verifier.encode()).digest()
        return self.server["authorization_endpoint"] + "?" + urllib.parse.urlencode({
            "response_type": "code",
            "client_id": self.client_id,
            "redirect_uri": self.back,
            "scope": SCOPES,
            "state": state,
            "code_challenge_method": "S256",
            "code_challenge": base64.urlsafe_b64encode(digest).rstrip(b"=").decode(),
        })

    def finish(self, cookie, answer):
        """Turns the answer of the permission page into a connection."""
        with self.lock:
            started, verifier, when = self.waiting.pop(answer.get("state", ""), ("", "", 0.0))
        # Without this, someone could sign you in to their account.
        if not cookie or not hmac.compare_digest(started, cookie) or time.monotonic() - when > 600:
            raise ValueError("This sign-in has expired or belongs to another browser.")
        if answer.get("iss") != self.gidora:
            raise ValueError("This answer isn't from the expected Gidora.")
        if "code" not in answer:
            raise ValueError("Gidora didn't give permission.")
        person = Connection(self)
        person.take(self.token(grant_type="authorization_code", redirect_uri=self.back, code=answer["code"], code_verifier=verifier))
        with self.lock:
            self.hooks[person.hook_id] = person
        try:
            person.subscribe()
        except Exception:
            self.forget(person)
            raise
        # A new name for the session, so that one known before is worth nothing.
        new = secrets.token_urlsafe(32)
        with self.lock:
            self.people[new] = person
        return new

    def forget(self, person):
        """Gives the permission back. Its webhooks end with it."""
        with self.lock:
            self.hooks.pop(person.hook_id, None)
            self.people = {cookie: p for cookie, p in self.people.items() if p is not person}
        try:
            self.form("revocation_endpoint", {"client_id": self.client_id, "token": person.refresh})
        except OSError as problem:
            print("could not give the permission back:", problem, file=sys.stderr)

    def keep(self):
        """Webhooks end after 30 days, so renew them every day."""
        while True:
            time.sleep(24 * 60 * 60)
            for person in list(self.hooks.values()):
                try:
                    person.call("PUT", "/rest/api/3/webhook/refresh", {"webhookIds": person.webhooks})
                except urllib.error.HTTPError as problem:
                    print("could not renew a webhook:", problem, file=sys.stderr)
                    if problem.code in (400, 401, 403):  # the person took the permission back
                        self.forget(person)
                except OSError as problem:
                    print("could not renew a webhook:", problem, file=sys.stderr)


PAGE = """<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width"><title>What changed</title>
<style>body{{font:1rem/1.5 system-ui;max-width:45rem;margin:2rem auto;padding:0 1rem}}</style>
<h1>What changed</h1>{}</html>"""


def button(path, text):
    return f'<form method="post" action="{path}"><button>{text}</button></form>'


def page(app, person):
    if not person:
        return PAGE.format("<p>See changes to your issues as they happen.</p>" + button("/connect", "Sign in with Gidora"))
    rows = ""
    with person.lock:
        changes = list(person.changes)
    for change in changes:
        # What people wrote can contain HTML, so escape all of it.
        safe = {name: html.escape(value) for name, value in change.items()}
        link = html.escape(f"{app.gidora}/browse/{urllib.parse.quote(change['key'])}")
        fields = f" ({safe['fields']})" if safe["fields"] else ""
        rows += f'<li>{safe["when"]}: {safe["who"]} {safe["what"]} <a href="{link}">{safe["key"]}</a> {safe["title"]}{fields}</li>'
    listing = f"<ul>{rows}</ul>" if rows else "<p>Nothing yet. Change an issue in Gidora, then reload this page.</p>"
    return PAGE.format(listing + button("/disconnect", "Disconnect"))


class Handler(BaseHTTPRequestHandler):
    app: App
    timeout = 30

    def cookie(self):
        try:
            found = SimpleCookie(self.headers.get("Cookie", "")).get("session")
        except CookieError:
            return ""
        return found.value if found else ""

    def answer(self, status, body="", location="", cookie=""):
        data = body.encode()
        self.send_response(status)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Referrer-Policy", "no-referrer")
        if location:
            self.send_header("Location", location)
        if cookie:
            self.send_header("Set-Cookie", f"session={cookie}; Path=/; HttpOnly; Secure; SameSite=Lax")
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        path, _, query = self.path.partition("?")
        if path == "/":
            self.answer(200, page(self.app, self.app.people.get(self.cookie())))
        elif path == "/back":
            try:
                new = self.app.finish(self.cookie(), dict(urllib.parse.parse_qsl(query)))
            except (ValueError, KeyError, OSError) as problem:
                print("sign-in failed:", problem, file=sys.stderr)
                self.answer(400, PAGE.format('<p>That didn\'t work. <a href="/">Try again</a></p>'))
            else:
                self.answer(303, location="/", cookie=new)
        else:
            self.answer(404)

    def do_POST(self):
        try:
            size = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            size = -1
        if not 0 <= size <= MAX_BODY:
            self.close_connection = True
            return self.answer(413)
        body = self.rfile.read(size)
        if self.path.startswith("/events/"):
            return self.event(body)
        # SameSite=Lax keeps the cookie out of forms on other sites.
        person = self.app.people.get(self.cookie())
        if self.path == "/connect":
            cookie = secrets.token_urlsafe(32)
            self.answer(303, location=self.app.start(cookie), cookie=cookie)
        elif self.path == "/disconnect" and person:
            self.app.forget(person)
            self.answer(303, location="/")
        else:
            self.answer(404)

    def event(self, body):
        person = self.app.hooks.get(self.path.removeprefix("/events/"))
        if not person:
            return self.answer(410)
        signature = self.headers.get("X-Hub-Signature", "")
        identifier = self.headers.get("X-Atlassian-Webhook-Identifier", "")
        # Answer quickly. Slow work belongs in a queue.
        self.answer(204 if person.receive(body, signature, identifier) else 401)

    def log_message(self, text, *values):
        """Says nothing: addresses of requests contain codes and webhook addresses."""


def main():
    try:
        app = App(*(os.environ[name] for name in ("GIDORA_URL", "PUBLIC_URL", "CLIENT_ID", "CLIENT_SECRET")))
    except KeyError as missing:
        sys.exit(f"Set {missing.args[0]}. The start of this file lists the settings.")
    Handler.app = app
    host, _, port = os.environ.get("LISTEN", "127.0.0.1:8090").rpartition(":")
    server = ThreadingHTTPServer((host, int(port)), Handler)
    if os.environ.get("TLS_CERT"):
        context = ssl.create_default_context(ssl.Purpose.CLIENT_AUTH)
        context.load_cert_chain(os.environ["TLS_CERT"], os.environ.get("TLS_KEY"))
        # Greet each client in its own thread, so that a slow one holds up nobody.
        server.socket = context.wrap_socket(server.socket, server_side=True, do_handshake_on_connect=False)
    threading.Thread(target=app.keep, daemon=True).start()
    print(f"What changed is ready at {app.public}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
