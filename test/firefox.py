#!/usr/bin/env python3
"""Pokreće pravi Firefox sa profilom iz TestWriteFirefoxProfile i proverava da
li je učitao modul za karticu i sertifikate MUP-a. Upotreba: firefox.py FIREFOX PROFIL"""
import json, os, socket, subprocess, sys, time

firefox, profile = sys.argv[1:]
env = {**os.environ, "MOZ_REMOTE_ALLOW_SYSTEM_ACCESS": "1"}
proc = subprocess.Popen([firefox, "--headless", "-marionette", "-remote-allow-system-access", "-no-remote", "-profile", profile, "about:blank"], env=env)
try:
    for _ in range(60):
        try:
            sock = socket.create_connection(("127.0.0.1", 2828), 60)
            break
        except OSError:
            time.sleep(0.5)
    else:
        sys.exit("Firefox se nije pokrenuo")
    stream = sock.makefile("rb")

    def read():
        size = b""
        while (c := stream.read(1)) != b":":
            size += c
        return json.loads(stream.read(int(size)))

    def ask(number, name, params):
        data = json.dumps([0, number, name, params]).encode()
        sock.sendall(str(len(data)).encode() + b":" + data)
        _, _, error, result = read()
        if error:
            sys.exit(f"{name}: {error}")
        return result

    read()
    ask(1, "WebDriver:NewSession", {})
    ask(2, "Marionette:SetContext", {"value": "chrome"})
    result = ask(3, "WebDriver:ExecuteAsyncScript", {"args": [], "script": """
      const done = arguments[arguments.length - 1];
      (async () => { // noviji Firefox vraća Promise
      const modules = await Cc["@mozilla.org/security/pkcs11moduledb;1"].getService(Ci.nsIPKCS11ModuleDB).listModules();
      const certs = await Cc["@mozilla.org/security/x509certdb;1"].getService(Ci.nsIX509CertDB).getCerts();
      return {modules: Array.from(modules, m => m.name + " | " + m.libName + " | slotova: " + Array.from(m.listSlots()).length),
              certs: Array.from(certs, c => c.commonName).filter(n => /MUP/.test(n))};
      })().then(done, e => done({modules: [String(e)], certs: []}));"""})["value"]
    print(json.dumps(result, ensure_ascii=False, indent=1))
    if not any(m.startswith("srb-id-pkcs11 ") for m in result["modules"]) or len(result["certs"]) < 2:
        sys.exit("modul ili sertifikati nisu učitani")
finally:
    proc.terminate()
    proc.wait(20)
