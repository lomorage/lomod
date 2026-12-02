
import argparse
import base64
import contextlib
import json
import pathlib
import socket
import sqlite3
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]

def main():
    parser = argparse.ArgumentParser(description="Replay real Lomorage client album batching against a fresh local lomod.")
    parser.add_argument("--server", type=pathlib.Path, required=True, help="Local lomod candidate executable")
    parser.add_argument("--client", type=pathlib.Path, required=True, help="Lomorage mobile source checkout with node_modules")
    parser.add_argument("--assets", type=int, default=20000, help="Synthetic assets per account")
    parser.add_argument("--clients", type=int, default=2, help="Concurrent independent accounts")
    args = parser.parse_args()
    if not 21 <= args.assets <= 50000 or not 1 <= args.clients <= 4:
        parser.error("Use 21–50000 assets and 1–4 concurrent accounts")
    base_url = f"http://127.0.0.1:{free_port()}"
    http_port = base_url.rsplit(":", 1)[1]
    dav_port = free_port()
    while dav_port == int(http_port):
        dav_port = free_port()

    def request(path, payload=None, auth=None):
        headers = {"Content-Type": "application/json"}
        if auth:
            headers["Authorization"] = auth
        body = None if payload is None else json.dumps(payload).encode()
        req = urllib.request.Request(base_url + path, data=body, headers=headers)
        with urllib.request.urlopen(req, timeout=4) as result:
            return result.read()

    with tempfile.TemporaryDirectory(prefix="lomorage-stress-") as tmp:
        root = pathlib.Path(tmp)
        base = root / "base"
        mount = root / "mount"
        mount.mkdir()
        with (root / "server.log").open("wb") as log:
            child = subprocess.Popen([
                str(args.server.resolve(strict=True)), "--base", str(base), "--mount-dir", str(mount),
                "--log-dir", str(root), "--port", http_port, "--port-webdev", str(dav_port),
                "--no-mdns",
            ], cwd=root, stdout=log, stderr=subprocess.STDOUT)
        try:
            for _ in range(80):
                if child.poll() is not None:
                    raise RuntimeError(f"Candidate exited on startup ({child.returncode})")
                try:
                    request("/status")
                    break
                except OSError:
                    time.sleep(0.25)
            else:
                raise RuntimeError("Candidate readiness timed out")

            admin = json.loads((base / "etc/admin.json").read_text())["admin-token"]
            accounts = []
            for i in range(args.clients):
                user = f"stress-{i}"
                password = "Synthetic-Test-Only"
                request("/user", {"Name": user, "Password": password}, "token=" + admin)
                basic = base64.b64encode(f"{user}:{password}:stress-{i}".encode()).decode()
                login = json.loads(request("/login", auth="Basic " + basic))
                hashes = [f"{i * args.assets + n + 1:040x}" for n in range(args.assets)]
                accounts.append({"token": login["Token"], "fixtures": hashes, "uid": login["Userid"]})

            dbpath = base / "var/assets.db"
            with contextlib.closing(sqlite3.connect(dbpath, timeout=20)) as db, db:
                for account in accounts:
                    uid = account.pop("uid")
                    device = db.execute("SELECT id FROM device WHERE user_id=? LIMIT 1", (uid,)).fetchone()[0]
                    db.executemany(
                        """INSERT INTO asset(user_id,year,month,day,ext_id,hash,device_id,create_time,
                               upload_time,size,aspect_ratio)
                           VALUES (?,2020,1,1,1,?,?,'2020-01-01 00:00:00+00:00',
                               '2020-01-01 00:00:00+00:00',1,1)""",
                        ((uid, value, device) for value in account["fixtures"]),
                    )
            result = subprocess.run(["node", str(pathlib.Path(__file__).with_name("replay-album.cjs")),
                            str(args.client.resolve(strict=True)), base_url], input=json.dumps(accounts),
                           text=True, check=False, timeout=300)
            if result.returncode:
                status = child.poll()
                if status is not None:
                    tail = (root / "server.log").read_bytes()[-4000:].decode(errors="replace")
                    print(tail)
                raise RuntimeError(f"Client replay failed ({result.returncode}); server exit: {status}")
        finally:
            if child.poll() is None:
                child.terminate()
                try:
                    child.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    child.kill()
                    child.wait(timeout=5)

if __name__ == "__main__":
    main()
