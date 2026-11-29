#!/usr/bin/env python3
import base64
import hmac
import http.client
import http.cookies
import http.server
import json
import os
import sys
import time
import urllib.parse


listen_host, listen_port_text = sys.argv[1].rsplit(":", 1)
application_origin = urllib.parse.urlparse(sys.argv[2])
expected_origin = sys.argv[3]
expected_tenant = sys.argv[4]
session_name = os.environ["DOWNLOAD_YOUR_DATA_TEST_TAUTH_SESSION_COOKIE"]
refresh_name = os.environ["DOWNLOAD_YOUR_DATA_TEST_TAUTH_REFRESH_COOKIE"]
signing_key = os.environ["DOWNLOAD_YOUR_DATA_TEST_TAUTH_SIGNING_KEY"].encode()


def valid_session_proof(cookie_header: str) -> bool:
    try:
        cookies = http.cookies.SimpleCookie(cookie_header)
        header, payload, signature = cookies[session_name].value.split(".")
        digest = hmac.digest(signing_key, f"{header}.{payload}".encode(), "sha256")
        if not hmac.compare_digest(base64.urlsafe_b64encode(digest).rstrip(b"=").decode(), signature):
            return False
        claims = json.loads(base64.urlsafe_b64decode(payload + "=" * (-len(payload) % 4)))
        return (
            claims.get("iss") == "tauth"
            and claims.get("tenant_id") == expected_tenant
            and not claims.get("user_id")
            and not claims.get("sub")
            and claims["exp"] > time.time()
        )
    except (http.cookies.CookieError, ValueError, AttributeError, KeyError, TypeError):
        return False


class GatewayHandler(http.server.BaseHTTPRequestHandler):
    def do_GET(self) -> None:
        if self.path in {"/auth/session", "/me", "/api/me"}:
            if (
                self.headers.get("Origin") != expected_origin
                or self.headers.get("X-TAuth-Tenant") != expected_tenant
            ):
                self.send_response(http.client.BAD_REQUEST)
                self.end_headers()
                return
        if self.path == "/auth/session":
            self.send_response(http.client.NO_CONTENT)
            if valid_session_proof(self.headers.get("Cookie", "")):
                self.send_header("Set-Cookie", f"{session_name}=; Path=/; Max-Age=0; HttpOnly")
                self.send_header("Set-Cookie", f"{refresh_name}=; Path=/auth; Max-Age=0; HttpOnly")
            self.end_headers()
            return
        if self.path in {"/me", "/api/me"}:
            self.send_response(http.client.UNAUTHORIZED)
            self.end_headers()
            return

        connection = http.client.HTTPConnection(
            application_origin.hostname,
            application_origin.port,
            timeout=2,
        )
        try:
            connection.request("GET", self.path)
            response = connection.getresponse()
            body = response.read()
            self.send_response(response.status)
            for name, value in response.getheaders():
                if name.lower() not in {
                    "connection",
                    "content-length",
                    "transfer-encoding",
                }:
                    self.send_header(name, value)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        finally:
            connection.close()

    def log_message(self, _format: str, *_arguments: object) -> None:
        return


server = http.server.ThreadingHTTPServer(
    (listen_host, int(listen_port_text)),
    GatewayHandler,
)
server.serve_forever()
