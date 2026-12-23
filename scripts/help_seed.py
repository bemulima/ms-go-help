"""Resumable, create-only Help import via the official CLI."""
import getpass
import http.client
import warnings
from functools import lru_cache
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def show(value):
    print(json.dumps(value, ensure_ascii=False, indent=2), flush=True)


@lru_cache(maxsize=1)
def local_session():
    if not sys.stdin.isatty() or os.environ["HELP_CONTAINER"] != "learning-workspace-local-help-1":
        raise ValueError("Set HELP_ACCESS_TOKEN for noninteractive or custom container use")
    email = input("Email администратора платформы: ").strip()
    if not email:
        raise ValueError("Не указан email")
    conn = http.client.HTTPConnection("127.0.0.1", 7071, timeout=15)
    try:
        with warnings.catch_warnings():
            warnings.simplefilter("error", getpass.GetPassWarning)
            password = getpass.getpass("Пароль администратора: ")
        if not password:
            raise ValueError("Не указан пароль")
        conn.request("POST", "/api/auth/v1/auth/signin",
                     json.dumps({"email": email, "password": password}),
                     {"Content-Type": "application/json"})
        response = conn.getresponse()
        if response.status != 200:
            raise ValueError(f"Вход в админку не выполнен (HTTP {response.status})")
        token = json.loads(response.read(65536)).get("access_token")
        if not isinstance(token, str) or not token:
            raise ValueError("Сервис авторизации не вернул токен")
        return token
    except getpass.GetPassWarning:
        raise ValueError("Для скрытого ввода пароля нужен терминал") from None
    finally:
        conn.close()


def cli(*args, data=None):
    if data is not None:
        args += ("--file", "/dev/stdin")
    payload = json.dumps(data).encode() if data is not None else b""
    if args[:2] == ("seed", "validate") or os.getenv("HELP_API_ORIGIN"):
        cmd = [binary, *args]
    else:
        token = os.environ.get("HELP_ACCESS_TOKEN") or local_session()
        if not token or len(token.splitlines()) != 1 or "\n" in token or "\r" in token:
            raise ValueError("Set HELP_ACCESS_TOKEN in the environment")
        # Never pass the bearer on the command line.
        payload = token.encode() + b"\n" + payload
        cmd = ["docker", "exec", "-i", os.environ["HELP_CONTAINER"], "sh", "-ec",
               'IFS= read -r HELP_ACCESS_TOKEN; export HELP_ACCESS_TOKEN '
               'HELP_API_ORIGIN=http://127.0.0.1:8080; exec /usr/local/bin/ms-go-help-cli "$@"',
               "help", *args]
    result = subprocess.run(cmd, input=payload, stdout=subprocess.PIPE, check=True)
    return json.loads(result.stdout)


def versions(value):
    return value["draft_version"], value["release_version"]


def canonical(obj):
    # The read API adds revision metadata and sorts unordered collections.
    out = {k: v for k, v in obj.items() if k not in ("id", "expected_revision")
           and v not in (None, "", [], 0)}
    for key in ("translations", "aliases", "intents", "relations", "conditions",
                "audience_roles", "capabilities"):
        if key in out:
            out[key] = sorted(out[key], key=lambda x: json.dumps(x, sort_keys=True))
    return out


def snapshot(version):
    records = {}
    for kind in ("category", "topic", "article"):
        offset = 0
        while True:
            page = cli("draft", "list", "--kind", kind, "--limit", "10", "--offset", str(offset))
            if versions(page) != version:
                raise ValueError("Catalog changed during read")
            for row in page["items"]:
                d = row["draft"]
                key = (kind, d["code"]) if kind != "article" else (kind, d["topic_id"], d["variant"])
                if key in records:
                    raise ValueError(f"Duplicate draft: {key}")
                records[key] = row
            if not page["truncated"]:
                break
            if not page["items"]:
                raise ValueError("Incomplete draft page")
            offset += len(page["items"])
    return records


