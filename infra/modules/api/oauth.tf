# --- OAuth discovery documents (v0-23) -------------------------------------
# Three public GET routes at the root, outside /v1. Both custom domains map to
# this one stage, so a client reaches them on api.<domain> and on mcp.<domain>:
#   - the authorization-server document is served by the api function (the
#     issuer is the API URL; its endpoints live under /v1/oauth/*, which
#     ANY /v1/{proxy+} already routes);
#   - the protected-resource document is served by the mcp function. A client
#     tries /.well-known/oauth-protected-resource/mcp first (RFC 9728 path
#     insertion), then the root form, so both are routed.
# No authorizer and no route override, like the other routes: the documents
# are public by spec and the stage's default throttling applies.

resource "aws_apigatewayv2_route" "oauth_authorization_server" {
  # checkov:skip=CKV_AWS_309:OAuth discovery metadata is public by spec (RFC 8414). Review by 2027-05-30.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "GET /.well-known/oauth-authorization-server"
  target    = "integrations/${aws_apigatewayv2_integration.api.id}"
}

resource "aws_apigatewayv2_route" "oauth_protected_resource" {
  # checkov:skip=CKV_AWS_309:OAuth discovery metadata is public by spec (RFC 9728). Review by 2027-05-30.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "GET /.well-known/oauth-protected-resource"
  target    = "integrations/${aws_apigatewayv2_integration.mcp.id}"
}

resource "aws_apigatewayv2_route" "oauth_protected_resource_path" {
  # checkov:skip=CKV_AWS_309:OAuth discovery metadata is public by spec (RFC 9728). Review by 2027-05-30.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "GET /.well-known/oauth-protected-resource/{proxy+}"
  target    = "integrations/${aws_apigatewayv2_integration.mcp.id}"
}

# The permissions in main.tf cover /v1/* and /mcp only; one grant per route
# path, each on the function that serves it.

resource "aws_lambda_permission" "oauth_authorization_server" {
  statement_id  = "AllowAPIGatewayInvokeOAuthAuthorizationServer"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.this.execution_arn}/${aws_apigatewayv2_stage.this.name}/GET/.well-known/oauth-authorization-server"
}

resource "aws_lambda_permission" "oauth_protected_resource" {
  statement_id  = "AllowAPIGatewayInvokeOAuthProtectedResource"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.mcp.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.this.execution_arn}/${aws_apigatewayv2_stage.this.name}/GET/.well-known/oauth-protected-resource"
}

resource "aws_lambda_permission" "oauth_protected_resource_path" {
  statement_id  = "AllowAPIGatewayInvokeOAuthProtectedResourcePath"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.mcp.function_name
  principal     = "apigateway.amazonaws.com"
  # {proxy+} maps to a trailing wildcard in the execute-api ARN (see main.tf).
  source_arn = "${aws_apigatewayv2_api.this.execution_arn}/${aws_apigatewayv2_stage.this.name}/GET/.well-known/oauth-protected-resource/*"
}
