"""Fake Discord desktop app: listens on discord-ipc-0 and logs activities as JSON lines."""
import json, os, socket, struct, sys, threading
path, log = sys.argv[1], sys.argv[2]
if os.path.exists(path): os.unlink(path)
srv = socket.socket(socket.AF_UNIX); srv.bind(path); srv.listen()
def recv(c):
    h = b""
    while len(h) < 8:
        part = c.recv(8 - len(h))
        if not part: raise EOFError
        h += part
    op, n = struct.unpack("<II", h); b = b""
    while len(b) < n: b += c.recv(n - len(b))
    return op, json.loads(b)
def send(c, op, obj):
    b = json.dumps(obj).encode(); c.sendall(struct.pack("<II", op, len(b)) + b)
def handle(c):
    try:
        op, m = recv(c); assert op == 0 and m["client_id"] == "123"
        send(c, 1, {"evt": "READY", "cmd": "DISPATCH"})
        while True:
            op, m = recv(c)
            with open(log, "a") as f: f.write(json.dumps(m["args"]["activity"]) + "\n")
            send(c, 1, {"cmd": "SET_ACTIVITY", "evt": None, "nonce": m["nonce"]})
    except EOFError: pass
while True:
    c, _ = srv.accept(); threading.Thread(target=handle, args=(c,), daemon=True).start()
