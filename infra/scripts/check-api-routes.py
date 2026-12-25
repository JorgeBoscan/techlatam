#!/usr/bin/env python3
"""check-api-routes.py -- the public countries and coverage paths have one route each.

`terraform test` cannot list every `aws_apigatewayv2_route` resource, so this reads every *.tf and *.tf.json
file under infra/ (not `.terraform/` or `scripts/testdata/`: module.api exports the API's id, so a route in an
environment root or another module attaches to the same API) and derives the route set from them. API Gateway picks the most specific route: an exact path
beats a greedy `{proxy+}` one, and a method beats ANY on the same path. So a route other than the dedicated
`ANY /v1/public/countries` and `ANY /v1/public/coverage` fails here when it matches one of those paths, segment
by segment (`{x}` is one segment, any `{x+}` or `$default` the rest), and either names the exact path or has a
method other than ANY. An `ANY` route with a variable segment (`ANY /v1/{proxy+}`, the one catch-all) loses to
the exact route, so it is allowed. A route key that is not a plain `METHOD /path` string literal (or
`$default`), or a route resource with `for_each` or `count`, fails too, because its key cannot be read. The
dedicated routes must be declared exactly once across the whole set.

Usage: check-api-routes.py [infra root]   (default: the infra/ directory above this script)
"""
import json
import pathlib
import re
import sys

DEDICATED = ["ANY /v1/public/countries", "ANY /v1/public/coverage"]
RESOURCE = re.compile(r'^resource\s+"aws_apigatewayv2_route"\s+"([^"]+)"\s*\{', re.M)
KEY = re.compile(r'^\s*route_key\s*=\s*"([^"$]*)"\s*$', re.M)
META = re.compile(r"^\s*(for_each|count)\s*=", re.M)


def blocks(text):
    """Yield (name, body) for each route resource; the body ends at the first line that is just `}`."""
    for m in RESOURCE.finditer(text):
        end = re.compile(r"^\}", re.M).search(text, m.end())
        yield m.group(1), text[m.end() : end.start() if end else len(text)]


KEY_FORMAT = re.compile(r"^(?:[A-Z]+ /\S*|\$default)$")
GREEDY = re.compile(r"^\{[^}]+\+\}$")
VARIABLE = re.compile(r"^\{[^}]+\}$")


def matches(path, target):
    """None when the route path cannot take the target path, else "exact" or "variable"."""
    if path == "$default":
        return "variable"
    want, got, kind = target.split("/"), path.split("/"), "exact"
    for i, seg in enumerate(got):
        if GREEDY.match(seg):  # the rest of the path, at least one segment
            return "variable" if i < len(want) else None
        if i >= len(want) or not (seg == want[i] or VARIABLE.match(seg)):
            return None
        kind = "variable" if seg != want[i] else kind
    return kind if len(got) == len(want) else None


def as_list(x):
    return x if isinstance(x, list) else [x]


def json_routes(text):
    """Yield (name, route_key or None) for each aws_apigatewayv2_route in a *.tf.json document."""
    doc = json.loads(text)
    if not isinstance(doc, dict):
        raise ValueError("top level is not an object")
    for res in as_list(doc.get("resource", {})):
        for named in as_list(res.get("aws_apigatewayv2_route", {}) if isinstance(res, dict) else {}):
            for name, body in named.items():
                body = body[0] if isinstance(body, list) and len(body) == 1 else body
                meta = isinstance(body, dict) and ("for_each" in body or "count" in body)
                key = body.get("route_key") if isinstance(body, dict) else None
                ok = isinstance(key, str) and "${" not in key and not meta
                yield name, key if ok else None


def tf_routes(text):
    for name, body in blocks(text):
        km = KEY.search(body)
        yield name, (None if META.search(body) or not km else km.group(1))


def infra_files(root):
    """Every *.tf and *.tf.json under the infra root, except .terraform caches and the scripts' own fixtures."""
    for f in sorted(p for pat in ("*.tf", "*.tf.json") for p in root.rglob(pat)):
        rel = f.relative_to(root).parts
        if ".terraform" not in rel and rel[:2] != ("scripts", "testdata"):
            yield f


def main(argv):
    root = pathlib.Path(argv[1]) if len(argv) > 1 else pathlib.Path(__file__).resolve().parent.parent
    keys, problems = [], []
    for f in infra_files(root):
        where = str(f.relative_to(root))
        try:
            found = list((json_routes if f.name.endswith(".json") else tf_routes)(f.read_text()))
        except ValueError as e:
            problems.append(f"{where}: not readable as JSON ({e})")
            continue
        for name, key in found:
            if key is None or not KEY_FORMAT.match(key):
                problems.append(f"{where}: route {name} has for_each/count or a route_key that is not METHOD /path")
            else:
                keys.append((f"{where}: {name}", key))
    for target in DEDICATED:
        tpath = target.split(" ", 1)[1]
        if [k for _, k in keys].count(target) != 1:
            problems.append(f"{target!r} must be declared exactly once")
        for where, key in keys:
            method, path = key.split(" ", 1) if " " in key else ("", key)
            kind = matches(path, tpath)
            if key != target and kind and (kind == "exact" or method != "ANY"):
                problems.append(f"{where} ({key}) would take {tpath} from {target}")
    for p in problems:
        print("check-api-routes:", p, file=sys.stderr)
    print(f"api routes scanned: {len(keys)}")
    return 1 if problems else 0


sys.exit(main(sys.argv))
