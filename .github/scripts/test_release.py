"""Tests of the scripts of release.yml and deploy.yml (story 4.8) against a
fake GitHub, a fake Portainer, a fake docker and a served release. Linux, in
the ci only:

    python3 -m unittest discover -s .github/scripts -v

RELEASE_TOOL and SERVER_BIN name the binaries built by the job; RELEASE_TOOL
trusts the key that signed SIGNED_DIR, a release made by the job.
"""

import base64
import hashlib
import http.server
import json
import os
import pathlib
import shutil
import subprocess
import tempfile
import threading
import unittest
import urllib.parse

HERE = pathlib.Path(__file__).resolve().parent
SHA = "a" * 40
OTHER = "b" * 40
REPO = "owner/syncsave"
TOKEN = "fake-token-for-tests"
VERSION = "1.4.0"
IMAGE = "ghcr.io/owner/syncsave-release@sha256:" + "c" * 64


class Fake(http.server.ThreadingHTTPServer):
    """An HTTP server whose answers are routes: (method, path) -> function
    of the request returning (status, body)."""

    def __init__(self):
        self.routes = {}
        self.seen = []
        fake = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def handle_one(self):
                parts = urllib.parse.urlsplit(self.path)
                raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                self.query = dict(urllib.parse.parse_qsl(parts.query))
                self.body = raw
                fake.seen.append((self.command, parts.path, self.query, raw, dict(self.headers)))
                route = fake.routes.get((self.command, parts.path))
                status, body = route(self) if route else (404, {"message": "no route"})
                data = body if isinstance(body, bytes) else json.dumps(body).encode()
                self.send_response(status)
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            do_GET = do_POST = do_DELETE = handle_one

            def log_message(self, *args):
                pass

        super().__init__(("127.0.0.1", 0), Handler)
        self.url = "http://127.0.0.1:%d" % self.server_address[1]
        threading.Thread(target=self.serve_forever, daemon=True).start()

    def calls(self, method, path=None):
        return [c for c in self.seen if c[0] == method and (path is None or c[1] == path)]

    def stop(self):
        self.shutdown()
        self.server_close()


class Case(unittest.TestCase):
    def setUp(self):
        self.dir = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)

    def script(self, name, *args, **env):
        base = {"PATH": env.pop("PATH", os.environ["PATH"]), "HOME": str(self.dir), "TMPDIR": str(self.dir)}
        done = subprocess.run(
            ["bash", str(HERE / name), *args], env={**base, **env}, capture_output=True, text=True, timeout=120
        )
        self.output = done.stdout + done.stderr
        for secret in (TOKEN, base64.b64encode(TOKEN.encode()).decode()):
            self.assertNotIn(secret, self.output, "a token is printed")
        return done.returncode

    def fake(self):
        server = Fake()
        self.addCleanup(server.stop)
        return server


