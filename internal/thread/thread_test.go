package thread

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamodbTypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go/middleware"
	"github.com/harryzcy/mailbox/internal/email"
	"github.com/harryzcy/mailbox/internal/env"
	"github.com/harryzcy/mailbox/internal/platform"
	"github.com/harryzcy/mailbox/internal/util/format"
	"github.com/harryzcy/mailbox/internal/util/idutil"
	"github.com/harryzcy/mailbox/internal/util/mockutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetThread(t *testing.T) {
	env.TableName = "table-for-get-thread"
	tests := []struct {
		client      func(t *testing.T) platform.GetItemAPI
		messageID   string
		expected    *Thread
		expectedErr error
	}{
		{
			client: func(t *testing.T) platform.GetItemAPI {
				return mockutil.MockGetItemAPI(func(_ context.Context, params *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
					t.Helper()
					assert.NotNil(t, params.TableName)
					assert.Equal(t, env.TableName, *params.TableName)

					assert.Len(t, params.Key, 1)
					assert.IsType(t, params.Key["MessageID"], &dynamodbTypes.AttributeValueMemberS{})
					assert.Equal(t,
						params.Key["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value,
						"exampleMessageID",
					)

					return &dynamodb.GetItemOutput{
						Item: map[string]dynamodbTypes.AttributeValue{
							"MessageID":     params.Key["MessageID"],
							"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "thread#2023-02"},
							"Subject":       &dynamodbTypes.AttributeValueMemberS{Value: "subject"},
							"EmailIDs": &dynamodbTypes.AttributeValueMemberL{
								Value: []dynamodbTypes.AttributeValue{
									&dynamodbTypes.AttributeValueMemberS{Value: "id-1"},
									&dynamodbTypes.AttributeValueMemberS{Value: "id-2"},
								},
							},
							"TimeUpdated": &dynamodbTypes.AttributeValueMemberS{Value: "2022-03-12T01:01:01Z"},
						},
					}, nil
				})
			},
			messageID: "exampleMessageID",
			expected: &Thread{
				MessageID:   "exampleMessageID",
				Type:        "thread",
				Subject:     "subject",
				EmailIDs:    []string{"id-1", "id-2"},
				TimeUpdated: "2022-03-12T01:01:01Z",
			},
		},
		{
			client: func(t *testing.T) platform.GetItemAPI {
				t.Helper()
				return mockutil.MockGetItemAPI(func(_ context.Context, params *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
					return &dynamodb.GetItemOutput{
						Item: map[string]dynamodbTypes.AttributeValue{
							"MessageID":     params.Key["MessageID"],
							"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
						},
					}, nil
				})
			},
			messageID:   "exampleMessageID",
			expected:    nil,
			expectedErr: platform.ErrNotFound,
		},
		{
			client: func(t *testing.T) platform.GetItemAPI {
				t.Helper()
				return mockutil.MockGetItemAPI(func(_ context.Context, params *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
					return &dynamodb.GetItemOutput{
						Item: map[string]dynamodbTypes.AttributeValue{
							"MessageID":     params.Key["MessageID"],
							"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "invalid#2023-02"},
						},
					}, nil
				})
			},
			messageID:   "exampleMessageID",
			expected:    nil,
			expectedErr: format.ErrInvalidEmailType,
		},
		{
			client: func(t *testing.T) platform.GetItemAPI {
				t.Helper()
				return mockutil.MockGetItemAPI(func(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
					return &dynamodb.GetItemOutput{
						Item: nil,
					}, nil
				})
			},
			messageID:   "exampleMessageID",
			expected:    nil,
			expectedErr: platform.ErrNotFound,
		},
	}

	for i, test := range tests {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			ctx := context.TODO()
			result, err := GetThread(ctx, test.client(t), test.messageID)
			assert.Equal(t, test.expected, result)
			assert.Equal(t, test.expectedErr, err)
		})
	}
}

