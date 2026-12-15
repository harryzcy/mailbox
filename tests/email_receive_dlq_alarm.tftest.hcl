mock_provider "aws" {
  mock_resource "aws_signer_signing_job" {
    defaults = {
      signed_object = [
        {
          s3 = [
            {
              bucket = "mock-artifacts-bucket"
              key    = "signed/mock.zip"
            }
          ]
        }
      ]
    }
  }
}

variables {
  aws_s3_bucket_override           = "test-email-bucket"
  aws_s3_artifacts_bucket_override = "test-artifacts-bucket"
}

run "no_alarm_when_topic_unset" {
  command = plan

  assert {
    condition     = length(aws_cloudwatch_metric_alarm.email_receive_dlq) == 0
    error_message = "Expected no DLQ alarm when email_receive_dlq_sns_topic_arn is unset"
  }
}

run "creates_alarm_when_topic_set" {
  command = plan

  variables {
    email_receive_dlq_sns_topic_arn = "arn:aws:sns:us-west-2:123456789012:mailbox-alerts"
  }

  assert {
    condition     = length(aws_cloudwatch_metric_alarm.email_receive_dlq) == 1
    error_message = "Expected one DLQ alarm when email_receive_dlq_sns_topic_arn is set"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].alarm_name == "${aws_sqs_queue.email_receive_dlq.name}-messages"
    error_message = "Alarm name must include the DLQ queue name"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].namespace == "AWS/SQS"
    error_message = "Alarm namespace must be AWS/SQS"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].metric_name == "ApproximateNumberOfMessagesVisible"
    error_message = "Alarm metric must be ApproximateNumberOfMessagesVisible"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].statistic == "Maximum"
    error_message = "Alarm statistic must be Maximum"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].period == 60
    error_message = "Alarm period must be 60 seconds"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].evaluation_periods == 1
    error_message = "Alarm evaluation_periods must be 1"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].comparison_operator == "GreaterThanOrEqualToThreshold"
    error_message = "Alarm comparison_operator must be GreaterThanOrEqualToThreshold"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].threshold == 1
    error_message = "Alarm threshold must be 1"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].treat_missing_data == "notBreaching"
    error_message = "Alarm treat_missing_data must be notBreaching"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].dimensions["QueueName"] == aws_sqs_queue.email_receive_dlq.name
    error_message = "Alarm QueueName dimension must match the DLQ queue name"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].alarm_actions == toset(["arn:aws:sns:us-west-2:123456789012:mailbox-alerts"])
    error_message = "Alarm actions must contain only the supplied SNS topic ARN"
  }

  assert {
    condition     = aws_cloudwatch_metric_alarm.email_receive_dlq[0].ok_actions == null
    error_message = "Alarm must only notify on ALARM transitions, not OK transitions"
  }

  assert {
    condition     = strcontains(aws_cloudwatch_metric_alarm.email_receive_dlq[0].alarm_description, "doc/troubleshooting.md")
    error_message = "Alarm description must point to doc/troubleshooting.md"
  }
}