def registry(seed):
    reg = cli("capability", "registry")
    entries = {x["code"]: x["configured"] for x in reg["entries"]}
    codes = [b["code"] for t in seed["topics"] for b in t.get("capabilities", [])]
    if reg["actor_type"] != "teacher" or set(codes) - entries.keys():
        raise ValueError("Unknown teacher capability binding")
    show({"policy_release": reg["policy_release"], "configured": {k: entries[k] for k in codes}})


def run(action):
    if action == "seed-status":
        return show(cli("catalog", "status"))
    locale = os.environ.get("HELP_LOCALE", "ru")
    if action == "capabilities-preview":
        v, _ = versions(cli("catalog", "status"))
        return show(cli("capability", "preview", "--locale", locale, "--expected-draft-version", str(v)))
    raw = Path(os.environ["SEED_FILE"]).read_bytes()
    seed = json.loads(raw)
    show(cli("seed", "validate", data=seed))
    if action == "seed-validate":
        return
    caps = any(t.get("capabilities") for t in seed["topics"])
    if caps or action == "capabilities-check":
        registry(seed)
    if action == "capabilities-check":
        return
    v, release = versions(cli("catalog", "status"))
    rows = snapshot((v, release))
    digest = hashlib.sha256(raw).hexdigest()
    pending = False
    ids = {}
    for kind, collection in (("category", "categories"), ("topic", "topics"), ("article", "articles")):
        for item in seed[collection]:
            d = dict(item, status="ACTIVE")
            if kind == "category":
                parent = d.pop("parent", "")
                if parent:
                    d["parent_id"] = ids["category", parent]
            elif kind == "topic":
                d["category_id"] = ids["category", d.pop("category")]
            else:
                d["topic_id"] = ids["topic", d.pop("topic")]
            key = (kind, d["code"]) if kind != "article" else (kind, d["topic_id"], d["variant"])
            row = rows.pop(key, None)
            if row:
                if canonical(row["draft"]) != canonical(d):
                    raise ValueError(f"Conflicting draft: {key}")
                pending |= not row["published_revision"]
            else:
                if action == "seed-publish":
                    raise ValueError(f"Missing draft: {key}")
                body = {"expected_draft_version": v, "seed_profile": seed["profile"],
                        "idempotency_key": f"make:{digest}:{v}", kind: d}
                row = cli(kind, "create", data=body)
                if row["draft_version"] != v + 1 or not row.get("id"):
                    raise ValueError("Unexpected edit receipt")
                v += 1
                pending = True
                print(f"Created {key}, draft {v}", flush=True)
            ids[key] = row["id"]
    if action == "seed-import" or not pending:
        return show({"draft_version": v, "release_version": release, "pending_seed": pending})
    if any(not r["published_revision"] for r in rows.values()):
        raise ValueError("Unrelated edits in catalog; publication stopped")
    if versions(cli("catalog", "validate")) != (v, release):
        raise ValueError("Catalog changed during validation")
    if caps:
        preview = cli("capability", "preview", "--locale", locale, "--expected-draft-version", str(v))
        if preview["draft_version"] != v or not preview["body"].strip():
            raise ValueError("Invalid preview")
        show(preview)
    receipt = cli("catalog", "publish", "--expected-release", str(release),
                  "--expected-draft-version", str(v), "--idempotency-key", f"publish:{digest}:{release}:{v}")
    if versions(receipt) != (v, release + 1) or versions(cli("catalog", "status")) != versions(receipt):
        raise ValueError("Check published version with make seed-status")
    show(receipt)


if __name__ == "__main__":
    try:
        with tempfile.TemporaryDirectory() as tmp:
            binary = str(Path(tmp) / "help")
            if sys.argv[1] not in ("seed-status", "capabilities-preview") or os.getenv("HELP_API_ORIGIN"):
                subprocess.run(["go", "build", "-o", binary, "./cmd/ms-go-help-cli"], check=True)
            run(sys.argv[1])
    except (KeyboardInterrupt, EOFError):
        sys.exit("Вход или выполнение отменены")
    except subprocess.CalledProcessError:
        sys.exit("Help CLI failed; no automatic retries or grants")
    except (ValueError, KeyError, OSError) as exc:
        sys.exit(str(exc))
