#!/usr/bin/env python3
"""Five-minute health watchdog for the single-host Taproot deployment.

Emails WATCHDOG_ALERT_TO over SMTP_URL only when health state changes (or every
six hours while an incident is still active, plus once on recovery).
"""

import email.message
import fcntl
import http.client
import json
import os
import smtplib
import socket
import ssl
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from datetime import UTC, datetime
from pathlib import Path
from typing import TypedDict

ROOT_DIR = Path(os.environ.get("TAPROOT_DIR", "/srv/taproot"))
STATE_FILE = Path(
    os.environ.get("WATCHDOG_STATE_FILE", str(ROOT_DIR / "run" / "watchdog-state.json"))
)
BACKUP_DIR = Path(os.environ.get("BACKUP_DIR", "/var/backups/taproot"))
PUBLIC_SITE = os.environ.get("WATCHDOG_PUBLIC_SITE", "https://taproothq.work")
SSL_HOST = os.environ.get("WATCHDOG_SSL_HOST", "taproothq.work")
DISK_MAX_PCT = float(os.environ.get("WATCHDOG_DISK_MAX_PCT", "85"))
SSL_MIN_DAYS = int(os.environ.get("WATCHDOG_SSL_MIN_DAYS", "14"))
BACKUP_MAX_HOURS = float(os.environ.get("WATCHDOG_BACKUP_MAX_HOURS", "36"))
REMINDER_SECONDS = 6 * 3600
KEY_CONTAINERS = (
    "taproot-app-1",
    "taproot-web-1",
    "taproot-db-1",
    "taproot-meilisearch-1",
)


class CheckResult(TypedDict):
    failures: dict[str, str]
    restarts: dict[str, int]


def read_env_file(path: Path) -> dict[str, str]:
    out: dict[str, str] = {}
    if not path.is_file():
        return out
    for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        out[key.strip()] = value.strip().strip('"')
    return out


def http_ok(url: str) -> tuple[bool, str]:
    last = ""
    for _ in range(2):
        try:
            req = urllib.request.Request(
                url, headers={"User-Agent": "taproot-watchdog/1.0"}
            )
            with urllib.request.urlopen(req, timeout=15) as resp:
                if 200 <= resp.status < 300:
                    return True, f"HTTP {resp.status}"
                last = f"HTTP {resp.status}"
        except (urllib.error.URLError, http.client.HTTPException, OSError) as exc:
            last = str(exc)
        time.sleep(3)
    return False, last


def run_cmd(args: list[str], timeout: int = 15) -> tuple[int, str]:
    try:
        p = subprocess.run(
            args, capture_output=True, text=True, timeout=timeout, check=False
        )
        return p.returncode, (p.stdout + p.stderr).strip()
    except (OSError, subprocess.SubprocessError) as exc:
        return 1, str(exc)


def ssl_days_left(host: str) -> float:
    ctx = ssl.create_default_context()
    with (
        socket.create_connection((host, 443), timeout=10) as raw,
        ctx.wrap_socket(raw, server_hostname=host) as sock,
    ):
        cert = sock.getpeercert()
    not_after = cert.get("notAfter", "")
    expiry = datetime.strptime(not_after, "%b %d %H:%M:%S %Y %Z").replace(tzinfo=UTC)
    return (expiry - datetime.now(UTC)).total_seconds() / 86400


def load_json_dict(path: Path) -> dict:
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
        return data if isinstance(data, dict) else {}
    except (OSError, ValueError):
        return {}


def run_checks(prev_restarts: dict[str, int]) -> CheckResult:
    failures: dict[str, str] = {}

    ok, detail = http_ok(f"{PUBLIC_SITE.rstrip('/')}/")
    if not ok:
        failures["public_site"] = f"GET {PUBLIC_SITE}/ failed: {detail}"

    ok, detail = http_ok(f"{PUBLIC_SITE.rstrip('/')}/api/v1/stats/catalog")
    if not ok:
        failures["public_api"] = f"GET /api/v1/stats/catalog failed: {detail}"

    rc, out = run_cmd(
        ["docker", "exec", "taproot-db-1", "pg_isready", "-U", "hire", "-d", "hire"], 10
    )
    if rc != 0:
        failures["postgres"] = f"pg_isready failed: {out}"

    current_restarts: dict[str, int] = {}
    for name in KEY_CONTAINERS:
        rc, out = run_cmd(
            [
                "docker",
                "inspect",
                "--format",
                "{{.State.Status}}|{{.State.Paused}}|{{.RestartCount}}",
                name,
            ],
            10,
        )
        if rc != 0:
            failures[f"container:{name}"] = f"inspect failed: {out}"
            continue
        status, paused, restarts_s = ([*out.split("|"), "0"])[:3]
        restarts = int(restarts_s or 0)
        current_restarts[name] = restarts
        if status != "running" or paused == "true":
            failures[f"container:{name}"] = f"status={status} paused={paused}"
        elif name in prev_restarts and restarts > prev_restarts[name]:
            failures[f"restart:{name}"] = (
                f"restarted {restarts - prev_restarts[name]} time(s) in last 5m"
            )

    rc, out = run_cmd(["df", "-P", "/", "--output=pcent"], 10)
    if rc == 0:
        lines = [ln.strip().rstrip("%") for ln in out.splitlines()[1:] if ln.strip()]
        if lines:
            used = float(lines[0])
            if used >= DISK_MAX_PCT:
                failures["disk"] = (
                    f"root filesystem at {used:.0f}% (limit {DISK_MAX_PCT:.0f}%)"
                )

    try:
        days = ssl_days_left(SSL_HOST)
        if days < SSL_MIN_DAYS:
            failures["ssl"] = f"TLS certificate expires in {days:.1f} days"
    except (OSError, ssl.SSLError, ValueError, KeyError) as exc:
        failures["ssl"] = f"certificate check failed: {exc}"

    dumps = sorted(
        BACKUP_DIR.glob("hire-*.dump"), key=lambda p: p.stat().st_mtime, reverse=True
    )
    if not dumps:
        failures["backup"] = f"no hire-*.dump files in {BACKUP_DIR}"
    else:
        age_h = (time.time() - dumps[0].stat().st_mtime) / 3600
        if age_h > BACKUP_MAX_HOURS:
            failures["backup"] = f"newest DB dump {dumps[0].name} is {age_h:.1f}h old"

    STATE_FILE.parent.mkdir(parents=True, exist_ok=True)
    return {"failures": failures, "restarts": current_restarts}


