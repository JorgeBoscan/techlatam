# --- GET /healthz -> api --------------------------------------------------
# The one public route (api/openapi.yaml), served at the root, outside /v1.
# It uses the stage's default throttling. Both custom domains map to this one
# stage, so mcp.<domain>/healthz answers from the api function too (README.md).

resource "aws_apigatewayv2_route" "healthz" {
  # checkov:skip=CKV_AWS_309:The health check is public by contract (api/openapi.yaml gives /healthz empty security, ARCHITECTURE §16). Review by 2027-05-30.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "GET /healthz"
  target    = "integrations/${aws_apigatewayv2_integration.api.id}"
}

resource "aws_lambda_permission" "healthz" {
  statement_id  = "AllowAPIGatewayInvokeHealthz"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  # The api permission in main.tf covers /v1/* only.
  source_arn = "${aws_apigatewayv2_api.this.execution_arn}/${aws_apigatewayv2_stage.this.name}/GET/healthz"
}