class CiRun(Case):
    """release-ci-run.sh: E04-REQ-140 to E04-REQ-142."""

    def run_with(self, runs=None, head=SHA, tags=(), **env):
        self.github = self.fake()
        base = "/repos/" + REPO
        self.github.routes = {
            ("GET", base + "/git/ref/heads/main"): lambda r: (200, {"object": {"sha": head}}),
            ("GET", base + "/git/matching-refs/tags/v" + VERSION): lambda r: (200, list(tags)),
            ("GET", base + "/actions/workflows/ci.yml/runs"): lambda r: (200, {"workflow_runs": runs or []}),
        }
        self.out = self.dir / "output"
        self.out.write_text("")
        values = {
            "GITHUB_REPOSITORY": REPO, "GITHUB_REF": "refs/heads/main", "GITHUB_SHA": SHA,
            "GITHUB_API_URL": self.github.url, "GITHUB_OUTPUT": str(self.out), "GH_TOKEN": TOKEN,
            "VERSION": VERSION, "APP_VERSION": VERSION,
        }
        return self.script("release-ci-run.sh", **{**values, **env})

    @staticmethod
    def ci(**changes):
        run = {
            "id": 7, "run_number": 3, "head_sha": SHA, "head_branch": "main", "event": "push",
            "head_repository": {"full_name": REPO}, "status": "completed", "conclusion": "success",
        }
        return {**run, **changes}

    def refused(self, why, code):
        self.assertNotEqual(code, 0, self.output)
        self.assertIn(why, self.output)
        self.assertEqual(self.out.read_text(), "")

    def test_green(self):
        self.assertEqual(self.run_with([self.ci()]), 0, self.output)
        self.assertEqual(self.out.read_text(), "run_id=7\n")

    def test_last_run_counts(self):
        runs = [self.ci(), self.ci(id=8, run_number=4, conclusion="failure")]
        self.refused("not green (completed, failure)", self.run_with(runs))

    def test_not_green(self):
        self.refused("not green (absent)", self.run_with([]))
        for status, conclusion in (("completed", "failure"), ("completed", "cancelled"), ("in_progress", None)):
            self.refused("not green (" + status, self.run_with([self.ci(status=status, conclusion=conclusion)]))

    def test_foreign_runs_never_count(self):
        for change in (
            {"event": "pull_request"}, {"event": "workflow_dispatch"}, {"head_branch": "work"},
            {"head_sha": OTHER}, {"head_repository": {"full_name": "fork/syncsave"}},
        ):
            self.refused("not green (absent)", self.run_with([self.ci(**change)]))

    def test_moved_head_and_other_branch(self):
        self.refused("main moved", self.run_with([self.ci()], head=OTHER))
        self.refused("only published from main", self.run_with([self.ci()], GITHUB_REF="refs/heads/work"))

    def test_versions(self):
        self.refused("the desktop application of this commit is", self.run_with([self.ci()], APP_VERSION="1.5.0"))
        for bad in ("v1.4.0", "1.4", "", "1.4.0\n::set-output name=x::y", "$(id)", "1.04.0"):
            code = self.run_with([self.ci()], VERSION=bad, APP_VERSION=bad)
            self.refused("the version asked is not X.Y.Z", code)
            self.assertNotIn("set-output", self.output)
            self.assertEqual(self.github.seen, [])

    def test_tag(self):
        ref = {"ref": "refs/tags/v" + VERSION, "object": {"sha": OTHER}}
        self.refused("already the tag of another commit", self.run_with([self.ci()], tags=[ref]))
        same = {"ref": "refs/tags/v" + VERSION, "object": {"sha": SHA}}
        self.assertEqual(self.run_with([self.ci()], tags=[same]), 0, self.output)
        longer = {"ref": "refs/tags/v" + VERSION + "1", "object": {"sha": OTHER}}
        self.assertEqual(self.run_with([self.ci()], tags=[longer]), 0, self.output)


class Tag(Case):
    """release-tag.sh: E04-REQ-148."""

    def run_with(self, tags=(), status=201):
        self.github = self.fake()
        base = "/repos/" + REPO + "/git"
        self.github.routes = {
            ("GET", base + "/matching-refs/tags/v" + VERSION): lambda r: (200, list(tags)),
            ("POST", base + "/refs"): lambda r: (status, {}),
        }
        code = self.script(
            "release-tag.sh", GITHUB_REPOSITORY=REPO, GITHUB_SHA=SHA, GITHUB_API_URL=self.github.url,
            GH_TOKEN=TOKEN, VERSION=VERSION,
        )
        self.posted = [json.loads(c[3]) for c in self.github.calls("POST")]
        return code

    def test_new(self):
        self.assertEqual(self.run_with(), 0, self.output)
        self.assertEqual(self.posted, [{"ref": "refs/tags/v" + VERSION, "sha": SHA}])

    def test_already_there(self):
        self.assertEqual(self.run_with([{"ref": "refs/tags/v" + VERSION, "object": {"sha": SHA}}]), 0, self.output)
        self.assertEqual(self.posted, [])

    def test_elsewhere(self):
        self.assertNotEqual(self.run_with([{"ref": "refs/tags/v" + VERSION, "object": {"sha": OTHER}}]), 0)
        self.assertEqual(self.posted, [])

    def test_refused(self):
        self.assertNotEqual(self.run_with(status=403), 0)


