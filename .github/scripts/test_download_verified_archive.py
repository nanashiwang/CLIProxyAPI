#!/usr/bin/env python3
"""Exercise archive authentication and cleanup without downloading a sysroot."""
import hashlib
import http.server
import os
import ssl
import threading
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("download-verified-archive.sh").resolve()
PAYLOAD = b"pinned sysroot fixture\n"
SHA256 = hashlib.sha256(PAYLOAD).hexdigest()


class DownloadTest(unittest.TestCase):
    def run_download(self, sources, expected_success, expected_calls):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "good").write_bytes(PAYLOAD)
            (root / "curl").write_text('''#!/usr/bin/env bash
set -eu
out=""
while [[ "$#" -gt 1 ]]; do
  if [[ "$1" == --output ]]; then out="$2"; shift; fi
  shift
done
printf '%s\\n' "$1" >> "$FIXTURE_ROOT/calls"
case "$1" in
  https://fixture/good) cp "$FIXTURE_ROOT/good" "$out" ;;
  https://fixture/corrupt) printf 'wrong bytes' > "$out" ;;
  *) printf 'partial response' > "$out"; exit 28 ;;
esac
''')
            (root / "curl").chmod(0o755)
            archive = root / "archive"
            archive.write_text("stale previous success")
            result = subprocess.run(
                ["bash", str(SCRIPT), str(archive), SHA256, *sources],
                env={**os.environ, "PATH": f"{root}:{os.environ['PATH']}", "FIXTURE_ROOT": str(root)},
                capture_output=True, text=True, timeout=10,
            )
            self.assertEqual(result.returncode == 0, expected_success, result.stdout + result.stderr)
            self.assertFalse(Path(str(archive) + ".partial").exists())
            self.assertEqual((root / "calls").read_text().splitlines(), expected_calls)
            if expected_success:
                self.assertEqual(archive.read_bytes(), PAYLOAD)
            else:
                self.assertFalse(archive.exists())

    def test_primary_success_stops(self):
        self.run_download(["https://fixture/good", "https://fixture/fail"], True, ["https://fixture/good"])

    def test_transport_failure_uses_fallback(self):
        sources = ["https://fixture/fail", "https://fixture/good"]
        self.run_download(sources, True, sources)

    def test_corruption_rejected_before_fallback(self):
        sources = ["https://fixture/corrupt", "https://fixture/good"]
        self.run_download(sources, True, sources)

    def test_all_fail_removes_stale_and_partial(self):
        sources = ["https://fixture/fail", "https://fixture/corrupt"]
        self.run_download(sources, False, sources)


    def test_real_https_ranges_are_assembled_and_verified(self):
        chunk = 4 * 1024 * 1024
        data = b"a" * chunk + b"b" * chunk + b"tail"
        ranges = set()
        lock = threading.Lock()

        class RangeHandler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                prefix, numbers = self.headers["Range"].split("=")
                start, end = map(int, numbers.split("-"))
                if prefix != "bytes" or not 0 <= start <= end < len(data):
                    self.send_error(416)
                    return
                with lock:
                    ranges.add((start, end))
                self.send_response(206)
                self.send_header("Content-Range", f"bytes {start}-{end}/{len(data)}")
                self.send_header("Content-Length", str(end - start + 1))
                self.end_headers()
                body = data[start:end + 1]
                if self.path == "/corrupt" and start == 0:
                    body = b"z" + body[1:]
                self.wfile.write(body)

            def log_message(self, *args):
                pass

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            cert, key = root / "cert.pem", root / "key.pem"
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                            "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
                            "-days", "1", "-keyout", str(key), "-out", str(cert)],
                           check=True, capture_output=True)
            server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), RangeHandler)
            context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            context.load_cert_chain(cert, key)
            server.socket = context.wrap_socket(server.socket, server_side=True)
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                env = {**os.environ, "CURL_CA_BUNDLE": str(cert), "NO_PROXY": "127.0.0.1"}
                archive = root / "archive"
                for path in ["good", "corrupt"]:
                    result = subprocess.run(
                        ["bash", str(SCRIPT), str(archive), hashlib.sha256(data).hexdigest(),
                         "--size", str(len(data)), f"https://127.0.0.1:{server.server_port}/{path}"],
                        env=env, capture_output=True, text=True, timeout=15,
                    )
                    self.assertEqual(result.returncode == 0, path == "good", result.stderr)
                    self.assertEqual(ranges, {(0, chunk-1), (chunk, 2*chunk-1), (2*chunk, len(data)-1)})
                    ranges.clear()
                    if path == "good":
                        self.assertEqual(archive.read_bytes(), data)
                    else:
                        self.assertFalse(archive.exists())
                    self.assertEqual(list(root.glob("archive.*")), [])
            finally:
                server.shutdown()
                thread.join()
                server.server_close()


if __name__ == "__main__":
    unittest.main()