def send_mail(env: dict[str, str], subject: str, body: str) -> None:
    smtp_url = env.get("SMTP_URL", "")
    if not smtp_url:
        raise RuntimeError("SMTP_URL missing from .env")
    u = urllib.parse.urlparse(smtp_url)
    scheme = u.scheme.lower()
    host = u.hostname or ""
    port = u.port or (465 if scheme == "smtps" else 587)
    user = urllib.parse.unquote(u.username or "")
    password = urllib.parse.unquote(u.password or "")
    to_addr = env.get("WATCHDOG_ALERT_TO") or "liuyingbin19222@gmail.com"
    from_addr = env.get("NOTIFY_EMAIL_FROM") or "no-reply@taproothq.work"
    msg = email.message.EmailMessage()
    msg["Subject"] = subject
    msg["From"] = from_addr if "<" in from_addr else f"Taproot Watchdog <{from_addr}>"
    msg["To"] = to_addr
    msg.set_content(body)

    if scheme == "smtps":
        with smtplib.SMTP_SSL(host, port, timeout=25) as client:
            if user and password:
                client.login(user, password)
            client.send_message(msg)
    else:
        with smtplib.SMTP(host, port, timeout=25) as client:
            client.starttls(context=ssl.create_default_context())
            if user and password:
                client.login(user, password)
            client.send_message(msg)


def format_report(failures: dict[str, str]) -> str:
    lines = [f"Checked at {datetime.now(UTC).strftime('%Y-%m-%d %H:%M:%S')} UTC", ""]
    if failures:
        lines.append("Failing checks:")
        lines.extend(f"- {k}: {v}" for k, v in sorted(failures.items()))
    else:
        lines.append("All checks passing.")
    return "\n".join(lines) + "\n"


def main() -> int:
    test_mode = "--test-alert" in sys.argv
    env = read_env_file(ROOT_DIR / ".env")
    lock_path = Path("/tmp/taproot-watchdog.lock")
    with lock_path.open("w", encoding="utf-8") as lockf:
        try:
            fcntl.flock(lockf.fileno(), fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            print("watchdog already running; skipped")
            return 0

        state = load_json_dict(STATE_FILE)
        prev_restarts: dict[str, int] = state.get("restarts") or {}
        prev_failures: dict[str, str] = state.get("failures") or {}
        result = run_checks(prev_restarts)
        failures = result["failures"]
        restarts = result["restarts"]

        if test_mode:
            body = format_report(failures)
            send_mail(env, "[Taproot Watchdog] TEST alert — current status", body)
            print(
                f"test alert email sent to {env.get('WATCHDOG_ALERT_TO')}; "
                f"current failures={len(failures)}"
            )
            return 0

        now = time.time()
        alerted_at: dict[str, float] = state.get("alerted_at") or {}
        new_keys = set(failures) - set(prev_failures)
        due_reminders = [
            k for k in failures if now - alerted_at.get(k, 0) >= REMINDER_SECONDS
        ]
        recovered = not failures and bool(prev_failures)

        if failures and (new_keys or due_reminders):
            send_mail(
                env,
                f"[Taproot Watchdog] ALERT ({len(failures)} failing checks)",
                format_report(failures),
            )
            for k in failures:
                alerted_at[k] = now
            print(f"alert email sent ({len(failures)} failing)")
        elif recovered:
            resolved = sorted(set(prev_failures) - set(failures))
            send_mail(
                env,
                "[Taproot Watchdog] RECOVERED — all checks passing",
                f"Resolved checks: {', '.join(resolved)}\n\n" + format_report({}),
            )
            alerted_at = {}
            print("recovery email sent")
        else:
            alerted_at = {k: v for k, v in alerted_at.items() if k in failures}
            print(
                f"ok={len(failures) == 0} failing={len(failures)} "
                "(no state change requiring mail)"
            )

        payload = json.dumps(
            {"failures": failures, "restarts": restarts, "alerted_at": alerted_at}
        )
        tmp = STATE_FILE.with_suffix(".json.tmp")
        tmp.write_text(payload, encoding="utf-8")
        tmp.replace(STATE_FILE)
    return 0


if __name__ == "__main__":
    sys.exit(main())