class Portainer(Case):
    """portainer-run.sh: E04-REQ-145."""

    def run_with(self, exit_code=0, pull=b'{"status":"Pull complete"}\n', create=201, start=204, image=IMAGE, states=None):
        self.portainer = self.fake()
        base = "/api/endpoints/3/docker"
        states = list(states or ["created", "running", "exited"])

        def inspect(request):
            state = states.pop(0) if len(states) > 1 else states[0]
            return 200, {"Image": "sha256:" + "f" * 64, "State": {"Status": state, "ExitCode": exit_code}}

        registries = [
            {"Id": 1, "URL": "docker.io", "Authentication": True},
            {"Id": 2, "URL": "ghcr.io", "Authentication": False},
            {"Id": 5, "URL": "ghcr.io", "Authentication": True},
        ]
        self.portainer.routes = {
            ("GET", "/api/registries"): lambda r: (200, registries),
            ("POST", base + "/images/create"): lambda r: (200, pull),
            ("POST", base + "/containers/create"): lambda r: (create, {"Id": "abc"}),
            ("POST", base + "/containers/abc/start"): lambda r: (start, b""),
            ("GET", base + "/containers/abc/json"): inspect,
            ("GET", base + "/containers/abc/logs"): lambda r: (200, b"place: done\r\n::set-env name=A::b\r\n"),
            ("DELETE", base + "/containers/syncsave-release"): lambda r: (204, b""),
            ("DELETE", base + "/images/sha256:" + "f" * 64): lambda r: (200, []),
        }
        code = self.script(
            "portainer-run.sh", image, PORTAINER_URL=self.portainer.url, PORTAINER_API_KEY=TOKEN,
            PORTAINER_ENDPOINT_ID="3", POLL_SECONDS="0",
        )
        self.removed = self.portainer.calls("DELETE", base + "/containers/syncsave-release")
        self.created = self.portainer.calls("POST", base + "/containers/create")
        return code

    def test_container(self):
        self.assertEqual(self.run_with(), 0, self.output)
        self.assertIn("  place: done", self.output)
        self.assertNotIn("\n::set-env", self.output)
        [pull] = self.portainer.calls("POST", "/api/endpoints/3/docker/images/create")
        self.assertEqual(pull[2], {"fromImage": IMAGE.split("@")[0], "tag": IMAGE.split("@")[1]})
        self.assertEqual(json.loads(base64.b64decode(pull[4]["X-Registry-Auth"])), {"registryId": 5})
        [create] = self.created
        self.assertEqual(create[2], {"name": "syncsave-release"})
        body = json.loads(create[3])
        host = body["HostConfig"]
        self.assertEqual(body["Image"], IMAGE)
        self.assertIs(body["NetworkDisabled"], True)
        self.assertEqual(host["NetworkMode"], "none")
        self.assertEqual(host["CapDrop"], ["ALL"])
        self.assertIs(host["ReadonlyRootfs"], True)
        self.assertNotIn("Privileged", host)
        self.assertNotIn("Binds", host)
        # INV-12: within the 0.20 core left by the stack.
        self.assertLessEqual(host["NanoCpus"], 200_000_000)
        self.assertGreater(host["NanoCpus"], 0)
        self.assertEqual(host["Memory"], 256 * 1024 * 1024)
        self.assertEqual(host["Mounts"], [{"Type": "volume", "Source": "syncsave-releases", "Target": "/releases"}])
        self.assertEqual(len(self.removed), 2, "removed before and after")
        self.assertEqual(self.portainer.seen[-1][:2], ("DELETE", "/api/endpoints/3/docker/images/sha256:" + "f" * 64))
        # E04-REQ-152: no key is asked for nor given.
        self.assertNotIn(b"KEY", create[3].upper())
        self.assertNotIn("Env", body)

    def test_removed_after_a_failure(self):
        self.assertNotEqual(self.run_with(exit_code=1), 0)
        self.assertIn("exit code 1", self.output)
        self.assertEqual(self.portainer.seen[-2][:2], self.removed[-1][:2])
        self.assertNotEqual(self.run_with(start=500), 0)
        self.assertEqual(len(self.removed), 2)

    def test_pull_failure_in_the_stream(self):
        self.assertNotEqual(self.run_with(pull=b'{"status":"Pulling"}\n{"error":"denied"}\n'), 0)
        self.assertIn("denied", self.output)
        self.assertEqual(self.created, [])

    def test_image_by_digest_only(self):
        self.assertNotEqual(self.run_with(image="ghcr.io/owner/syncsave-release:latest"), 0)
        self.assertEqual(self.portainer.seen, [])