func TestGetThreadWithEmails(t *testing.T) {
	env.TableName = "table-for-get-thread-with-emails"
	tests := []struct {
		client      func(t *testing.T) platform.GetThreadWithEmailsAPI
		messageID   string
		expected    *Thread
		expectedErr error
	}{
		{
			client: func(t *testing.T) platform.GetThreadWithEmailsAPI {
				return mockutil.MockGetThreadWithEmailsAPI{
					MockGetItem: func(_ context.Context, params *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
						t.Helper()
						assert.NotNil(t, params.TableName)
						assert.Equal(t, env.TableName, *params.TableName)

						assert.Len(t, params.Key, 1)
						assert.IsType(t, params.Key["MessageID"], &dynamodbTypes.AttributeValueMemberS{})
						assert.Equal(t,
							params.Key["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value,
							"exampleMessageID",
						)

						return &dynamodb.GetItemOutput{
							Item: map[string]dynamodbTypes.AttributeValue{
								"MessageID":     params.Key["MessageID"],
								"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "thread#2023-02"},
								"Subject":       &dynamodbTypes.AttributeValueMemberS{Value: "subject"},
								"EmailIDs": &dynamodbTypes.AttributeValueMemberL{
									Value: []dynamodbTypes.AttributeValue{
										&dynamodbTypes.AttributeValueMemberS{Value: "id-1"},
										&dynamodbTypes.AttributeValueMemberS{Value: "id-2"},
									},
								},
								"TimeUpdated": &dynamodbTypes.AttributeValueMemberS{Value: "2023-02-18T01:01:01Z"},
							},
						}, nil
					},
					MockBatchGetItem: func(_ context.Context, params *dynamodb.BatchGetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.BatchGetItemOutput, error) {
						t.Helper()
						assert.NotNil(t, params.RequestItems)
						assert.Len(t, params.RequestItems, 1)
						assert.Len(t, params.RequestItems[env.TableName].Keys, 2)
						assert.Equal(t,
							params.RequestItems[env.TableName].Keys[0]["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value,
							"id-1",
						)
						assert.Equal(t,
							params.RequestItems[env.TableName].Keys[1]["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value,
							"id-2",
						)

						return &dynamodb.BatchGetItemOutput{
							Responses: map[string][]map[string]dynamodbTypes.AttributeValue{
								env.TableName: {
									{
										"MessageID":     &dynamodbTypes.AttributeValueMemberS{Value: "id-1"},
										"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
										"DateTime":      &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
										"Subject":       &dynamodbTypes.AttributeValueMemberS{Value: "subject"},
										"From":          &dynamodbTypes.AttributeValueMemberSS{Value: []string{"example@example.com"}},
										"To":            &dynamodbTypes.AttributeValueMemberSS{Value: []string{"example@example.com"}},
									},
									{
										"MessageID":     &dynamodbTypes.AttributeValueMemberS{Value: "id-2"},
										"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
										"DateTime":      &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
										"Subject":       &dynamodbTypes.AttributeValueMemberS{Value: "subject"},
										"From":          &dynamodbTypes.AttributeValueMemberSS{Value: []string{"example@example.com"}},
										"To":            &dynamodbTypes.AttributeValueMemberSS{Value: []string{"example@example.com"}},
									},
								},
							},
						}, nil
					},
				}
			},
			messageID: "exampleMessageID",
			expected: &Thread{
				MessageID:   "exampleMessageID",
				Type:        "thread",
				Subject:     "subject",
				EmailIDs:    []string{"id-1", "id-2"},
				TimeUpdated: "2023-02-18T01:01:01Z",
				Emails: []email.GetResult{
					{
						MessageID:    "id-1",
						Type:         "inbox",
						Subject:      "subject",
						From:         []string{"example@example.com"},
						To:           []string{"example@example.com"},
						TimeReceived: "2023-02-18T01:01:01Z",
						Unread:       aws.Bool(false),
					},
					{
						MessageID:    "id-2",
						Type:         "inbox",
						Subject:      "subject",
						From:         []string{"example@example.com"},
						To:           []string{"example@example.com"},
						TimeReceived: "2023-02-18T01:01:01Z",
						Unread:       aws.Bool(false),
					},
				},
			},
		},
		{
			client: func(t *testing.T) platform.GetThreadWithEmailsAPI {
				t.Helper()
				return mockutil.MockGetThreadWithEmailsAPI{
					MockGetItem: func(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
						return &dynamodb.GetItemOutput{}, nil
					},
				}
			},
			messageID:   "exampleMessageID",
			expected:    nil,
			expectedErr: platform.ErrNotFound,
		},
	}

	for i, test := range tests {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			ctx := context.TODO()
			result, err := GetThreadWithEmails(ctx, test.client(t), test.messageID)
			assert.Equal(t, test.expected, result)
			assert.Equal(t, test.expectedErr, err)
		})
	}
}

func emailItem(id string) map[string]dynamodbTypes.AttributeValue {
	return map[string]dynamodbTypes.AttributeValue{
		"MessageID":     &dynamodbTypes.AttributeValueMemberS{Value: id},
		"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
		"DateTime":      &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
	}
}

func TestGetThreadWithEmails_Batches(t *testing.T) {
	env.TableName = "table-for-get-thread-with-emails"
	ids := make([]string, 100)
	for i := range ids {
		ids[i] = "id-" + strconv.Itoa(i)
	}
	var requests [][]string
	client := mockutil.MockGetThreadWithEmailsAPI{
		MockGetItem: func(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
			return &dynamodb.GetItemOutput{Item: threadItem(false, "draft", ids...)}, nil
		},
		MockBatchGetItem: func(_ context.Context, params *dynamodb.BatchGetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.BatchGetItemOutput, error) {
			keys := params.RequestItems[env.TableName].Keys
			require.LessOrEqual(t, len(keys), 100)
			var requested []string
			var items []map[string]dynamodbTypes.AttributeValue
			resp := &dynamodb.BatchGetItemOutput{}
			for i, key := range keys {
				id := key["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value
				requested = append(requested, id)
				if len(requests) == 0 && id == ids[42] {
					resp.UnprocessedKeys = map[string]dynamodbTypes.KeysAndAttributes{env.TableName: {Keys: keys[i : i+1]}}
					continue
				}
				item := emailItem(id)
				if id == "draft" {
					item["TypeYearMonth"] = &dynamodbTypes.AttributeValueMemberS{Value: "draft#2023-02"}
				}
				items = append(items, item)
			}
			requests = append(requests, requested)
			slices.Reverse(items)
			resp.Responses = map[string][]map[string]dynamodbTypes.AttributeValue{env.TableName: items}
			return resp, nil
		},
	}

	result, err := GetThreadWithEmails(t.Context(), client, "exampleThreadID")
	require.NoError(t, err)
	assert.Equal(t, [][]string{ids, {ids[42]}, {"draft"}}, requests)
	require.Len(t, result.Emails, len(ids))
	for i, id := range ids {
		assert.Equal(t, id, result.Emails[i].MessageID)
	}
	require.NotNil(t, result.Draft)
	assert.Equal(t, "draft", result.Draft.MessageID)
}

func TestGetThreadWithEmails_UnprocessedKeys(t *testing.T) {
	calls := 0
	client := mockutil.MockGetThreadWithEmailsAPI{
		MockGetItem: func(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
			return &dynamodb.GetItemOutput{Item: threadItem(false, "", "id-1")}, nil
		},
		MockBatchGetItem: func(_ context.Context, params *dynamodb.BatchGetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.BatchGetItemOutput, error) {
			calls++
			require.LessOrEqual(t, calls, 4)
			return &dynamodb.BatchGetItemOutput{UnprocessedKeys: params.RequestItems}, nil
		},
	}

	result, err := GetThreadWithEmails(t.Context(), client, "exampleThreadID")
	assert.ErrorIs(t, err, platform.ErrTooManyRequests)
	assert.Nil(t, result)
	assert.Equal(t, 4, calls)
}

func TestGetThreadWithEmails_DuplicateEmailIDs(t *testing.T) {
	env.TableName = "table-for-get-thread-with-emails"
	client := mockutil.MockGetThreadWithEmailsAPI{
		MockGetItem: func(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
			return &dynamodb.GetItemOutput{Item: threadItem(false, "", "id-1", "id-2", "id-1")}, nil
		},
		MockBatchGetItem: func(_ context.Context, params *dynamodb.BatchGetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.BatchGetItemOutput, error) {
			keys := params.RequestItems[env.TableName].Keys
			if assert.Len(t, keys, 2) {
				assert.Equal(t, "id-1", keys[0]["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value)
				assert.Equal(t, "id-2", keys[1]["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value)
			}
			return &dynamodb.BatchGetItemOutput{
				Responses: map[string][]map[string]dynamodbTypes.AttributeValue{
					env.TableName: {emailItem("id-2"), emailItem("id-1")},
				},
			}, nil
		},
	}

	result, err := GetThreadWithEmails(context.TODO(), client, "exampleThreadID")
	if assert.NoError(t, err) {
		assert.Equal(t, []string{"id-1", "id-2"}, result.EmailIDs)
		if assert.Len(t, result.Emails, 2) {
			assert.Equal(t, "id-1", result.Emails[0].MessageID)
			assert.Equal(t, "id-2", result.Emails[1].MessageID)
		}
	}
}

type mockQueryAndGetItemAPI struct {
	items map[string]map[string]dynamodbTypes.AttributeValue // keyed by MessageID
}

func (m mockQueryAndGetItemAPI) GetItem(_ context.Context, params *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	messageID := params.Key["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value
	return &dynamodb.GetItemOutput{Item: m.items[messageID]}, nil
}

func (m mockQueryAndGetItemAPI) Query(_ context.Context, params *dynamodb.QueryInput, _ ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error) {
	originalMessageID := params.ExpressionAttributeValues[":originalMessageID"].(*dynamodbTypes.AttributeValueMemberS).Value
	output := &dynamodb.QueryOutput{}
	for _, item := range m.items {
		if v, ok := item["OriginalMessageID"].(*dynamodbTypes.AttributeValueMemberS); ok && v.Value == originalMessageID {
			output.Items = append(output.Items, item)
		}
	}
	return output, nil
}

func TestDetermineThread_References(t *testing.T) {
	item := emailItem("last")
	item["OriginalMessageID"] = &dynamodbTypes.AttributeValueMemberS{Value: "<last@example.com>"}
	client := mockQueryAndGetItemAPI{items: map[string]map[string]dynamodbTypes.AttributeValue{"last": item}}
	output, err := DetermineThread(t.Context(), client, &DetermineThreadInput{
		References: "<first@example.com>\t<last@example.com>  \t",
	})
	require.NoError(t, err)
	assert.Equal(t, "last", output.CreatingEmailID)

	output, err = DetermineThread(t.Context(), nil, &DetermineThreadInput{References: "  \t\r\n "})
	require.NoError(t, err)
	assert.Equal(t, &DetermineThreadOutput{}, output)
}

func TestDetermineThread(t *testing.T) {
	env.TableName = "table-for-determine-thread"
	env.Region = "us-west-2"
	tests := []struct {
		name      string
		items     map[string]map[string]dynamodbTypes.AttributeValue
		inReplyTo string
		expected  *DetermineThreadOutput
	}{
		{
			name: "reply to sent email",
			items: map[string]map[string]dynamodbTypes.AttributeValue{
				"sent-id": {
					"MessageID":     &dynamodbTypes.AttributeValueMemberS{Value: "sent-id"},
					"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "sent#2023-02"},
					"DateTime":      &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
					"Subject":       &dynamodbTypes.AttributeValueMemberS{Value: "sent subject"},
				},
			},
			inReplyTo: "<sent-id@us-west-2.amazonses.com>",
			expected: &DetermineThreadOutput{
				ShouldCreate:    true,
				CreatingEmailID: "sent-id",
				CreatingSubject: "sent subject",
				CreatingTime:    "2023-02-18T01:01:01Z",
			},
		},
		{
			name: "reply to received email from another SES sender",
			items: map[string]map[string]dynamodbTypes.AttributeValue{
				"received-id": {
					"MessageID":         &dynamodbTypes.AttributeValueMemberS{Value: "received-id"},
					"OriginalMessageID": &dynamodbTypes.AttributeValueMemberS{Value: "<other-id@us-west-2.amazonses.com>"},
					"TypeYearMonth":     &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
					"DateTime":          &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
					"Subject":           &dynamodbTypes.AttributeValueMemberS{Value: "received subject"},
				},
			},
			inReplyTo: "<other-id@us-west-2.amazonses.com>",
			expected: &DetermineThreadOutput{
				ShouldCreate:    true,
				CreatingEmailID: "received-id",
				CreatingSubject: "received subject",
				CreatingTime:    "2023-02-18T01:01:01Z",
			},
		},
		{
			// a sent reply doesn't move IsThreadLatest, so the thread's last email is used
			name: "reply to email still marked latest after a sent reply",
			items: map[string]map[string]dynamodbTypes.AttributeValue{
				"received-id": {
					"MessageID":         &dynamodbTypes.AttributeValueMemberS{Value: "received-id"},
					"OriginalMessageID": &dynamodbTypes.AttributeValueMemberS{Value: "<other-id@example.com>"},
					"TypeYearMonth":     &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
					"DateTime":          &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
					"ThreadID":          &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
					"IsThreadLatest":    &dynamodbTypes.AttributeValueMemberBOOL{Value: true},
				},
				"exampleThreadID": threadItem(false, "", "first-id", "received-id", "sent-id"),
			},
			inReplyTo: "<other-id@example.com>",
			expected: &DetermineThreadOutput{
				Exists:            true,
				PreviousMessageID: "sent-id",
				EmailCount:        3,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.TODO()
			output, err := DetermineThread(ctx, mockQueryAndGetItemAPI{items: test.items}, &DetermineThreadInput{
				InReplyTo:  test.inReplyTo,
				References: "<ignored@example.com>",
			})
			assert.NoError(t, err)
			assert.NotEmpty(t, output.ThreadID)
			test.expected.ThreadID = output.ThreadID // randomly generated
			assert.Equal(t, test.expected, output)
		})
	}
}

func TestGenerateThreadID(t *testing.T) {
	id := idutil.GenerateThreadID()
	assert.NotEmpty(t, id)
	assert.Len(t, id, 36-4) // minus the 4 dashes
	assert.NotContains(t, id, "-")
}

func TestStoreEmailWithExistingThread(t *testing.T) {
	env.TableName = "table-for-store-email-with-existing-thread"
	tests := []struct {
		client            func(t *testing.T) platform.TransactWriteItemsAPI
		threadID          string
		email             map[string]dynamodbTypes.AttributeValue
		timeReceived      string
		previousMessageID string
		emailCount        int
		expectedErr       error
	}{
		{
			client: func(t *testing.T) platform.TransactWriteItemsAPI {
				return mockutil.MockTransactWriteItemAPI(func(_ context.Context, params *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					t.Helper()

					for _, item := range params.TransactItems {
						if item.Put != nil {
							assert.Equal(t, env.TableName, *item.Put.TableName)
							assert.Equal(t, "attribute_not_exists(MessageID)", aws.ToString(item.Put.ConditionExpression))
							assert.Equal(t, map[string]dynamodbTypes.AttributeValue{
								"MessageID":      &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
								"IsThreadLatest": &dynamodbTypes.AttributeValueMemberBOOL{Value: true},
							}, item.Put.Item)
						}
						if item.Update != nil {
							assert.Equal(t, env.TableName, *item.Update.TableName)
							assert.IsType(t, item.Update.Key["MessageID"], &dynamodbTypes.AttributeValueMemberS{})

							if item.Update.Key["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value == "exampleThreadID" {
								assert.Equal(t, "SET #emails = list_append(#emails, :emails), #timeUpdated = :timeUpdated", *item.Update.UpdateExpression)
								assert.Equal(t, "size(#emails) = :emailCount", aws.ToString(item.Update.ConditionExpression))
								assert.Equal(t, map[string]string{
									"#emails":      "EmailIDs",
									"#timeUpdated": "TimeUpdated",
								}, item.Update.ExpressionAttributeNames)
								assert.Equal(t, map[string]dynamodbTypes.AttributeValue{
									":emails": &dynamodbTypes.AttributeValueMemberL{
										Value: []dynamodbTypes.AttributeValue{
											&dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
										},
									},
									":timeUpdated": &dynamodbTypes.AttributeValueMemberS{Value: "2023-02-18T01:01:01Z"},
									":emailCount":  &dynamodbTypes.AttributeValueMemberN{Value: "2"},
								}, item.Update.ExpressionAttributeValues)
							} else {
								assert.Equal(t, "examplePreviousMessageID", item.Update.Key["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value)
								assert.Equal(t, "REMOVE IsThreadLatest", *item.Update.UpdateExpression)
							}
						}
					}

					return &dynamodb.TransactWriteItemsOutput{
						ResultMetadata: middleware.Metadata{},
					}, nil
				})
			},
			threadID: "exampleThreadID",
			email: map[string]dynamodbTypes.AttributeValue{
				"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
			},
			timeReceived:      "2023-02-18T01:01:01Z",
			previousMessageID: "examplePreviousMessageID",
			emailCount:        2,
		},
		{
			// thread gained an email since it was read
			client: func(_ *testing.T) platform.TransactWriteItemsAPI {
				return mockutil.MockTransactWriteItemAPI(func(_ context.Context, _ *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					return nil, transactionCanceledError("None", "ConditionalCheckFailed", "None")
				})
			},
			threadID: "exampleThreadID",
			email: map[string]dynamodbTypes.AttributeValue{
				"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
			},
			timeReceived:      "2023-02-18T01:01:01Z",
			previousMessageID: "examplePreviousMessageID",
			emailCount:        2,
			expectedErr:       platform.ErrThreadConflict,
		},
		{
			// email already stored
			client: func(_ *testing.T) platform.TransactWriteItemsAPI {
				return mockutil.MockTransactWriteItemAPI(func(_ context.Context, _ *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					return nil, transactionCanceledError("ConditionalCheckFailed", "None", "None")
				})
			},
			threadID: "exampleThreadID",
			email: map[string]dynamodbTypes.AttributeValue{
				"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
			},
			timeReceived:      "2023-02-18T01:01:01Z",
			previousMessageID: "examplePreviousMessageID",
			expectedErr:       platform.ErrEmailExists,
		},
	}

	for i, test := range tests {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			ctx := context.TODO()
			err := StoreEmailWithExistingThread(ctx, test.client(t), &StoreEmailWithExistingThreadInput{
				ThreadID:          test.threadID,
				Email:             test.email,
				TimeReceived:      test.timeReceived,
				PreviousMessageID: test.previousMessageID,
				EmailCount:        test.emailCount,
			})
			assert.Equal(t, test.expectedErr, err)
		})
	}
}

func TestStoreEmailWithNewThread(t *testing.T) {
	env.TableName = "table-for-store-email-with-existing-thread"
	tests := []struct {
		client          func(t *testing.T) platform.TransactWriteItemsAPI
		threadID        string
		email           map[string]dynamodbTypes.AttributeValue
		CreatingEmailID string
		CreatingSubject string
		CreatingTime    string
		TimeReceived    string
		expectedErr     error
	}{
		{
			client: func(t *testing.T) platform.TransactWriteItemsAPI {
				return mockutil.MockTransactWriteItemAPI(func(_ context.Context, params *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					t.Helper()
					for _, item := range params.TransactItems {
						if item.Put != nil {
							assert.Equal(t, env.TableName, *item.Put.TableName)

							switch item.Put.Item["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value {
							case "exampleThreadID":
								assert.Equal(t, map[string]dynamodbTypes.AttributeValue{
									"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
									"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{
										Value: "thread#2023-02",
									},
									"EmailIDs": &dynamodbTypes.AttributeValueMemberL{
										Value: []dynamodbTypes.AttributeValue{
											&dynamodbTypes.AttributeValueMemberS{Value: "exampleCreatingEmailID"},
											&dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
										},
									},
									"TimeUpdated": &dynamodbTypes.AttributeValueMemberS{Value: "2023-02-19T01:01:01Z"},
									"Subject":     &dynamodbTypes.AttributeValueMemberS{Value: "exampleCreatingSubject"},
								}, item.Put.Item)
							case "exampleMessageID":
								assert.Equal(t, "attribute_not_exists(MessageID)", aws.ToString(item.Put.ConditionExpression))
								assert.Equal(t, map[string]dynamodbTypes.AttributeValue{
									"MessageID":      &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
									"IsThreadLatest": &dynamodbTypes.AttributeValueMemberBOOL{Value: true},
								}, item.Put.Item)
							default:
								assert.Fail(t, "unexpected item", item.Put.Item)
							}
						}
						if item.Update != nil {
							assert.Equal(t, env.TableName, *item.Update.TableName)
							assert.IsType(t, item.Update.Key["MessageID"], &dynamodbTypes.AttributeValueMemberS{})
							assert.Equal(t,
								item.Update.Key["MessageID"].(*dynamodbTypes.AttributeValueMemberS).Value,
								"exampleCreatingEmailID",
							)
							assert.Equal(t, "SET #threadID = :threadID", *item.Update.UpdateExpression)
							assert.Equal(t, "attribute_exists(MessageID) AND (attribute_not_exists(ThreadID) OR size(ThreadID) = :zero)",
								aws.ToString(item.Update.ConditionExpression))
							assert.Equal(t, map[string]string{
								"#threadID": "ThreadID",
							}, item.Update.ExpressionAttributeNames)
							assert.Equal(t, map[string]dynamodbTypes.AttributeValue{
								":threadID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
								":zero":     &dynamodbTypes.AttributeValueMemberN{Value: "0"},
							}, item.Update.ExpressionAttributeValues)
						}
					}

					return &dynamodb.TransactWriteItemsOutput{
						ResultMetadata: middleware.Metadata{},
					}, nil
				})
			},
			threadID: "exampleThreadID",
			email: map[string]dynamodbTypes.AttributeValue{
				"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
			},
			CreatingEmailID: "exampleCreatingEmailID",
			CreatingSubject: "exampleCreatingSubject",
			CreatingTime:    "2023-02-18T01:01:01Z",
			TimeReceived:    "2023-02-19T01:01:01Z",
		},
		{
			// email already stored
			client: func(_ *testing.T) platform.TransactWriteItemsAPI {
				return mockutil.MockTransactWriteItemAPI(func(_ context.Context, _ *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					return nil, transactionCanceledError("None", "ConditionalCheckFailed", "None")
				})
			},
			threadID: "exampleThreadID",
			email: map[string]dynamodbTypes.AttributeValue{
				"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
			},
			CreatingEmailID: "exampleCreatingEmailID",
			CreatingSubject: "exampleCreatingSubject",
			CreatingTime:    "2023-02-18T01:01:01Z",
			TimeReceived:    "2023-02-19T01:01:01Z",
			expectedErr:     platform.ErrEmailExists,
		},
		{
			// previous email added to another thread since it was read
			client: func(_ *testing.T) platform.TransactWriteItemsAPI {
				return mockutil.MockTransactWriteItemAPI(func(_ context.Context, _ *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					return nil, transactionCanceledError("ConditionalCheckFailed", "None", "None")
				})
			},
			threadID: "exampleThreadID",
			email: map[string]dynamodbTypes.AttributeValue{
				"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
			},
			CreatingEmailID: "exampleCreatingEmailID",
			CreatingSubject: "exampleCreatingSubject",
			CreatingTime:    "2023-02-18T01:01:01Z",
			TimeReceived:    "2023-02-19T01:01:01Z",
			expectedErr:     platform.ErrThreadConflict,
		},
	}

	for i, test := range tests {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			ctx := context.TODO()
			err := StoreEmailWithNewThread(ctx, test.client(t), &StoreEmailWithNewThreadInput{
				ThreadID:        test.threadID,
				Email:           test.email,
				CreatingEmailID: test.CreatingEmailID,
				CreatingSubject: test.CreatingSubject,
				CreatingTime:    test.CreatingTime,
				TimeReceived:    test.TimeReceived,
			})
			assert.Equal(t, test.expectedErr, err)
		})
	}
}

type mockStoreEmailAPI struct {
	mockQueryAndGetItemAPI
	getItemErr         error
	queryErr           error
	putItem            func(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	transactWriteItems func(ctx context.Context, params *dynamodb.TransactWriteItemsInput, optFns ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

func (m mockStoreEmailAPI) GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	if m.getItemErr != nil {
		return nil, m.getItemErr
	}
	return m.mockQueryAndGetItemAPI.GetItem(ctx, params, optFns...)
}

func (m mockStoreEmailAPI) Query(ctx context.Context, params *dynamodb.QueryInput, optFns ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error) {
	if m.queryErr != nil {
		return nil, m.queryErr
	}
	return m.mockQueryAndGetItemAPI.Query(ctx, params, optFns...)
}

func (m mockStoreEmailAPI) PutItem(ctx context.Context, params *dynamodb.PutItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	return m.putItem(ctx, params, optFns...)
}

func (m mockStoreEmailAPI) TransactWriteItems(ctx context.Context, params *dynamodb.TransactWriteItemsInput, optFns ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
	return m.transactWriteItems(ctx, params, optFns...)
}

func TestStoreEmail(t *testing.T) {
	env.TableName = "table-for-store-email"
	env.Region = "us-west-2"

	const (
		previousMessageID = "examplePreviousMessageID"
		threadID          = "exampleThreadID"
		newMessageID      = "exampleMessageID"
		inReplyTo         = "<other-id@example.com>"
		timeReceived      = "2023-02-19T01:01:01Z" // distinct from the previous email's 2023-02-18T01:01:01Z
	)

	transactCalled := false
	putCalled := false

	client := mockStoreEmailAPI{
		mockQueryAndGetItemAPI: mockQueryAndGetItemAPI{
			items: map[string]map[string]dynamodbTypes.AttributeValue{
				previousMessageID: {
					"MessageID":         &dynamodbTypes.AttributeValueMemberS{Value: previousMessageID},
					"OriginalMessageID": &dynamodbTypes.AttributeValueMemberS{Value: inReplyTo},
					"TypeYearMonth":     &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
					"DateTime":          &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
					"ThreadID":          &dynamodbTypes.AttributeValueMemberS{Value: threadID},
					"IsThreadLatest":    &dynamodbTypes.AttributeValueMemberBOOL{Value: true},
				},
				threadID: threadItem(false, "", previousMessageID),
			},
		},
		putItem: func(_ context.Context, _ *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
			putCalled = true
			return &dynamodb.PutItemOutput{}, nil
		},
		transactWriteItems: func(_ context.Context, params *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
			t.Helper()
			transactCalled = true

			var threadUpdate *dynamodbTypes.Update
			for _, item := range params.TransactItems {
				if item.Update == nil {
					continue
				}
				key, ok := item.Update.Key["MessageID"].(*dynamodbTypes.AttributeValueMemberS)
				if ok && key.Value == threadID {
					threadUpdate = item.Update
				}
			}
			if assert.NotNil(t, threadUpdate) {
				assert.Equal(t, map[string]dynamodbTypes.AttributeValue{
					":emails": &dynamodbTypes.AttributeValueMemberL{
						Value: []dynamodbTypes.AttributeValue{
							&dynamodbTypes.AttributeValueMemberS{Value: newMessageID},
						},
					},
					":timeUpdated": &dynamodbTypes.AttributeValueMemberS{Value: timeReceived},
					":emailCount":  &dynamodbTypes.AttributeValueMemberN{Value: "1"},
				}, threadUpdate.ExpressionAttributeValues)
			}

			return &dynamodb.TransactWriteItemsOutput{}, nil
		},
	}

	err := StoreEmail(context.TODO(), client, &StoreEmailInput{
		InReplyTo: inReplyTo,
		Item: map[string]dynamodbTypes.AttributeValue{
			"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: newMessageID},
		},
		TimeReceived: timeReceived,
	})

	assert.NoError(t, err)
	assert.True(t, transactCalled)
	assert.False(t, putCalled)
}

func TestStoreEmail_NoThread(t *testing.T) {
	env.TableName = "table-for-store-email-no-thread"

	putCalled := false
	client := mockStoreEmailAPI{
		putItem: func(_ context.Context, params *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
			putCalled = true
			assert.NotContains(t, params.Item, "ThreadID")
			return &dynamodb.PutItemOutput{}, nil
		},
	}

	err := StoreEmail(context.TODO(), client, &StoreEmailInput{
		Item: map[string]dynamodbTypes.AttributeValue{
			"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: "exampleMessageID"},
		},
	})
	assert.NoError(t, err)
	assert.True(t, putCalled)
}

func TestStoreEmail_NoMessageID(t *testing.T) {
	err := StoreEmail(context.TODO(), mockStoreEmailAPI{}, &StoreEmailInput{
		Item: map[string]dynamodbTypes.AttributeValue{},
	})
	assert.ErrorIs(t, err, platform.ErrInvalidInput)
}

func transactionCanceledError(codes ...string) error {
	reasons := make([]dynamodbTypes.CancellationReason, len(codes))
	for i, code := range codes {
		reasons[i].Code = aws.String(code)
	}
	return &dynamodbTypes.TransactionCanceledException{CancellationReasons: reasons}
}

func TestStoreEmail_Retry(t *testing.T) {
	env.TableName = "table-for-store-email-retry"
	env.Region = "us-west-2"
	original := conflictWait
	conflictWait = func() time.Duration { return 0 }
	t.Cleanup(func() { conflictWait = original })

	const (
		previousMessageID = "examplePreviousMessageID"
		newMessageID      = "exampleMessageID"
		inReplyTo         = "<other-id@example.com>"
	)
	previousEmail := map[string]dynamodbTypes.AttributeValue{
		"MessageID":         &dynamodbTypes.AttributeValueMemberS{Value: previousMessageID},
		"OriginalMessageID": &dynamodbTypes.AttributeValueMemberS{Value: inReplyTo},
		"TypeYearMonth":     &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
		"DateTime":          &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
		"ThreadID":          &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
		"IsThreadLatest":    &dynamodbTypes.AttributeValueMemberBOOL{Value: true},
	}
	inThread := map[string]map[string]dynamodbTypes.AttributeValue{
		previousMessageID: previousEmail,
		"exampleThreadID": threadItem(false, "", previousMessageID),
	}
	errStore := errors.New("store failed")

	tests := []struct {
		name          string
		items         map[string]map[string]dynamodbTypes.AttributeValue
		inReplyTo     string
		getItemErr    error
		queryErr      error
		putErr        error
		transactErr   error
		expectedErr   error
		expectedWrite bool
	}{
		{
			name: "already stored",
			items: map[string]map[string]dynamodbTypes.AttributeValue{
				previousMessageID: previousEmail,
				newMessageID: {
					"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: newMessageID},
				},
			},
			inReplyTo: inReplyTo,
		},
		{
			name:          "stored concurrently in a thread",
			items:         inThread,
			inReplyTo:     inReplyTo,
			transactErr:   transactionCanceledError("ConditionalCheckFailed", "None", "None"),
			expectedWrite: true,
		},
		{
			name:          "stored concurrently without a thread",
			putErr:        &dynamodbTypes.ConditionalCheckFailedException{},
			expectedWrite: true,
		},
		{
			name:          "thread update fails",
			items:         inThread,
			inReplyTo:     inReplyTo,
			transactErr:   transactionCanceledError("None", "TransactionConflict", "None"),
			expectedErr:   &dynamodbTypes.TransactionCanceledException{},
			expectedWrite: true,
		},
		{
			// fails once the attempts run out, so Lambda retries the invocation
			name:          "thread changed concurrently",
			items:         inThread,
			inReplyTo:     inReplyTo,
			transactErr:   transactionCanceledError("None", "ConditionalCheckFailed", "None"),
			expectedErr:   platform.ErrThreadConflict,
			expectedWrite: true,
		},
		{
			name:          "store fails",
			putErr:        errStore,
			expectedErr:   errStore,
			expectedWrite: true,
		},
		{
			name:          "thread lookup fails",
			inReplyTo:     inReplyTo,
			queryErr:      platform.ErrTooManyRequests,
			expectedWrite: true,
		},
		{
			name: "thread is missing",
			items: map[string]map[string]dynamodbTypes.AttributeValue{
				previousMessageID: {
					"MessageID":         &dynamodbTypes.AttributeValueMemberS{Value: previousMessageID},
					"OriginalMessageID": &dynamodbTypes.AttributeValueMemberS{Value: inReplyTo},
					"TypeYearMonth":     &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
					"DateTime":          &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
					"ThreadID":          &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
				},
			},
			inReplyTo:     inReplyTo,
			expectedWrite: true,
		},
		{
			// the check missed it, but a concurrent invocation has since added it to the thread
			name: "stored concurrently after the existence check",
			items: map[string]map[string]dynamodbTypes.AttributeValue{
				previousMessageID: {
					"MessageID":         &dynamodbTypes.AttributeValueMemberS{Value: previousMessageID},
					"OriginalMessageID": &dynamodbTypes.AttributeValueMemberS{Value: inReplyTo},
					"TypeYearMonth":     &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
					"DateTime":          &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
					"ThreadID":          &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
				},
				"exampleThreadID": {
					"MessageID":     &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
					"TypeYearMonth": &dynamodbTypes.AttributeValueMemberS{Value: "thread#2023-02"},
					"EmailIDs": &dynamodbTypes.AttributeValueMemberL{Value: []dynamodbTypes.AttributeValue{
						&dynamodbTypes.AttributeValueMemberS{Value: previousMessageID},
						&dynamodbTypes.AttributeValueMemberS{Value: newMessageID},
					}},
				},
			},
			inReplyTo: inReplyTo,
		},
		{
			name:        "existence check fails",
			getItemErr:  platform.ErrTooManyRequests,
			expectedErr: platform.ErrTooManyRequests,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			written := false
			client := mockStoreEmailAPI{
				mockQueryAndGetItemAPI: mockQueryAndGetItemAPI{items: test.items},
				getItemErr:             test.getItemErr,
				queryErr:               test.queryErr,
				putItem: func(_ context.Context, _ *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
					written = true
					return &dynamodb.PutItemOutput{}, test.putErr
				},
				transactWriteItems: func(_ context.Context, _ *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					written = true
					return &dynamodb.TransactWriteItemsOutput{}, test.transactErr
				},
			}

			err := StoreEmail(context.TODO(), client, &StoreEmailInput{
				InReplyTo: test.inReplyTo,
				Item: map[string]dynamodbTypes.AttributeValue{
					"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: newMessageID},
				},
				TimeReceived: "2023-02-19T01:01:01Z",
			})

			switch target := test.expectedErr.(type) {
			case nil:
				assert.NoError(t, err)
			case *dynamodbTypes.TransactionCanceledException:
				assert.ErrorAs(t, err, &target)
			default:
				assert.ErrorIs(t, err, test.expectedErr)
			}
			assert.Equal(t, test.expectedWrite, written)
		})
	}
}

func TestStoreEmail_ThreadConflict(t *testing.T) {
	env.TableName = "table-for-store-email-thread-conflict"
	env.Region = "us-west-2"

	const (
		previousMessageID = "examplePreviousMessageID"
		newMessageID      = "exampleMessageID"
		inReplyTo         = "<other-id@example.com>"
	)
	items := map[string]map[string]dynamodbTypes.AttributeValue{
		previousMessageID: {
			"MessageID":         &dynamodbTypes.AttributeValueMemberS{Value: previousMessageID},
			"OriginalMessageID": &dynamodbTypes.AttributeValueMemberS{Value: inReplyTo},
			"TypeYearMonth":     &dynamodbTypes.AttributeValueMemberS{Value: "inbox#2023-02"},
			"DateTime":          &dynamodbTypes.AttributeValueMemberS{Value: "18-01:01:01"},
			"ThreadID":          &dynamodbTypes.AttributeValueMemberS{Value: "exampleThreadID"},
		},
		"exampleThreadID": threadItem(false, "", previousMessageID),
	}
	conflict := transactionCanceledError("None", "ConditionalCheckFailed", "None")

	tests := []struct {
		name          string
		conflicts     int // attempts that conflict before one succeeds
		wait          time.Duration
		cancelled     bool
		expectedErr   error
		expectedCalls int
	}{
		{name: "succeeds on retry", conflicts: 2, expectedCalls: 3},
		{name: "keeps conflicting", conflicts: storeAttempts, expectedErr: platform.ErrThreadConflict, expectedCalls: storeAttempts},
		{name: "invocation ends while waiting", conflicts: storeAttempts, wait: time.Hour, cancelled: true, expectedErr: platform.ErrThreadConflict, expectedCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			original := conflictWait
			conflictWait = func() time.Duration { return test.wait }
			t.Cleanup(func() { conflictWait = original })

			calls := 0
			client := mockStoreEmailAPI{
				mockQueryAndGetItemAPI: mockQueryAndGetItemAPI{items: items},
				transactWriteItems: func(_ context.Context, _ *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
					calls++
					if calls <= test.conflicts {
						return nil, conflict
					}
					return &dynamodb.TransactWriteItemsOutput{}, nil
				},
			}

			ctx, cancel := context.WithCancel(context.TODO())
			if test.cancelled {
				cancel()
			}
			defer cancel()

			item := map[string]dynamodbTypes.AttributeValue{
				"MessageID": &dynamodbTypes.AttributeValueMemberS{Value: newMessageID},
			}
			err := StoreEmail(ctx, client, &StoreEmailInput{InReplyTo: inReplyTo, Item: item, TimeReceived: "2023-02-19T01:01:01Z"})

			assert.ErrorIs(t, err, test.expectedErr)
			assert.Equal(t, test.expectedCalls, calls)
			// attempts don't leave thread attributes on the received item
			assert.Len(t, item, 1)
		})
	}
}
