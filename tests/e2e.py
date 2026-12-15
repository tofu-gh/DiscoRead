"""Run discoread.koplugin under LuaJIT against the real helper and a fake Discord."""
import json, os, re, socket, subprocess, sys, tempfile, time, urllib.request, urllib.error
from lupa.luajit21 import LuaRuntime

root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
binary = sys.argv[1]
tmp = tempfile.mkdtemp()
activity_log = os.path.join(tmp, "activities.jsonl")
import atexit
procs = []
atexit.register(lambda: [p.kill() for p in procs])
discord = subprocess.Popen([sys.executable, os.path.join(root, "tests/fake_discord.py"), os.path.join(tmp, "discord-ipc-0"), activity_log])
procs.append(discord)
time.sleep(0.3)
env = {**os.environ, "TMPDIR": tmp, "XDG_RUNTIME_DIR": "", "XDG_CONFIG_HOME": os.path.join(tmp, "cfg"), "HOME": tmp}
helper_log = os.path.join(tmp, "helper.log")
helper = subprocess.Popen([binary, "-client-id", "123", "-port", "17732", "-allow-local-pairing"], env=env, stdout=open(helper_log, "w"), stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL)
procs.append(helper)
code = None
for _ in range(100):
    found = re.findall(r"Pairing code: (\d{4})", open(helper_log).read())
    if found: code = found[-1]; break
    time.sleep(0.05)

def activities():
    try: return [json.loads(l) for l in open(activity_log)]
    except FileNotFoundError: return []

def wait_for(n):
    for _ in range(100):
        if len(activities()) >= n: return activities()[n - 1]
        time.sleep(0.05)
    raise AssertionError(f"expected {n} activities, got {activities()}")

# Python implementations of the KOReader/LuaSocket pieces the plugin uses.
def http_request(url, method, headers, body):
    req = urllib.request.Request(url, data=body.encode() if body else None, method=method, headers=dict(headers.items()) if headers else {})
    try:
        with urllib.request.urlopen(req, timeout=3) as r: return r.status, r.read().decode()
    except urllib.error.HTTPError as e: return e.code, e.read().decode()
    except OSError as e: return None, str(e)

class UDP:
    def __init__(self):
        self.s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); self.s.settimeout(0.25)
    def sendto(self, data, ip, port):  # the sandbox has no broadcast: aim at localhost
        self.s.sendto(data.encode(), ("127.0.0.1", port))
    def receivefrom(self):
        try:
            data, (ip, _) = self.s.recvfrom(128); return data.decode(), ip
        except socket.timeout: return None, None
    def close(self): self.s.close()

lua = LuaRuntime(unpack_returned_tuples=True)
g = lua.globals()
g.py_http = http_request
g.py_udp = lambda: UDP()
def to_py(x):
    if hasattr(x, "items"):
        keys = list(x.keys())
        if keys and all(isinstance(k, int) for k in keys):
            return [to_py(x[i]) for i in range(1, len(keys) + 1)]
        return {str(k): to_py(v) for k, v in x.items()}  # empty table -> {} like KOReader
    return x
g.py_json_decode = lambda s: lua.table_from(json.loads(s), recursive=True)
g.py_json_encode = lambda t: json.dumps(to_py(t))
g.PAIR_CODE = code
g.plugin_path = os.path.join(root, "discoread.koplugin/main.lua")
lua.execute(open(os.path.join(root, "tests/koreader_stubs.lua")).read())

run = lua.eval("run_step")
run("connect")
assert lua.eval("notes[#notes]").startswith("Connected to"), lua.eval("notes[#notes]")
settings = lua.eval("saved.discoread")
assert settings.server == "http://127.0.0.1:17732" and settings.token, dict(settings)
assert settings.remote is None, "skipping the away-from-home question saves nothing"
assert "Away from home (optional)" in list(lua.eval("titles").values())

run("open")
a = wait_for(1)
assert a["details"] == "Xenos" and a["state"] == "by Dan Abnett • 3.1%", a
assert a["assets"]["large_text"] == "Xenos"

run("turn")      # page turns are coalesced and sent after the quiet period
a = wait_for(2)
assert a["state"] == "by Dan Abnett • 4.0%", a

run("hide")
a = wait_for(3)
assert a["details"] == "Reading a book" and a["state"] == "4.0%" and "Abnett" not in json.dumps(a), a

run("away")
assert lua.eval("saved.discoread.remote") == "https://example.ts.net", lua.eval("saved.discoread.remote")
a = wait_for(4)
assert a["state"] == "4.1%", a
assert lua.eval("saved.discoread.active") == "https://example.ts.net"
calls = lua.eval("https_calls")
run("remote_first")
assert wait_for(5)["state"] == "4.3%"
assert lua.eval("https_calls") == calls + 1, "the working away address should be tried first"

run("close")
assert wait_for(6) is None

# Connecting by typing the IP, and giving an away-from-home address on the way.
code = None
for _ in range(50):
    found = re.findall(r"Pairing code: (\d{4})", open(helper_log).read())
    if found: code = found[-1]; break
    time.sleep(0.1)
g.PAIR_CODE = code
run("connect_ip")
assert lua.eval("notes[#notes]").startswith("Connected to"), lua.eval("notes[#notes]")
assert lua.eval("saved.discoread.remote") == "https://example.ts.net"

# A device the helper has forgotten is told to reconnect, and stops sending.
subprocess.run([binary, "-forget-devices"], env=env, capture_output=True)
helper.terminate(); helper.wait()
helper = subprocess.Popen([binary, "-port", "17732", "-allow-local-pairing"], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
procs.append(helper)
time.sleep(0.5)
run("open")
assert "no longer recognises" in lua.eval("notes[#notes]")
assert lua.eval("saved.discoread.token") is None
run("wrongcode")
assert "not right" in lua.eval("notes[#notes]")

# Pairing through Funnel arrives from localhost and must be refused.
helper.terminate(); helper.wait()
helper = subprocess.Popen([binary, "-port", "17732"], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
procs.append(helper)
time.sleep(0.5)
run("connect")
assert "connect for the first time on the same Wi‑Fi" in lua.eval("notes[#notes]"), lua.eval("notes[#notes]")

helper.terminate(); discord.terminate()
print("end-to-end passed: discovery, pairing, status, page turns, hidden title, typed IP with away address, skipped away question, Funnel pairing refused, away-from-home fallback over HTTPS, clear, unpair, wrong code")