class PushImage(Case):
    """push-image.sh: E04-REQ-153."""

    def push(self, failures, layers=0):
        fake = self.dir / "bin"
        fake.mkdir(exist_ok=True)
        count = self.dir / "count"
        count.write_text("0")
        docker = fake / "docker"
        docker.write_text(
            '#!/bin/sh\nn=$(($(cat "$COUNT") + 1)); echo "$n" >"$COUNT"\n[ "$n" -gt "$LAYERS" ] || echo "abc$n: Pushed"\n[ "$1 $2" = "push image:1" ] && [ "$n" -gt "$FAILURES" ]\n'
        )
        docker.chmod(0o755)
        code = self.script(
            "push-image.sh", "image:1", PATH="%s:%s" % (fake, os.environ["PATH"]),
            COUNT=str(count), FAILURES=str(failures), LAYERS=str(layers), PUSH_RETRY_SECONDS="0",
        )
        return code, int(count.read_text())

    def test_attempts(self):
        self.assertEqual(self.push(0), (0, 1))
        self.assertEqual(self.push(2), (0, 3))
        self.assertEqual(self.push(3), (1, 3))

    def test_an_attempt_that_goes_on_does_not_count(self):
        self.assertEqual(self.push(5, layers=4), (0, 6))
        self.assertEqual(self.push(9, layers=2), (1, 5))
        self.assertEqual(self.push(99, layers=99), (1, 10))


