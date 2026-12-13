# The recording stand-in for the REST API: an API Gateway REST API that needs the API key and puts every call into an
# SQS queue, so the test can read back what arrived and when. No code runs. Replace it with your telephony provider's
# endpoint.

data "aws_caller_identity" "current" {}

locals {
  redirect_endpoint = "${aws_api_gateway_stage.recorder.invoke_url}/redirect"
}

resource "aws_sqs_queue" "recorder" {
  name                      = "${var.schedule_group}-recorder"
  message_retention_seconds = 3600
}

resource "aws_iam_role" "recorder" {
  name = "${var.schedule_group}-recorder"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "apigateway.amazonaws.com" }
    }]
  })
}

resource "aws_iam_role_policy" "recorder" {
  name = "record-calls"
  role = aws_iam_role.recorder.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = "sqs:SendMessage"
      Resource = aws_sqs_queue.recorder.arn
    }]
  })
}

resource "aws_api_gateway_rest_api" "recorder" {
  name = "${var.schedule_group}-recorder"

  endpoint_configuration {
    types = ["REGIONAL"]
  }
}

resource "aws_api_gateway_resource" "redirect" {
  rest_api_id = aws_api_gateway_rest_api.recorder.id
  parent_id   = aws_api_gateway_rest_api.recorder.root_resource_id
  path_part   = "redirect"
}

resource "aws_api_gateway_method" "redirect" {
  rest_api_id      = aws_api_gateway_rest_api.recorder.id
  resource_id      = aws_api_gateway_resource.redirect.id
  http_method      = "PUT"
  authorization    = "NONE"
  api_key_required = true
}

# The body goes into the queue unchanged; method, path and arrival time travel as message attributes.
resource "aws_api_gateway_integration" "redirect" {
  rest_api_id             = aws_api_gateway_rest_api.recorder.id
  resource_id             = aws_api_gateway_resource.redirect.id
  http_method             = aws_api_gateway_method.redirect.http_method
  type                    = "AWS"
  integration_http_method = "POST"
  uri                     = "arn:aws:apigateway:${var.region}:sqs:path/${data.aws_caller_identity.current.account_id}/${aws_sqs_queue.recorder.name}"
  credentials             = aws_iam_role.recorder.arn
  passthrough_behavior    = "NEVER"

  request_parameters = {
    "integration.request.header.Content-Type" = "'application/x-www-form-urlencoded'"
  }

  request_templates = {
    "application/json" = join("&", [
      "Action=SendMessage",
      "MessageBody=$util.urlEncode($input.body)",
      "MessageAttribute.1.Name=method",
      "MessageAttribute.1.Value.DataType=String",
      "MessageAttribute.1.Value.StringValue=$context.httpMethod",
      "MessageAttribute.2.Name=path",
      "MessageAttribute.2.Value.DataType=String",
      "MessageAttribute.2.Value.StringValue=$util.urlEncode($context.resourcePath)",
      "MessageAttribute.3.Name=received_ms",
      "MessageAttribute.3.Value.DataType=Number",
      "MessageAttribute.3.Value.StringValue=$context.requestTimeEpoch",
    ])
  }
}

resource "aws_api_gateway_method_response" "redirect" {
  rest_api_id = aws_api_gateway_rest_api.recorder.id
  resource_id = aws_api_gateway_resource.redirect.id
  http_method = aws_api_gateway_method.redirect.http_method
  status_code = "204"
}

resource "aws_api_gateway_integration_response" "redirect" {
  rest_api_id = aws_api_gateway_rest_api.recorder.id
  resource_id = aws_api_gateway_resource.redirect.id
  http_method = aws_api_gateway_method.redirect.http_method
  status_code = aws_api_gateway_method_response.redirect.status_code

  depends_on = [aws_api_gateway_integration.redirect]
}

resource "aws_api_gateway_deployment" "recorder" {
  rest_api_id = aws_api_gateway_rest_api.recorder.id

  triggers = {
    redeploy = sha256(jsonencode([
      aws_api_gateway_method.redirect.id,
      aws_api_gateway_integration.redirect.id,
      aws_api_gateway_integration.redirect.request_templates,
      aws_api_gateway_integration_response.redirect.id,
    ]))
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_api_gateway_stage" "recorder" {
  rest_api_id   = aws_api_gateway_rest_api.recorder.id
  deployment_id = aws_api_gateway_deployment.recorder.id
  stage_name    = "test"
}

resource "aws_api_gateway_api_key" "recorder" {
  name  = "${var.schedule_group}-recorder"
  value = var.redirect_api_key
}

resource "aws_api_gateway_usage_plan" "recorder" {
  name = "${var.schedule_group}-recorder"

  api_stages {
    api_id = aws_api_gateway_rest_api.recorder.id
    stage  = aws_api_gateway_stage.recorder.stage_name
  }
}

resource "aws_api_gateway_usage_plan_key" "recorder" {
  key_id        = aws_api_gateway_api_key.recorder.id
  key_type      = "API_KEY"
  usage_plan_id = aws_api_gateway_usage_plan.recorder.id
}
