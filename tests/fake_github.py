"""Fake GitHub for the plugin updater: releases, a contents listing, and raw files."""
import json, re, sys
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import urlparse, parse_qs

port, plugin_dir, mode_file = int(sys.argv[1]), sys.argv[2], sys.argv[3]
base = f"http://127.0.0.1:{port}"

def plugin_files():
    main = re.sub(r'local VERSION = "[^"]*"', 'local VERSION = "0.2.0"', open(f"{plugin_dir}/main.lua").read())
    if open(mode_file).read().strip() == "broken":
        main = "this is not ( valid lua"
    return {"main.lua": main, "_meta.lua": open(f"{plugin_dir}/_meta.lua").read()}

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, body, ctype="application/json"):
        data = body.encode()
        self.send_response(200); self.send_header("Content-Type", ctype); self.send_header("Content-Length", str(len(data))); self.end_headers(); self.wfile.write(data)
    def do_GET(self):
        u = urlparse(self.path)
        if u.path == "/repos/tofu-gh/DiscoRead/releases":
            self.send(json.dumps([{"tag_name": "v9.9.9", "draft": True}, {"tag_name": "v0.1.2", "prerelease": True}, {"tag_name": "v0.2.0", "prerelease": True}]))
        elif u.path == "/repos/tofu-gh/DiscoRead/contents/discoread.koplugin" and parse_qs(u.query).get("ref") == ["v0.2.0"]:
            self.send(json.dumps([{"type": "file", "name": n, "download_url": f"https://raw.githubusercontent.com/tofu-gh/DiscoRead/v0.2.0/discoread.koplugin/{n}"} for n in plugin_files()]))
        elif u.path.startswith("/tofu-gh/DiscoRead/v0.2.0/discoread.koplugin/"):
            self.send(plugin_files()[u.path.rsplit("/", 1)[1]], "text/plain")
        else:
            self.send_response(404); self.end_headers()

HTTPServer(("127.0.0.1", port), H).serve_forever()
