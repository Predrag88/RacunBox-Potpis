#!/usr/bin/env python3
"""Da li Safari sa https strane sme da se poveže na ws://127.0.0.1 (ePorezi)."""
import json, socket, subprocess, threading, time, urllib.request

server = socket.create_server(("127.0.0.1", 17165))
hits = []
def accept():
    while True:
        c, _ = server.accept()
        hits.append(c.recv(100)[:14])
        c.close()
threading.Thread(target=accept, daemon=True).start()
driver = subprocess.Popen(["safaridriver", "-p", "4444"])
time.sleep(2)

def call(path, body, method="POST"):
    r = urllib.request.Request("http://127.0.0.1:4444" + path, json.dumps(body).encode(), {"Content-Type": "application/json"}, method=method)
    return json.load(urllib.request.urlopen(r, timeout=60))["value"]
try:
    s = "/session/" + call("/session", {"capabilities": {"alwaysMatch": {"browserName": "safari"}}})["sessionId"]
    call(s + "/url", {"url": "https://example.com/"})
    print("strana:", call(s + "/execute/sync", {"script": "return location.href", "args": []}))
    print("greška:", call(s + "/execute/sync", {"script": "try { new WebSocket('ws://127.0.0.1:17165'); return null } catch (e) { return String(e) }", "args": []}))
    time.sleep(3)
    print("veza stigla:", bool(hits), hits)
    call(s, {}, "DELETE")
finally:
    driver.terminate()
