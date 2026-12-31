import fcntl
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[1] / "deploy.sh"
MOCK_COMMAND = r'''
import json
import os
from pathlib import Path
import sys

name = Path(sys.argv[0]).name
args = sys.argv[1:]
with open(os.environ["DEPLOY_TEST_LOG"], "a") as log:
    log.write(json.dumps([name, *args]) + "\n")
if name == os.environ.get("DEPLOY_TEST_FAIL_BUILD"):
    sys.exit(1)
if name == "go":
    output = Path(args[args.index("-o") + 1])
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text("test binary")
elif name == "npm" and args[-2:] == ["run", "build"]:
    dist = Path(args[1]) / "dist"
    dist.mkdir(parents=True, exist_ok=True)
    (dist / "index.html").write_text("test frontend")
elif name == "docker" and "--format" in args:
    print("image-" + args[-1])
elif name in ("curl", "sudo"):
    current = Path(os.environ["APP_DIR"]) / "current"
    failing = os.environ.get("DEPLOY_TEST_FAIL_RELEASE")
    if failing and current.is_symlink() and failing in str(current.resolve()):
        if name == "curl" or ("start" in args and os.environ.get("DEPLOY_TEST_FAIL_START")):
            sys.exit(1)
'''


class DeploymentTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        root = Path(self.temp.name)
        self.app = root / "app"
        self.app.mkdir()
        (self.app / ".env").write_text("production configuration")
        data = self.app / "data"
        data.mkdir()
        (data / "browser-state.key").write_bytes(b"existing key")
        self.origin = root / "origin"
        self.origin.mkdir()
        self.git(self.origin, "init", "-b", "main")
        for directory in ("migrations", "frontend", "browser-service", "internal/agent/sandbox"):
            (self.origin / directory).mkdir(parents=True)
        migration = b"CREATE TABLE example (id INT);\n"
        (self.origin / "migrations/000001_init.up.sql").write_bytes(migration)
        (self.origin / "frontend/package.json").write_text("{}")
        self.git(self.origin, "add", ".")
        self.git(self.origin, "-c", "user.name=Deployment Test", "-c", "user.email=deploy@example.test", "commit", "-m", "fixture")
        self.commit = self.git(self.origin, "rev-parse", "HEAD").strip()
        self.git(root, "clone", str(self.origin), str(self.app / "repo"))
        self.manifest = hashlib.sha256(migration).hexdigest() + "  migrations/000001_init.up.sql\n"
        (self.app / "migrations.applied").write_text(self.manifest)
        self.log = root / "commands.jsonl"
        mock_bin = root / "bin"
        mock_bin.mkdir()
        for name in ("go", "npm", "docker", "sudo", "curl"):
            command = mock_bin / name
            command.write_text("#!" + sys.executable + "\n" + MOCK_COMMAND)
            command.chmod(0o755)
        self.env = {
            **os.environ,
            "APP_DIR": str(self.app),
            "PATH": str(mock_bin) + os.pathsep + os.environ["PATH"],
            "DEPLOY_TEST_LOG": str(self.log),
            "DEPLOY_HEALTH_TIMEOUT": "0.2s",
        }

    def git(self, directory, *args):
        return subprocess.run(["git", "-C", str(directory), *args], check=True, capture_output=True, text=True).stdout

    def run_deploy(self, *args):
        return subprocess.run(["bash", str(SCRIPT), *args], env=self.env, capture_output=True, text=True)

    def old_release(self):
        release = self.app / "releases/old"
        release.mkdir(parents=True)
        (release / "migrations.sha256").write_text(self.manifest)
        (release / "browser-image").write_text("old-browser\n")
        (release / "sandbox-image").write_text("old-sandbox\n")
        (self.app / "current").symlink_to(release)
        return release

    def commands(self):
        return [json.loads(line) for line in self.log.read_text().splitlines()] if self.log.exists() else []

    def test_builds_before_stopping_and_preserves_configuration_and_data(self):
        old = self.old_release()
        result = self.run_deploy(self.commit)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(self.commit, str((self.app / "current").resolve()))
        self.assertEqual((self.app / "previous").resolve(), old)
        self.assertEqual((self.app / ".env").read_text(), "production configuration")
        self.assertEqual((self.app / "data/browser-state.key").read_bytes(), b"existing key")
        commands = self.commands()
        stop = commands.index(["sudo", "-n", "systemctl", "stop", "swift.service"])
        self.assertTrue(all(command[0] not in ("go", "npm") and command[:2] != ["docker", "build"] for command in commands[stop:]))
        self.assertTrue(all(command[:2] != ["docker", "tag"] for command in commands[:stop]))

    def test_failed_build_does_not_stop_current_service(self):
        old = self.old_release()
        self.env["DEPLOY_TEST_FAIL_BUILD"] = "npm"
        self.assertNotEqual(self.run_deploy(self.commit).returncode, 0)
        self.assertEqual((self.app / "current").resolve(), old)
        self.assertFalse(any(command[0] == "sudo" for command in self.commands()))

    def test_unapplied_migrations_stop_deployment_before_building(self):
        old = self.old_release()
        (self.app / "migrations.applied").write_text("outdated schema")
        result = self.run_deploy(self.commit)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("数据库迁移记录", result.stderr)
        self.assertEqual((self.app / "current").resolve(), old)
        self.assertEqual(self.commands(), [])

    def test_failed_health_check_restores_old_release_and_images(self):
        old = self.old_release()
        self.env["DEPLOY_TEST_FAIL_RELEASE"] = self.commit
        self.assertNotEqual(self.run_deploy(self.commit).returncode, 0)
        self.assertEqual((self.app / "current").resolve(), old)
        self.assertIn(["docker", "tag", "old-browser", "swift-browser:v2"], self.commands())
        self.assertIn(["docker", "tag", "old-sandbox", "agent-sandbox:dev"], self.commands())
        self.assertFalse((self.app / "previous").exists())

    def test_failed_first_deployment_does_not_leave_a_current_release(self):
        self.env["DEPLOY_TEST_FAIL_RELEASE"] = self.commit
        self.assertNotEqual(self.run_deploy(self.commit).returncode, 0)
        self.assertFalse((self.app / "current").is_symlink())
        self.assertEqual(self.commands()[-1], ["sudo", "-n", "systemctl", "stop", "swift.service"])

    def test_failed_systemd_start_restores_old_release(self):
        old = self.old_release()
        self.env["DEPLOY_TEST_FAIL_RELEASE"] = self.commit
        self.env["DEPLOY_TEST_FAIL_START"] = "1"
        self.assertNotEqual(self.run_deploy(self.commit).returncode, 0)
        self.assertEqual((self.app / "current").resolve(), old)
        self.assertEqual(self.commands()[-1][0], "curl")

    def test_manual_rollback_uses_saved_release_without_rebuilding(self):
        old = self.old_release()
        result = self.run_deploy(self.commit)
        self.assertEqual(result.returncode, 0, result.stderr)
        newer = (self.app / "current").resolve()
        self.log.write_text("")
        result = self.run_deploy("rollback")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.app / "current").resolve(), old)
        self.assertEqual((self.app / "previous").resolve(), newer)
        self.assertFalse(any(command[0] in ("go", "npm") or command[:2] == ["docker", "build"] for command in self.commands()))

    def test_incompatible_schema_blocks_rollback_before_stopping(self):
        old = self.old_release()
        result = self.run_deploy(self.commit)
        self.assertEqual(result.returncode, 0, result.stderr)
        current = (self.app / "current").resolve()
        (old / "migrations.sha256").write_text("different schema")
        self.log.write_text("")
        self.assertNotEqual(self.run_deploy("rollback").returncode, 0)
        self.assertEqual((self.app / "current").resolve(), current)
        self.assertEqual(self.commands(), [])

    def test_concurrent_deployment_cannot_change_current_service(self):
        old = self.old_release()
        with (self.app / "deploy.lock").open("w") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            result = self.run_deploy(self.commit)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("已有发布正在执行", result.stderr)
        self.assertEqual((self.app / "current").resolve(), old)
        self.assertEqual(self.commands(), [])
