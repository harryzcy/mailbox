# Mailbox

[![Tests](https://github.com/harryzcy/mailbox/actions/workflows/test.yml/badge.svg)](https://github.com/harryzcy/mailbox/actions)
[![codecov](https://codecov.io/gh/harryzcy/mailbox/branch/main/graph/badge.svg)](https://codecov.io/gh/harryzcy/mailbox)
[![Go Report Card](https://goreportcard.com/badge/github.com/harryzcy/mailbox)](https://goreportcard.com/report/github.com/harryzcy/mailbox)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=flat)](http://makeapullrequest.com)
[![License: MIT](https://img.shields.io/github/license/harryzcy/mailbox)](https://opensource.org/licenses/MIT)

Versatile email infrastructure that operates on AWS.

## Clients

### Web

See [mailbox-browser](https://github.com/harryzcy/mailbox-browser)

| Dark mode |  Light mode |
|:---------:|:-----------:|
| ![Screenshot Dark Mode](https://github.com/harryzcy/mailbox-browser/assets/37034805/b77a6c40-c6c1-4dd8-98de-2add697b26f9) | ![Screenshot Light Mode](https://github.com/harryzcy/mailbox-browser/assets/37034805/ce9ab42c-923a-4b03-8ee4-bcdc9d4b72ed) |

### CLI

```bash
go install github.com/harryzcy/mailbox-cli
```

For details, refer to [mailbox-cli](https://github.com/harryzcy/mailbox-cli)

## Deploy

Deployment is managed with [OpenTofu](https://opentofu.org).

### Prerequisites

Two S3 buckets are created outside OpenTofu, because one must exist before
`tofu init` can run and the other holds mail that must outlive any stack:

- **A state bucket**, for OpenTofu state. Enable versioning so a bad write can
  be rolled back.
- **An email bucket**, where SES delivers raw messages.

A third bucket, for build artifacts, is created by OpenTofu, but you have to
name it through `aws_s3_artifacts_bucket_override`: bucket names are global, so
default reliably works. Lambda deployment packages are uploaded there to be
signed, and its contents are rebuildable from a release.

### Credentials

The provider sets only a region, so OpenTofu uses the standard AWS credential
chain: environment variables, a named profile, or IAM Identity Center.

Deploying needs write access to IAM, Lambda, API Gateway, CloudWatch Logs, SQS,
Signer, SES, the state and artifact buckets, and — unless
`aws_dynamodb_table_override` is set — DynamoDB. If
`email_receive_dlq_sns_topic_arn` is set, it also needs CloudWatch alarm
permissions (`cloudwatch:PutMetricAlarm`, `cloudwatch:DescribeAlarms`,
`cloudwatch:DeleteAlarms`, and `cloudwatch:ListTagsForResource`). Signing
packages needs `signer:StartSigningJob` and read and write on the artifacts bucket. Creating the artifacts bucket also needs `s3:CreateBucket` and the
`s3:Get*`/`s3:Put*` bucket-configuration actions behind versioning, encryption,
public access block, ownership controls, policy and lifecycle. One more is easy
to miss: `iam:PassRole` for the Lambda execution role, because the resulting
error names `CreateFunction` instead.

Attach those permissions to a role and assume it, rather than granting them to a
user directly:

```ini
# ~/.aws/config
[profile mailbox]
role_arn = arn:aws:iam::<account-id>:role/mailbox-deploy
source_profile = default
region = us-west-2
```

```shell
AWS_PROFILE=mailbox make apply
```

With IAM Identity Center, `aws sso login --profile mailbox` instead — no stored
key at all.

CI does not use any of this: it holds no AWS credentials and only checks
formatting and validates the configuration.

### Configure

The two bucket names are required. Everything else has a working default, and
the remaining variables are optional overrides that each turn a feature on. Set
them as `TF_VAR_` environment variables.

| Variable | Purpose |
| --- | --- |
| `aws_s3_bucket_override` | **Required.** Names the email bucket. There is no default: bucket names are global, so nothing generated from the project name reliably works. |
| `aws_s3_artifacts_bucket_override` | **Required.** Names the artifacts bucket OpenTofu creates for code signing. Global names again, so again no default. |
| `aws_region` | Region to deploy into. Defaults to `us-west-2`. |
| `project_name`, `environment` | Name resources. Default to `mailbox-v2` and `dev`. |
| `aws_dynamodb_table_override` | Use an existing table instead of creating one. |
| `aws_dynamodb_point_in_time_recovery` | Continuous backups on the managed table. Defaults to `true`; incurs [additional cost](https://aws.amazon.com/dynamodb/pricing/). |
| `ses_receipt_rule_set_name`, `ses_receipt_rule_name` | Manage an existing SES receipt rule. Both required to enable; otherwise SES is left alone. |
| `email_receive_dlq_sns_topic_arn` | Existing same-region SNS topic ARN to alert when failed email receives reach the DLQ. Leave empty to create no alarm. |

### Deploy

```shell
export TF_STATE_BUCKET=<your-state-bucket>
export TF_VAR_aws_s3_bucket_override=<your-email-bucket>
export TF_VAR_aws_s3_artifacts_bucket_override=<your-artifacts-bucket>
make init
make deploy
```

`make plan` previews what deploying the latest release would change, and
`make deploy` deploys it. Use `make apply` to deploy binaries built from your
working tree instead.

### Configure email receiving

SES applies **one active receipt rule set per region**, and it may already hold
rules unrelated to this project. OpenTofu therefore manages a single rule
inside an existing set rather than the set itself.

Create a rule set and a rule with two actions, in this order:

1. **Deliver to S3**, naming your email bucket.
2. **Invoke Lambda**, selecting `<project>-<env>-email_receive`.

Then activate the rule set. To let OpenTofu manage the rule's Lambda action
from then on, set `ses_receipt_rule_set_name` and `ses_receipt_rule_name` and
import it:

```shell
tofu import 'aws_ses_receipt_rule.receive[0]' <rule-set-name>:<rule-name>
```

### Alert on failed email receives

Failed receive events go to the `<project>-<env>-email_receive-dlq` SQS queue,
where they are kept for 14 days. To be alerted when messages reach the queue,
set `email_receive_dlq_sns_topic_arn` to the ARN of an existing SNS topic in the
same region as the stack. Leaving the variable unset creates no resources.

The deployment owns the SNS topic and its choice of recipient:

- Create the topic in `aws_region`.
- Ensure its access policy permits CloudWatch (`cloudwatch.amazonaws.com`) to
  publish (`sns:Publish`).
- Add and confirm at least one subscriber.

When set, OpenTofu creates a CloudWatch metric alarm on
`ApproximateNumberOfMessagesVisible` (`Maximum`, 60-second period, threshold
`>= 1`, missing data treated as `notBreaching`). CloudWatch sends the
notification on entry into `ALARM`, so additional failures while the queue
remains non-empty do not trigger repeated alerts; once the queue is drained (see
[doc/troubleshooting.md](doc/troubleshooting.md)) and the alarm returns to `OK`,
future failures will alert again.

Finally, deploy [mailbox-browser](https://github.com/harryzcy/mailbox-browser)
or use [mailbox-cli](https://github.com/harryzcy/mailbox-cli).

## Troubleshooting

See [doc/troubleshooting.md](doc/troubleshooting.md), e.g. to replay failed email
receives.

## API

See [doc/API.md](doc/api.md)

## Architecture

It runs on AWS services, including SES, Lambda, API Gateway, DynamoDB, and SQS.

![Architecture](./doc/architecture.svg)

## Contributing

### Development environment

- Go >= 1.27

Note that only the most recent minor versions of Go are officially supported.
