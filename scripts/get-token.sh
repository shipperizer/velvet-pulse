#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:18080}"
EMAIL="${EMAIL:-foo@bar.com}"
PASSWORD="${PASSWORD:-foobar}"

python3 - "${BASE_URL}" "${EMAIL}" "${PASSWORD}" <<'EOF'
import http.cookiejar, urllib.request, urllib.parse, re, json, sys

base_url, email, password = sys.argv[1], sys.argv[2], sys.argv[3]
cj = http.cookiejar.CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj))

resp = opener.open(f"{base_url}/auth/login")
html = resp.read().decode()
login_url = resp.geturl()

csrf = re.search(r'name="_csrf"\s+value="([^"]+)"', html).group(1)
challenge = re.search(r'name="challenge"\s+value="([^"]+)"', html).group(1)

resp = opener.open(
    login_url,
    data=urllib.parse.urlencode({
        "_csrf": csrf,
        "challenge": challenge,
        "email": email,
        "password": password,
        "submit": "Log in",
    }).encode(),
)
html = resp.read().decode()
consent_url = resp.geturl()

if "/consent" in consent_url:
    csrf2 = re.search(r'name="_csrf"\s+value="([^"]+)"', html).group(1)
    challenge2 = re.search(r'name="challenge"\s+value="([^"]+)"', html).group(1)
    scopes = re.findall(r'name="grant_scope"\s+value="([^"]+)"', html)
    pairs = [("_csrf", csrf2), ("challenge", challenge2), ("submit", "Allow access")]
    pairs.extend(("grant_scope", s) for s in scopes)
    resp = opener.open(consent_url, data=urllib.parse.urlencode(pairs).encode())
    html = resp.read().decode()

print(json.loads(html)["access_token"])
EOF
