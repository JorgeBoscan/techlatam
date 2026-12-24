# --- ANY /v1/public/countries -> api -------------------------------------
# The public country figures (api/openapi.yaml, ARCHITECTURE §12.2). A route of its own, on the same Lambda
# integration as ANY /v1/{proxy+}: the more specific route wins, and it is what lets the stage throttle this one path
# separately (main.tf, route_settings). The method is ANY, not GET, so HEAD, POST and the rest (which the handler
# answers 405) get the same 1/5 throttle and none falls through to the 10/20 proxy route.
# The api permission in main.tf covers /v1/*, so no new permission is needed.

resource "aws_apigatewayv2_route" "public_countries" {
  # checkov:skip=CKV_AWS_309:The country figures are public by contract (api/openapi.yaml gives GET /v1/public/countries empty security: aggregates only, PRD F19, ARCHITECTURE §16). Review by 2027-06-30.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "ANY /v1/public/countries"
  target    = "integrations/${aws_apigatewayv2_integration.api.id}"
}
