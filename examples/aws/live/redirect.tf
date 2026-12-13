# At every shift start, call a REST API with the number calls should go to now.
#
# Added next to ../on-call/main.tf, whose shift starts it reuses. A second schedule per shift start sends an event to an
# event bus of its own; a rule hands it to an API destination, EventBridge's built-in HTTP call, so there is still no code
# to run. The numbers come from contacts.json, keyed by state id like capacity.json: the schedule only names people.

variable "contacts_file" {
  description = "The phone number of each state, next to this file."
  type        = string
  default     = "contacts.json"
}

variable "redirect_api_key" {
  description = "The key the REST API expects in its x-api-key header."
  type        = string
  sensitive   = true
}

locals {
  contacts = jsondecode(file("${path.module}/${var.contacts_file}"))
}

resource "aws_cloudwatch_event_bus" "on_call" {
  name = var.schedule_group

  lifecycle {
    precondition {
      condition     = alltrue([for point in local.points : contains(keys(local.contacts), point.id)])
      error_message = "contacts.json needs a number for every person in the schedule."
    }
  }
}

resource "aws_cloudwatch_event_connection" "redirect" {
  name               = "${var.schedule_group}-redirect"
  authorization_type = "API_KEY"

  auth_parameters {
    api_key {
      key   = "x-api-key"
      value = var.redirect_api_key
    }
  }
}

resource "aws_cloudwatch_event_api_destination" "redirect" {
  name                             = "${var.schedule_group}-redirect"
  connection_arn                   = aws_cloudwatch_event_connection.redirect.arn
  invocation_endpoint              = local.redirect_endpoint
  http_method                      = "PUT"
  invocation_rate_limit_per_second = 1
}

resource "aws_cloudwatch_event_rule" "redirect" {
  name           = "${var.schedule_group}-redirect"
  event_bus_name = aws_cloudwatch_event_bus.on_call.name

  event_pattern = jsonencode({
    source        = ["canned-schedules.on-call"]
    "detail-type" = ["On-call shift started"]
  })
}

resource "aws_iam_role" "redirect" {
  name = "${var.schedule_group}-redirect"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "events.amazonaws.com" }
    }]
  })
}

resource "aws_iam_role_policy" "redirect" {
  name = "call-the-redirect-api"
  role = aws_iam_role.redirect.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = "events:InvokeApiDestination"
      Resource = aws_cloudwatch_event_api_destination.redirect.arn
    }]
  })
}

resource "aws_cloudwatch_event_target" "redirect" {
  rule           = aws_cloudwatch_event_rule.redirect.name
  event_bus_name = aws_cloudwatch_event_bus.on_call.name
  arn            = aws_cloudwatch_event_api_destination.redirect.arn
  role_arn       = aws_iam_role.redirect.arn
  input_path     = "$.detail"
}

resource "aws_iam_role_policy" "scheduler_events" {
  name = "send-shift-starts"
  role = aws_iam_role.scheduler.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = "events:PutEvents"
      Resource = aws_cloudwatch_event_bus.on_call.arn
    }]
  })
}

resource "aws_scheduler_schedule" "redirect" {
  for_each = {
    for position, point in local.points : "${replace(point.time, ":", "")}-${point.dow}-${point.id}-redirect" => position
  }

  name                         = each.key
  group_name                   = aws_scheduler_schedule_group.on_call.name
  schedule_expression          = "cron(${local.occurrences[each.value].cron.aws})"
  schedule_expression_timezone = "Etc/UTC"

  flexible_time_window {
    mode = "OFF"
  }

  target {
    arn      = aws_cloudwatch_event_bus.on_call.arn
    role_arn = aws_iam_role.scheduler.arn

    eventbridge_parameters {
      source      = "canned-schedules.on-call"
      detail_type = "On-call shift started"
    }

    input = jsonencode({
      on_call = local.points[each.value].id
      number  = local.contacts[local.points[each.value].id]
      dow     = local.points[each.value].dow
      time    = local.points[each.value].time
    })
  }
}