@unittest.skipUnless(os.environ.get("SIGNED_DIR"), "needs the signed release of the job")
class PublicCheck(Case):
    """release-public-check.sh against a real folder of releases: E04-REQ-147,
    E04-REQ-149. The Service serves these bytes as they are."""

    def setUp(self):
        super().setUp()
        self.site = self.dir / "site"
        shutil.copytree(os.environ["SIGNED_DIR"], self.site)
        self.list = os.environ["FILES_TXT"]
        self.version = os.environ["SIGNED_VERSION"]
        self.server = self.fake()
        for path in self.site.iterdir():
            route = "/v1/releases/manifest" if path.name == "manifest.json" else "/v1/releases/files/" + path.name
            self.server.routes[("GET", route)] = lambda r, p=path: (200, p.read_bytes()) if p.exists() else (404, {})

    def check(self, **env):
        values = {
            "SITE_URL": self.server.url, "VERSION": self.version, "CHECK_HTTP": "1", "CHECK_TRIES": "1",
            "RELEASE_TOOL": os.environ["RELEASE_TOOL"],
        }
        return self.script("release-public-check.sh", self.list, **{**values, **env})

    def biggest(self):
        return max(self.site.iterdir(), key=lambda p: p.stat().st_size)

    def test_served_whole(self):
        self.assertEqual(self.check(), 0, self.output)

    def test_changed_file(self):
        path = self.biggest()
        data = bytearray(path.read_bytes())
        data[len(data) // 2] ^= 1
        path.write_bytes(data)
        self.assertNotEqual(self.check(), 0)
        self.assertIn("update_digest_mismatch", self.output)

    def test_missing_and_truncated_file(self):
        path = self.biggest()
        path.write_bytes(path.read_bytes()[:-1])
        self.assertNotEqual(self.check(), 0)
        self.assertIn("update_size_mismatch", self.output)
        path.unlink()
        self.assertNotEqual(self.check(), 0)
        self.assertIn("is not served", self.output)

    def test_forged_manifest(self):
        path = self.site / "manifest.json"
        envelope = json.loads(path.read_text())
        manifest = json.loads(base64.b64decode(envelope["manifest"]))
        manifest["files"][0]["size"] += 1
        envelope["manifest"] = base64.b64encode(json.dumps(manifest, separators=(",", ":")).encode()).decode()
        path.write_text(json.dumps(envelope))
        self.assertNotEqual(self.check(), 0)
        self.assertIn("update_invalid_signature", self.output)
        manifest["files"][0]["name"] = "../../etc/passwd"
        envelope["manifest"] = base64.b64encode(json.dumps(manifest).encode()).decode()
        path.write_text(json.dumps(envelope))
        self.assertNotEqual(self.check(), 0)
        self.assertIn("names a file wrongly", self.output)

    def test_other_version_and_other_files(self):
        self.assertNotEqual(self.check(VERSION="99.0.0"), 0)
        self.assertIn("does not serve version", self.output)
        other = self.dir / "files.txt"
        other.write_text(pathlib.Path(self.list).read_text().replace("linux-amd64 ", "linux-amd64  ", 1))
        self.list = str(other)
        self.assertNotEqual(self.check(), 0)
        self.assertIn("not the files of the ci", self.output)

    def test_https_only(self):
        self.assertNotEqual(self.check(CHECK_HTTP=""), 0)
        self.assertNotEqual(self.check(SITE_URL="http://example.test"), 0)
        self.assertEqual(self.server.seen, [])


class Published(Case):
    """release-published.sh, before any approval: E04-REQ-143, E04-REQ-150."""

    FILES = [("daemon", "linux-amd64", "syncsave", 10, "d" * 64), ("muos", "linux-arm64", "SyncSave", 20, "e" * 64)]

    def compare(self, published=None, status=200, body=None, files=None, **env):
        server = self.fake()
        if body is None:
            names = ("kind", "target", "name", "size", "sha256")
            manifest = {"version": published, "files": [dict(zip(names, f)) for f in files or self.FILES]}
            body = {"manifest": base64.b64encode(json.dumps(manifest).encode()).decode()}
        server.routes[("GET", "/v1/releases/manifest")] = lambda r: (status, body)
        listed = self.dir / "files.txt"
        listed.write_text("".join(" ".join(map(str, f)) + "\n" for f in reversed(self.FILES)))
        return self.script(
            "release-published.sh", str(listed), **{"SITE_URL": server.url, "CHECK_HTTP": "1", "VERSION": "1.10.0", **env}
        )

    def test_first_release(self):
        self.assertEqual(self.compare(status=404, body={"code": "release_not_found"}), 0, self.output)
        self.assertNotEqual(self.compare(status=404, body=b"404 page not found"), 0)

    def test_order(self):
        self.assertEqual(self.compare("1.9.0"), 0, self.output)
        self.assertEqual(self.compare("0.99.99"), 0, self.output)
        for newer in ("1.10.1", "2.0.0", "1.11.0"):
            self.assertNotEqual(self.compare(newer), 0)
            self.assertIn("is older than", self.output)

    def test_same_version(self):
        self.assertEqual(self.compare("1.10.0"), 0, self.output)
        self.assertIn("taken up again", self.output)
        # Story 10.7: the job that compares knows no signed APK yet.
        apk = ("android", "android-arm64", "SyncSave-1.10.0-android.apk", 30, "a" * 64)
        self.assertEqual(self.compare("1.10.0", files=[*self.FILES, apk]), 0, self.output)
        changed = [self.FILES[0], self.FILES[1][:4] + ("f" * 64,)]
        self.assertNotEqual(self.compare("1.10.0", files=changed), 0)
        self.assertIn("other files", self.output)

    def test_unreadable(self):
        self.assertNotEqual(self.compare(status=503, body={"code": "sync_disabled"}), 0)
        self.assertNotEqual(self.compare(status=403, body=b"blocked"), 0)
        self.assertNotEqual(self.compare(body={"manifest": "%%%"}), 0)
        self.assertNotEqual(self.compare("1.9.0", SITE_URL="http://example.test"), 0)


class SignedMac(Case):
    def test_the_signed_image_takes_its_place(self):
        files = self.dir / "files"
        files.mkdir()
        image = self.dir / "signed.dmg"
        image.write_bytes(b"signed application")
        digest = hashlib.sha256(b"signed application").hexdigest()
        name = f"SyncSave-{VERSION}-macos.dmg"
        (files / name).write_bytes(b"ad hoc")
        other = "daemon linux-amd64 syncsave 1 " + "0" * 64 + "\n"
        listed = files / "files.txt"
        before = f"desktop darwin-universal {name} 6 {'1' * 64}\n{other}"
        listed.write_text(before)

        def take(**env):
            return self.script("release-macos.sh", str(image), str(files), **{"VERSION": VERSION, "SIGNED_SHA256": digest, **env})

        self.assertNotEqual(take(SIGNED_SHA256="f" * 64), 0)
        self.assertNotEqual(take(VERSION="1.4.1"), 0)
        self.assertEqual(listed.read_text(), before)
        self.assertEqual(take(), 0, self.output)
        self.assertEqual(listed.read_text(), f"desktop darwin-universal {name} 18 {digest}\n{other}")
        self.assertEqual((files / name).read_bytes(), b"signed application")


if __name__ == "__main__":
    unittest.main()
