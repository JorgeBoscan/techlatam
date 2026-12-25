#!/usr/bin/env bash
# check-api-routes_test.sh -- check-api-routes.py fails on every route shape that could take a public path.
# Each case adds one route resource to a scratch copy of infra/envs and infra/modules (the tree is never touched).
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRATCH="$(mktemp -d)"
trap 'rm -rf "$SCRATCH"' EXIT
fail=0

run_case() { # expected-result key [file under the scratch infra root; default modules/api/zz.tf]
  local want="$1" key="$2" file="${3:-modules/api/zz.tf}" rc=0
  rm -rf "$SCRATCH/infra" && mkdir "$SCRATCH/infra"
  tar -C "$HERE/.." --exclude=.terraform -cf - envs modules | tar -C "$SCRATCH/infra" -xf -
  if [[ -z "$key" ]]; then
    :
  elif [[ "$file" == *.json ]]; then
    printf '{"resource":{"aws_apigatewayv2_route":{"x":{"route_key":"%s"}}}}\n' "$key" >"$SCRATCH/infra/$file"
  else
    printf 'resource "aws_apigatewayv2_route" "zz" {\n  route_key = "%s"\n}\n' "$key" >"$SCRATCH/infra/$file"
  fi
  python3 -I "$HERE/check-api-routes.py" "$SCRATCH/infra" >/dev/null 2>&1 || rc=$?
  if [[ "$want" == fail && "$rc" -eq 0 ]] || [[ "$want" == pass && "$rc" -ne 0 ]]; then
    echo "check-api-routes_test: '$key' in ${file} should $want but exited $rc" >&2
    fail=1
  fi
}

run_case pass ""
for key in 'ANY /v1/public/{proxy+}' 'ANY /v1/public/{name}' 'ANY /{proxy+}' 'GET /healthz2'; do run_case pass "$key"; done
for key in 'GET /v1/public/coverage' 'GET /v1/public/countries' 'HEAD /v1/public/countries' \
  'POST /v1/public/{proxy+}' 'GET /{proxy+}' '$default' 'ANY /v1/public/countries' 'ANY /v1/public/coverage' \
  'GET /v1/{rest+}' 'GET /v1/public/{name}' 'GET  /v1/public/countries' 'get /v1/public/countries' \
  'GET /v1/public/countries ' 'GET /v1/{a}/countries'; do run_case fail "$key"; done
# Routes anywhere under infra/ attach to the same API, in .tf.json too.
run_case fail 'GET /v1/public/countries' modules/api/zz.tf.json
run_case fail 'GET /v1/public/coverage' modules/api/zz.tf.json
run_case fail 'GET /v1/{rest+}' modules/api/zz.tf.json
run_case fail 'GET /v1/public/countries' envs/dev/zz.tf
run_case fail 'GET /v1/public/countries' envs/dev/zz.tf.json
run_case fail 'ANY /v1/public/countries' modules/site/zz.tf
run_case pass 'ANY /v1/public/{name}' modules/api/zz.tf.json
run_case pass 'GET /elsewhere' envs/prod/zz.tf
printf '{ not json' >"$SCRATCH/bad.json" # an unreadable .tf.json is a problem, not a skip
rm -rf "$SCRATCH/infra" && mkdir "$SCRATCH/infra" && tar -C "$HERE/.." --exclude=.terraform -cf - envs modules | tar -C "$SCRATCH/infra" -xf -
cp "$SCRATCH/bad.json" "$SCRATCH/infra/modules/api/zz.tf.json"
if python3 -I "$HERE/check-api-routes.py" "$SCRATCH/infra" >/dev/null 2>&1; then
  echo "check-api-routes_test: a malformed .tf.json should fail" >&2
  fail=1
fi
# A .tf.json whose top level is not an object is reported as unreadable, not as a traceback.
for top in '[]' '"s"' '1' 'null'; do
  rm -rf "$SCRATCH/infra" && mkdir "$SCRATCH/infra" && tar -C "$HERE/.." --exclude=.terraform -cf - envs modules | tar -C "$SCRATCH/infra" -xf -
  printf '%s\n' "$top" >"$SCRATCH/infra/modules/api/zz.tf.json"
  rc=0
  out="$(python3 -I "$HERE/check-api-routes.py" "$SCRATCH/infra" 2>&1)" || rc=$?
  if [[ "$rc" -eq 0 || "$out" != *"not readable as JSON"* || "$out" == *Traceback* ]]; then
    echo "check-api-routes_test: top level $top should fail as 'not readable as JSON' without a traceback (exit $rc)" >&2
    fail=1
  fi
done
exit "$fail"
