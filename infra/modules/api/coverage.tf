# --- ANY /v1/public/coverage -> api --------------------------------------
# The public coverage figures (api/openapi.yaml, ARCHITECTURE §12.2; v1-67). Built like countries.tf: a route of its own
# on the same Lambda integration, so the stage can throttle this one path separately (main.tf, route_settings), and ANY
# so no method falls through to the 10/20 proxy route. The api permission in main.tf covers /v1/*.

resource "aws_apigatewayv2_route" "public_coverage" {
  # checkov:skip=CKV_AWS_309:The coverage figures are public by contract (api/openapi.yaml gives GET /v1/public/coverage empty security: aggregates only, PRD F9 and F19, ARCHITECTURE §16). Review by 2027-06-30.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "ANY /v1/public/coverage"
  target    = "integrations/${aws_apigatewayv2_integration.api.id}"
}
