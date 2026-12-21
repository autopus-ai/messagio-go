# Messagio Go SDK (`messagio`)

[설치 안내 · Installation](../README.md)

Server-side Go SDK, module `github.com/autopus-ai/messagio-go`, Go 1.22 or newer, standard library
only (`net/http`). Import the package as `github.com/autopus-ai/messagio-go`.

## Retries

Retries are on by default and apply only to calls that are safe to repeat. The contract's
`x-msgmcp-retry` on each operation decides, so the SDK never works it out from the method or the
key:

| Call | Class | On a 429, a 5xx or a network failure |
|---|---|---|
| `GET` | `safe` | retried |
| `POST` whose `Idempotency-Key` the server deduplicates | `keyed` | retried with the same key and body bytes |
| any other `POST`, `PUT`, `PATCH`, `DELETE` | `never` | one attempt, whatever the settings say |

- Two retries by default (three attempts), 0-5 allowed. The wait before retry n is uniformly random
  in `[base/2, base]` with `base = min(8 s, 500 ms x 2^(n-1))`.
- `Retry-After` in delta-seconds raises the wait. A wait above 30 s, or past the deadline, is not
  taken: the failure returns at once with its Retry-After. An HTTP-date is ignored.
- A retried call has a total deadline from its first attempt: 60 s by default, 90 s at most. Each
  attempt gets at most what remains. With zero retries the deadline does not apply, so a single
  attempt longer than 90 s needs zero retries.
- A P1 guidance of `retryable: false` stops the retries; `retryable: true` widens nothing, so a
  409 `idempotency_in_progress` returns at once for you to read the state.
- The key is made once per call, the body is encoded once, and every failure reports the key and
  how many attempts the call started.

The idempotency key deduplicates acceptance of a request. It does not make delivery exactly-once.

Set it on the client with `WithMaxRetries(n)` and `WithTotalTimeout(d)`, and per call with
`WithCallMaxRetries(ctx, 0)`, which wins and keeps every method signature. `WithMaxRetries(0)`
restores one attempt per call. Cancelling the context wakes a wait at once with kind `aborted`, and
the error unwraps to `context.Canceled` or `context.DeadlineExceeded`.

A `RoundTripper` that ignores the attempt's context may run an attempt longer than its share; a new
attempt still starts only inside the deadline. `net/http` itself can resend a `GET` or an
`Idempotency-Key` request when a reused connection dies before the request is written. That is
outside this rule and older than it: the key is the same, so it accepts nothing twice, and
`Error.Attempts` counts only the attempts the SDK started. CRM ingest keeps its own opt-in retries.

## Quickstart

```go
import (
	"context"
	"log"

	"github.com/autopus-ai/messagio-go"
)

client, err := messagio.New(messagio.Config{
	PublicOrigin: publicOrigin, P5Origin: p5Origin, APIKey: apiKey, WorkspaceID: workspaceID,
})
if err != nil {
	log.Fatal(err)
}
endpoints, err := client.Webhooks().ListEndpoints(ctx)

message, err := client.Send(ctx, messagio.Composition{
	SenderID: senderID, Recipient: "+821012341234",
	Classification: messagio.Transactional, Mode: messagio.ModeNormal,
	RequestedType: messagio.TypeSMS, Body: "Hello",
}, persistedIdempotencyKey)
if failure, ok := messagio.AsError(err); ok && failure.Code == messagio.CodePostApprovalPending {
	// Held for an administrator's approval: nothing was sent yet (failure.Approval).
}
// Persist message.MessageID. delivery_unknown is a state, not a retry signal.
```

`NewClient(publicOrigin, p5Origin, apiKey)` remains and equals `New` with those three fields.
The workspace is bound once (`Config.WorkspaceID`) and is never a method argument. CRM ingest
operations use `Config.IngestOrigin` with `IngestKey` (secret) or `PublishableKey`.

## Generated operations

Every API-key operation of the Messagio OpenAPI specification is generated into `<family>_generated.go` (methods on `client.<Family>()`) and
`models_<family>_generated.go` (typed models; free-form JSON is `json.RawMessage`, a union keeps
its raw JSON with `As<Member>` / `<Union>From<Member>`). Methods take the path values, a
`<Family><Method>Params` struct for query and header parameters, the typed body and, where the
operation takes one, an idempotency key: required for "idempotency key" rows, optional (`""`
generates one) for "optional idempotency key" rows.

411 operations from the Messagio OpenAPI specification.

| Go method | Service | Method and path | Origin | Notes |
|---|---|---|---|---|
| ArchiveWorkflow | `Automation()` | POST /v1/workspaces/{workspace_id}/automation/workflows/{workflow_id}/archive | public | - |
| CancelRun | `Automation()` | POST /v1/workspaces/{workspace_id}/automation/runs/{run_id}/cancel | public | - |
| CreateExclusion | `Automation()` | POST /v1/workspaces/{workspace_id}/automation-exclusions | public | idempotency key |
| CreateExclusionLink | `Automation()` | POST /v1/workspaces/{workspace_id}/automation-exclusions/links | public | idempotency key |
| CreateRoutineEvent | `Automation()` | POST /v1/workspaces/{workspace_id}/automation-routines/{feature_key}/events | public | idempotency key, 202 hold |
| GetCommerceConnection | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/commerce/connections/{connection_id} | public | - |
| GetRun | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/runs/{run_id} | public | - |
| GetWorkflow | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/workflows/{workflow_id} | public | - |
| GetWorkflowVersion | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/workflows/{workflow_id}/versions/{version} | public | - |
| ListActivationRequests | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/activation-requests | public | - |
| ListCommerceConnections | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/commerce/connections | public | - |
| ListExclusions | `Automation()` | GET /v1/workspaces/{workspace_id}/automation-exclusions | public | - |
| ListRoutinePendingPreview | `Automation()` | GET /v1/workspaces/{workspace_id}/automation-routines/{feature_key}/pending-preview | public | - |
| ListRoutines | `Automation()` | GET /v1/workspaces/{workspace_id}/automation-routines | public | - |
| ListRuns | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/runs | public | - |
| ListWorkflows | `Automation()` | GET /v1/workspaces/{workspace_id}/automation/workflows | public | - |
| PauseWorkflow | `Automation()` | POST /v1/workspaces/{workspace_id}/automation/workflows/{workflow_id}/pause | public | - |
| PreviewWorkflow | `Automation()` | POST /v1/workspaces/{workspace_id}/automation/workflows/{workflow_id}/preview | public | - |
| ReleaseExclusion | `Automation()` | POST /v1/workspaces/{workspace_id}/automation-exclusions/{exclusion_id}/release | public | idempotency key |
| CreateQuote | `Billing()` | POST /v1/pricing/quotes | public | idempotency key |
| ExportWalletEntries | `Billing()` | GET /v1/wallet/entries/export | public | - |
| GetCurrentPricing | `Billing()` | GET /v1/pricing/rates | public | - |
| GetProofDocument | `Billing()` | GET /v1/workspaces/{workspace_id}/proof-documents/{document_id} | public | - |
| GetWalletBalance | `Billing()` | GET /v1/wallet/balance | public | - |
| ListAutoRechargeAttempts | `Billing()` | GET /v1/workspaces/{workspace_id}/auto-recharge-attempts | public | - |
| ListAutoRechargeSettings | `Billing()` | GET /v1/workspaces/{workspace_id}/auto-recharge-settings | public | - |
| ListGrantedCredit | `Billing()` | GET /v1/workspaces/{workspace_id}/granted-credit | public | - |
| ListProofDocumentView | `Billing()` | GET /v1/workspaces/{workspace_id}/proof-documents/{document_id}/view | public | - |
| ListProofDocuments | `Billing()` | GET /v1/workspaces/{workspace_id}/proof-documents | public | - |
| ListPurchasedBalanceExpiry | `Billing()` | GET /v1/workspaces/{workspace_id}/purchased-balance-expiry | public | - |
| ListSettlementPeriods | `Billing()` | GET /v1/workspaces/{workspace_id}/settlement-periods | public | - |
| ListVirtualAccount | `Billing()` | GET /v1/workspaces/{workspace_id}/virtual-account | public | - |
| ListWalletAlertSettings | `Billing()` | GET /v1/workspaces/{workspace_id}/wallet-alert-settings | public | - |
| ListWalletEntries | `Billing()` | GET /v1/wallet/entries | public | - |
| Cancel | `Broadcasts()` | POST /v1/broadcasts/{id}/cancel | public | - |
| Create | `Broadcasts()` | POST /v1/broadcasts | public | optional idempotency key |
| Get | `Broadcasts()` | GET /v1/broadcasts/{id} | public | - |
| List | `Broadcasts()` | GET /v1/broadcasts | public | - |
| Recipients | `Broadcasts()` | GET /v1/broadcasts/{id}/recipients | public | - |
| Send | `Broadcasts()` | POST /v1/broadcasts/{id}/send | public | optional idempotency key |
| Update | `Broadcasts()` | PATCH /v1/broadcasts/{id} | public | - |
| GetKakaoProfile | `Channels()` | GET /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id} | public | - |
| GetNavertalkPartnerAccount | `Channels()` | GET /v1/workspaces/{workspace_id}/navertalk/partner-accounts/{partner_account_id} | public | - |
| GetRCSConnectionBrandRCSStatistics | `Channels()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/rcs-statistics/{kind} | public | - |
| GetRCSConnectionBrandTemplateFallback | `Channels()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-fallbacks/{messagebase_id} | public | - |
| ListKakaoProfileAdChannel | `Channels()` | GET /v1/workspaces/{workspace_id}/kakao-profiles/{profile_id}/ad-channel | public | - |
| ListKakaoProfileAdChannelEligibility | `Channels()` | GET /v1/workspaces/{workspace_id}/kakao-profiles/{profile_id}/ad-channel/eligibility | public | - |
| ListKakaoProfileGroupAssignments | `Channels()` | GET /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/group-assignments | public | - |
| ListKakaoProfiles | `Channels()` | GET /v1/workspaces/{workspace_id}/kakao/profiles | public | - |
| ListNavertalkPartnerAccounts | `Channels()` | GET /v1/workspaces/{workspace_id}/navertalk/partner-accounts | public | - |
| ListRCSConnectionBrandBrandLayouts | `Channels()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/brand-layouts | public | - |
| ListRCSConnectionBrandChatbotAdminAvailability | `Channels()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/chatbot-admin/{chatbot_id}/availability | public | - |
| ListRCSConnectionBrandTemplateFallbacks | `Channels()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-fallbacks | public | - |
| ApplyImport | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-imports/{import_id}/apply | public | idempotency key |
| CancelImport | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-imports/{resource_id}/cancel | public | idempotency key |
| CancelTransferJob | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-transfer-jobs/{resource_id}/cancel | public | idempotency key |
| CleanGroupMembership | `Contacts()` | POST /v1/workspaces/{workspace_id}/group-memberships:clean | public | idempotency key |
| CleanPreviewGroupMembership | `Contacts()` | POST /v1/workspaces/{workspace_id}/group-memberships:clean-preview | public | - |
| CompareGroup | `Contacts()` | GET /v1/workspaces/{workspace_id}/groups:compare | public | - |
| CopyGroupMembership | `Contacts()` | POST /v1/workspaces/{workspace_id}/group-memberships:copy | public | idempotency key |
| Create | `Contacts()` | POST /v1/contacts | public | optional idempotency key |
| CreateBlock | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-blocks | public | idempotency key |
| CreateContact | `Contacts()` | POST /v1/workspaces/{workspace_id}/contacts | public | idempotency key |
| CreateGroup | `Contacts()` | POST /v1/workspaces/{workspace_id}/groups | public | idempotency key |
| CreateImport | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-imports | public | idempotency key |
| CreateImportUpload | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-import-uploads | public | idempotency key |
| CreateImportUploadContent | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-import-uploads/{resource_id}/content | public | idempotency key |
| CreateRecipientFile | `Contacts()` | POST /v1/workspaces/{workspace_id}/recipient-files | public | - |
| CreateRecipientFileInput | `Contacts()` | POST /v1/workspaces/{workspace_id}/recipient-file-inputs | public | - |
| CreateUnsubscribe080Import | `Contacts()` | POST /v1/workspaces/{workspace_id}/unsubscribe-080-imports | public | idempotency key |
| DeleteBlock | `Contacts()` | DELETE /v1/workspaces/{workspace_id}/contact-blocks/{resource_id} | public | idempotency key |
| DeleteContact | `Contacts()` | DELETE /v1/workspaces/{workspace_id}/contacts/{contact_id} | public | idempotency key |
| DeleteGroup | `Contacts()` | DELETE /v1/workspaces/{workspace_id}/groups/{group_id} | public | idempotency key |
| DeleteGroupMember | `Contacts()` | DELETE /v1/workspaces/{workspace_id}/groups/{group_id}/members/{contact_id} | public | idempotency key |
| Get | `Contacts()` | GET /v1/contacts/{id} | public | - |
| GetBlock | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-blocks/{resource_id} | public | - |
| GetContact | `Contacts()` | GET /v1/workspaces/{workspace_id}/contacts/{contact_id} | public | - |
| GetGroup | `Contacts()` | GET /v1/workspaces/{workspace_id}/groups/{group_id} | public | - |
| GetImport | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-imports/{import_id} | public | - |
| GetRecipientFile | `Contacts()` | GET /v1/workspaces/{workspace_id}/recipient-files/{file_id} | public | - |
| GetRecipientFileRestore | `Contacts()` | GET /v1/workspaces/{workspace_id}/recipient-file-restores/{restore_id} | public | - |
| GetTransferJob | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-transfer-jobs/{resource_id} | public | - |
| ImportImportUpload | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-import-uploads/{resource_id}/import | public | idempotency key |
| List | `Contacts()` | GET /v1/contacts | public | - |
| ListBlocklistUnification | `Contacts()` | GET /v1/workspaces/{workspace_id}/blocklist-unification | public | - |
| ListBlocks | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-blocks | public | - |
| ListContacts | `Contacts()` | GET /v1/workspaces/{workspace_id}/contacts | public | - |
| ListGroups | `Contacts()` | GET /v1/workspaces/{workspace_id}/groups | public | - |
| ListImportReport | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-imports/{resource_id}/report | public | - |
| ListImportRows | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-imports/{import_id}/rows | public | - |
| ListImports | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-imports | public | - |
| ListTransferJobs | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-transfer-jobs | public | - |
| MoveGroupMembership | `Contacts()` | POST /v1/workspaces/{workspace_id}/group-memberships:move | public | idempotency key |
| PeekImportUpload | `Contacts()` | GET /v1/workspaces/{workspace_id}/contact-import-uploads/{resource_id}/peek | public | - |
| Remove | `Contacts()` | DELETE /v1/contacts/{id} | public | - |
| RemoveGroupMembership | `Contacts()` | POST /v1/workspaces/{workspace_id}/group-memberships:remove | public | idempotency key |
| RestoreBlock | `Contacts()` | POST /v1/workspaces/{workspace_id}/contact-blocks/{resource_id}/restore | public | idempotency key |
| RestoreContact | `Contacts()` | POST /v1/workspaces/{workspace_id}/contacts/{contact_id}/restore | public | idempotency key |
| RestoreGroup | `Contacts()` | POST /v1/workspaces/{workspace_id}/groups/{group_id}/restore | public | idempotency key |
| RestoreRecipientFileInput | `Contacts()` | POST /v1/workspaces/{workspace_id}/recipient-file-inputs/{input_id}/restore | public | - |
| SearchAddressBook | `Contacts()` | GET /v1/workspaces/{workspace_id}/address-book/search | public | - |
| SetGroupMember | `Contacts()` | PUT /v1/workspaces/{workspace_id}/groups/{group_id}/members/{contact_id} | public | idempotency key |
| Update | `Contacts()` | PATCH /v1/contacts/{id} | public | - |
| UpdateContact | `Contacts()` | PATCH /v1/workspaces/{workspace_id}/contacts/{contact_id} | public | idempotency key |
| UpdateGroup | `Contacts()` | PATCH /v1/workspaces/{workspace_id}/groups/{group_id} | public | idempotency key |
| ArchiveOnsiteMessage | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/onsite-messages/{message_id} | public | - |
| CountSegment | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/segments:count | public | - |
| CreateAttribute | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/attributes | public | - |
| CreateConversionGoal | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/conversion-goals | public | - |
| CreateEventName | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/event-names | public | idempotency key |
| CreateForm | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/forms | public | idempotency key |
| CreateFormSubmissionReview | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/forms/{form_id}/submissions/{submission_id}/review | public | - |
| CreateOnsiteMessage | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/onsite-messages | public | idempotency key |
| CreateScoreRule | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/score-rules | public | idempotency key |
| CreateSegment | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/segments | public | idempotency key |
| CreateTag | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/tags | public | idempotency key |
| CreateTopic | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/topics | public | - |
| DeleteContactTag | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/contacts/{contact_id}/tags/{tag_id} | public | - |
| DeleteForm | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/forms/{form_id} | public | - |
| DeleteProfile | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/profiles/{profile_id} | public | - |
| DeleteScoreRule | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/score-rules/{rule_id} | public | - |
| DeleteSegment | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/segments/{segment_id} | public | - |
| DeleteTag | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/tags/{tag_id} | public | - |
| DeleteTopic | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/topics/{topic_id} | public | - |
| ExportProfile | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/profiles/{profile_id}/export | public | - |
| GetAgentSettings | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/agent-settings | public | - |
| GetConversionGoal | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/conversion-goals/{goal_id} | public | - |
| GetForm | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/forms/{form_id} | public | - |
| GetFrequencyPolicy | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/frequency-policy | public | - |
| GetOnsiteMessage | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/onsite-messages/{message_id} | public | - |
| GetOnsiteMessageResults | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/onsite-messages/{message_id}/results | public | - |
| GetProfile | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/profiles/{profile_id} | public | - |
| GetProfileImport | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/imports/{import_id} | public | - |
| GetProfileImportReport | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/imports/{import_id}/report | public | - |
| GetSegment | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/segments/{segment_id} | public | - |
| ListAttributes | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/attributes | public | - |
| ListCampaigns | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/campaigns | public | - |
| ListContactSends | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/contacts/{contact_id}/sends | public | - |
| ListContactTags | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/contacts/{contact_id}/tags | public | - |
| ListConversionGoals | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/conversion-goals | public | - |
| ListEventNames | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/event-names | public | - |
| ListEvents | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/events | public | - |
| ListFormSubmissions | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/forms/{form_id}/submissions | public | - |
| ListForms | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/forms | public | - |
| ListOnsiteMessages | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/onsite-messages | public | - |
| ListProfile | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/profiles:list | public | - |
| ListProfileImportRows | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/imports/{import_id}/rows | public | - |
| ListProfileImports | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/imports | public | - |
| ListProfileScore | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/profiles/{profile_id}/score | public | - |
| ListProfileTags | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/profiles/{profile_id}/tags | public | - |
| ListProfileTopics | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/profiles/{profile_id}/topics | public | - |
| ListProfileTouches | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/profiles/{profile_id}/touches | public | - |
| ListScoreRules | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/score-rules | public | - |
| ListScoreSettings | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/score-settings | public | - |
| ListSegments | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/segments | public | - |
| ListSettings | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/settings | public | - |
| ListTags | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/tags | public | - |
| ListTopics | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/topics | public | - |
| ListUsage | `Crm()` | GET /v1/workspaces/{workspace_id}/crm/usage | public | - |
| SetContactTag | `Crm()` | PUT /v1/workspaces/{workspace_id}/crm/contacts/{contact_id}/tags/{tag_id} | public | - |
| TagProfile | `Crm()` | PUT /v1/workspaces/{workspace_id}/crm/profiles/{profile_id}/tags/{tag_id} | public | - |
| TagProfiles | `Crm()` | POST /v1/workspaces/{workspace_id}/crm/tags/{tag_id}/profiles | public | - |
| UntagProfile | `Crm()` | DELETE /v1/workspaces/{workspace_id}/crm/profiles/{profile_id}/tags/{tag_id} | public | - |
| UpdateAttribute | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/attributes/{key} | public | - |
| UpdateConversionGoal | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/conversion-goals/{goal_id} | public | - |
| UpdateEventName | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/event-names/{name_id} | public | - |
| UpdateForm | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/forms/{form_id} | public | - |
| UpdateOnsiteMessage | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/onsite-messages/{message_id} | public | - |
| UpdateScoreRule | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/score-rules/{rule_id} | public | - |
| UpdateScoreSettings | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/score-settings | public | - |
| UpdateSegment | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/segments/{segment_id} | public | - |
| UpdateTag | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/tags/{tag_id} | public | - |
| UpdateTopic | `Crm()` | PATCH /v1/workspaces/{workspace_id}/crm/topics/{topic_id} | public | - |
| Batch | `CrmIngest()` | POST /v1/batch | CRM ingest | - |
| CreateClientBatch | `CrmIngest()` | POST /v1/client/batch | CRM ingest | - |
| Identify | `CrmIngest()` | POST /v1/identify | CRM ingest | - |
| Track | `CrmIngest()` | POST /v1/track | CRM ingest | - |
| AutoConfigure | `Domains()` | POST /v1/domains/{id}/auto-configure | public | - |
| Bimi | `Domains()` | GET /v1/domains/{id}/bimi | public | - |
| Create | `Domains()` | POST /v1/domains | public | optional idempotency key |
| Dmarc | `Domains()` | GET /v1/domains/{id}/dmarc | public | - |
| Get | `Domains()` | GET /v1/domains/{id} | public | - |
| List | `Domains()` | GET /v1/domains | public | - |
| Remove | `Domains()` | DELETE /v1/domains/{id} | public | - |
| Update | `Domains()` | PATCH /v1/domains/{id} | public | - |
| Verify | `Domains()` | POST /v1/domains/{id}/verify | public | - |
| List | `EmailImages()` | GET /v1/email-images | public | - |
| Upload | `EmailImages()` | POST /v1/email-images | public | optional idempotency key |
| Batch | `Emails()` | POST /v1/emails/batch | public | optional idempotency key |
| Cancel | `Emails()` | POST /v1/emails/{id}/cancel | public | optional idempotency key |
| CancelBatch | `Emails()` | POST /v1/emails/batches/{batch_id}/cancel | public | optional idempotency key |
| Get | `Emails()` | GET /v1/emails/{id} | public | - |
| GetBatch | `Emails()` | GET /v1/emails/batches/{batch_id} | public | - |
| List | `Emails()` | GET /v1/emails | public | - |
| Send | `Emails()` | POST /v1/emails | public | optional idempotency key |
| Update | `Emails()` | PATCH /v1/emails/{id} | public | optional idempotency key |
| UpdateBatch | `Emails()` | PATCH /v1/emails/batches/{batch_id} | public | optional idempotency key |
| Changes | `InboundRoutes()` | GET /v1/inbound-routes/changes | public | - |
| Create | `InboundRoutes()` | POST /v1/inbound-routes | public | optional idempotency key |
| Get | `InboundRoutes()` | GET /v1/inbound-routes/{id} | public | - |
| List | `InboundRoutes()` | GET /v1/inbound-routes | public | - |
| Remove | `InboundRoutes()` | DELETE /v1/inbound-routes/{id} | public | - |
| Simulate | `InboundRoutes()` | POST /v1/inbound-routes/simulate | public | - |
| Update | `InboundRoutes()` | PATCH /v1/inbound-routes/{id} | public | - |
| AggregateMessages | `Messages()` | GET /v1/messages/aggregate | P5 | - |
| CancelKakaoAlimtalkMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/alimtalk/messages/{message_id}/cancel | public | 202 hold |
| CancelKakaoAlimtalkMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/alimtalk/message-groups/{group_id}/cancel | public | 202 hold |
| CancelKakaoBrandMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/brand-messages/{message_id}/cancel | public | idempotency key, 202 hold |
| CancelKakaoBrandMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/brand-message-groups/{group_id}/cancel | public | idempotency key, 202 hold |
| CancelNavertalkMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/navertalk/messages/{message_id}/cancel | public | 202 hold |
| CancelNavertalkMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/navertalk/message-groups/{group_id}/cancel | public | 202 hold |
| CancelRCSMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/rcs/messages/{message_id}/cancel | public | idempotency key, 202 hold |
| CancelRCSMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/rcs/message-groups/{group_id}/cancel | public | idempotency key, 202 hold |
| CreateAudienceSnapshot | `Messages()` | POST /v1/workspaces/{workspace_id}/audience-snapshots | public | - |
| CreateBatch | `Messages()` | POST /v1/workspaces/{workspace_id}/message-batches | public | idempotency key, 202 hold |
| CreateKakaoAlimtalkMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/alimtalk/messages | public | idempotency key, 202 hold |
| CreateKakaoAlimtalkMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/alimtalk/message-groups | public | idempotency key, 202 hold |
| CreateKakaoBrandMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/brand-messages | public | idempotency key, 202 hold |
| CreateKakaoBrandMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/brand-message-groups | public | idempotency key, 202 hold |
| CreateKakaoBroadcast | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/broadcasts | public | 202 hold |
| CreateKakaoBroadcastEstimate | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/broadcast-estimates | public | - |
| CreateKakaoBroadcastTermination | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/broadcasts/{broadcast_id}/termination | public | 202 hold |
| CreateKakaoSendGroupCancellation | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/send-groups/{group_id}/cancellation | public | 202 hold |
| CreateMedia | `Messages()` | POST /v1/media | P5 | idempotency key |
| CreateNavertalkMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/navertalk/messages | public | idempotency key, 202 hold |
| CreateNavertalkMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/navertalk/message-groups | public | idempotency key, 202 hold |
| CreateRCSMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/rcs/messages | public | idempotency key, 202 hold |
| CreateRCSMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/rcs/message-groups | public | idempotency key, 202 hold |
| CreateWorkspaceMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/message-groups | public | idempotency key, 202 hold |
| DispatchNowKakaoSendGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/send-groups/{group_id}/dispatch-now | public | 202 hold |
| EstimateMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/message-estimates | public | - |
| ExportMessages | `Messages()` | GET /v1/messages/export | P5 | - |
| GetBatch | `Messages()` | GET /v1/workspaces/{workspace_id}/message-batches/{batch_id} | public | - |
| GetKakaoAlimtalkMessage | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/alimtalk/messages/{message_id} | public | - |
| GetKakaoAlimtalkMessageGroup | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/alimtalk/message-groups/{group_id} | public | - |
| GetKakaoBrandMessage | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/brand-messages/{message_id} | public | - |
| GetKakaoBrandMessageGroup | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/brand-message-groups/{group_id} | public | - |
| GetKakaoBroadcast | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/broadcasts/{broadcast_id} | public | - |
| GetMedia | `Messages()` | GET /v1/media/{media_id} | P5 | - |
| GetMessage | `Messages()` | GET /v1/messages/{message_id} | P5 | - |
| GetMessagingExperiment | `Messages()` | GET /v1/workspaces/{workspace_id}/messaging-experiments/{experiment_id} | public | - |
| GetNavertalkMessage | `Messages()` | GET /v1/workspaces/{workspace_id}/navertalk/messages/{message_id} | public | - |
| GetNavertalkMessageGroup | `Messages()` | GET /v1/workspaces/{workspace_id}/navertalk/message-groups/{group_id} | public | - |
| GetWorkspaceMessageGroup | `Messages()` | GET /v1/workspaces/{workspace_id}/message-groups/{reservation_id} | public | - |
| ListGroupFailedRecipients | `Messages()` | GET /v1/workspaces/{workspace_id}/message-groups/{reservation_id}/failed-recipients | public | - |
| ListGroupFailureSummary | `Messages()` | GET /v1/workspaces/{workspace_id}/message-groups/{reservation_id}/failure-summary | public | - |
| ListGroupMessageGroupContext | `Messages()` | GET /v1/workspaces/{workspace_id}/message-groups/messages/{message_id}/group-context | public | - |
| ListGroupRates | `Messages()` | GET /v1/workspaces/{workspace_id}/message-groups/rates | public | - |
| ListKakaoAlimtalkMessageGroups | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/alimtalk/message-groups | public | - |
| ListKakaoAlimtalkMessages | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/alimtalk/messages | public | - |
| ListKakaoBrandMessageGroups | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/brand-message-groups | public | - |
| ListKakaoBrandMessageSchedules | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/brand-message-schedules | public | - |
| ListKakaoBrandMessages | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/brand-messages | public | - |
| ListKakaoBrandTemplateFallback | `Messages()` | GET /v1/workspaces/{workspace_id}/kakao/brand-templates/{template_id}/fallback | public | - |
| ListMessages | `Messages()` | GET /v1/messages | P5 | - |
| ListMessagingExperiments | `Messages()` | GET /v1/workspaces/{workspace_id}/messaging-experiments | public | - |
| ListNavertalkMessageGroups | `Messages()` | GET /v1/workspaces/{workspace_id}/navertalk/message-groups | public | - |
| ListNavertalkMessages | `Messages()` | GET /v1/workspaces/{workspace_id}/navertalk/messages | public | - |
| ListRCSScheduleGroups | `Messages()` | GET /v1/workspaces/{workspace_id}/rcs/schedule-groups | public | - |
| ListRCSSchedules | `Messages()` | GET /v1/workspaces/{workspace_id}/rcs/schedules | public | - |
| ListShortLinkMetrics | `Messages()` | GET /v1/messages/short-link-metrics | public | - |
| ListWorkspaceMessageGroups | `Messages()` | GET /v1/workspaces/{workspace_id}/message-groups | public | - |
| MessageMetrics | `Messages()` | GET /v1/messages/metrics | P5 | - |
| PauseKakaoBroadcast | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/broadcasts/{broadcast_id}/pause | public | 202 hold |
| Preview | `Messages()` | POST /v1/messages/preview | P5 | - |
| RescheduleKakaoBrandMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/brand-messages/{message_id}/reschedule | public | idempotency key, 202 hold |
| RescheduleKakaoBrandMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/brand-message-groups/{group_id}/reschedule | public | idempotency key, 202 hold |
| RescheduleRCSMessage | `Messages()` | POST /v1/workspaces/{workspace_id}/rcs/messages/{message_id}/reschedule | public | idempotency key, 202 hold |
| RescheduleRCSMessageGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/rcs/message-groups/{group_id}/reschedule | public | idempotency key, 202 hold |
| ResendGroup | `Messages()` | POST /v1/workspaces/{workspace_id}/message-groups/{source_group_id}/resend | public | idempotency key, 202 hold |
| ResendSourceGroup | `Messages()` | GET /v1/workspaces/{workspace_id}/message-groups/{source_group_id}/resend-source | public | - |
| ResumeKakaoBroadcast | `Messages()` | POST /v1/workspaces/{workspace_id}/kakao/broadcasts/{broadcast_id}/resume | public | 202 hold |
| SearchMessages | `Messages()` | GET /v1/messages/search | P5 | - |
| Send | `Messages()` | POST /v1/messages | P5 | idempotency key, 202 hold |
| SummarizeMessages | `Messages()` | GET /v1/messages/summary | P5 | - |
| Batch | `Push()` | POST /v1/push/batch | public | optional idempotency key |
| Cancel | `Push()` | POST /v1/push/{id}/cancel | public | optional idempotency key |
| Get | `Push()` | GET /v1/push/{id} | public | - |
| List | `Push()` | GET /v1/push | public | - |
| Send | `Push()` | POST /v1/push | public | optional idempotency key |
| Update | `Push()` | PATCH /v1/push/{id} | public | optional idempotency key |
| Create | `PushApps()` | POST /v1/push/apps | public | optional idempotency key |
| Get | `PushApps()` | GET /v1/push/apps/{id} | public | - |
| Health | `PushApps()` | GET /v1/push/apps/{id}/health | public | - |
| List | `PushApps()` | GET /v1/push/apps | public | - |
| ListCredentials | `PushApps()` | GET /v1/push/apps/{id}/credentials | public | - |
| Remove | `PushApps()` | DELETE /v1/push/apps/{id} | public | - |
| RemoveCredential | `PushApps()` | DELETE /v1/push/apps/{id}/credentials/{kind} | public | - |
| SetCredential | `PushApps()` | POST /v1/push/apps/{id}/credentials | public | optional idempotency key |
| Test | `PushApps()` | POST /v1/push/apps/{id}/test | public | optional idempotency key |
| Update | `PushApps()` | PATCH /v1/push/apps/{id} | public | - |
| Cancel | `PushBroadcasts()` | POST /v1/push/broadcasts/{id}/cancel | public | - |
| Create | `PushBroadcasts()` | POST /v1/push/broadcasts | public | optional idempotency key |
| Estimate | `PushBroadcasts()` | GET /v1/push/broadcasts/{id}/estimate | public | - |
| Get | `PushBroadcasts()` | GET /v1/push/broadcasts/{id} | public | - |
| List | `PushBroadcasts()` | GET /v1/push/broadcasts | public | - |
| Recipients | `PushBroadcasts()` | GET /v1/push/broadcasts/{id}/recipients | public | - |
| Send | `PushBroadcasts()` | POST /v1/push/broadcasts/{id}/send | public | optional idempotency key |
| Update | `PushBroadcasts()` | PATCH /v1/push/broadcasts/{id} | public | - |
| List | `PushDevices()` | GET /v1/push/devices | public | - |
| Remove | `PushDevices()` | DELETE /v1/push/devices/{id} | public | - |
| Get | `ReceivedEmails()` | GET /v1/received-emails/{id} | public | - |
| GetAttachment | `ReceivedEmails()` | GET /v1/received-emails/{id}/attachments/{attachment_id} | public | - |
| List | `ReceivedEmails()` | GET /v1/received-emails | public | - |
| Raw | `ReceivedEmails()` | GET /v1/received-emails/{id}/raw | public | - |
| Remove | `ReceivedEmails()` | DELETE /v1/received-emails/{id} | public | - |
| CancelRepeatPlan | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservation-repeat-plans/{plan_id}/cancel | public | idempotency key, 202 hold |
| CancelRepeatPlanRound | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservation-repeat-plans/{plan_id}/rounds/{ordinal}/cancel | public | idempotency key, 202 hold |
| CancelReservation | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservations/{reservation_id}/cancel | public | idempotency key, 202 hold |
| CancelSplitGroup | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservation-split-groups/{group_id}/cancel | public | idempotency key, 202 hold |
| CancelSplitGroupBatch | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservation-split-groups/{group_id}/batches/{ordinal}/cancel | public | idempotency key, 202 hold |
| CreateRepeatPlan | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservation-repeat-plans | public | idempotency key, 202 hold |
| CreateReservation | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservations | public | idempotency key, 202 hold |
| CreateSplitGroup | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservation-split-groups | public | idempotency key, 202 hold |
| DispatchNowReservation | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservations/{reservation_id}/dispatch-now | public | idempotency key, 202 hold |
| GetRepeatPlan | `Reservations()` | GET /v1/workspaces/{workspace_id}/reservation-repeat-plans/{plan_id} | public | - |
| GetReservation | `Reservations()` | GET /v1/workspaces/{workspace_id}/reservations/{reservation_id} | public | - |
| GetSplitGroup | `Reservations()` | GET /v1/workspaces/{workspace_id}/reservation-split-groups/{group_id} | public | - |
| ListDashboard | `Reservations()` | GET /v1/workspaces/{workspace_id}/reservation-dashboard | public | - |
| ListRepeatPlans | `Reservations()` | GET /v1/workspaces/{workspace_id}/reservation-repeat-plans | public | - |
| ListReservations | `Reservations()` | GET /v1/workspaces/{workspace_id}/reservations | public | - |
| ListSplitGroups | `Reservations()` | GET /v1/workspaces/{workspace_id}/reservation-split-groups | public | - |
| RescheduleReservation | `Reservations()` | POST /v1/workspaces/{workspace_id}/reservations/{reservation_id}/reschedule | public | idempotency key, 202 hold |
| CreateSender | `Senders()` | POST /v1/senders | public | - |
| GetAdIdentity | `Senders()` | GET /v1/workspaces/{workspace_id}/ad-identity | public | - |
| GetBlockCallOptOut | `Senders()` | GET /v1/workspaces/{workspace_id}/block-call/opt-out | public | - |
| GetCompanyRegistration | `Senders()` | GET /v1/workspaces/{workspace_id}/company-registrations/{company_id} | public | - |
| GetSender | `Senders()` | GET /v1/senders/{sender_id} | public | - |
| GetWorkspaceSender | `Senders()` | GET /v1/workspaces/{workspace_id}/senders/{sender_id} | public | - |
| ListBlockCallAssignment | `Senders()` | GET /v1/workspaces/{workspace_id}/block-call-assignment | public | - |
| ListComposerSenders | `Senders()` | GET /v1/composer-senders | public | - |
| ListHistory | `Senders()` | GET /v1/workspaces/{workspace_id}/senders/{sender_id}/history | public | - |
| ListNumberLimits | `Senders()` | GET /v1/workspaces/{workspace_id}/sender-number-limits | public | - |
| ListRegistration | `Senders()` | GET /v1/workspaces/{workspace_id}/senders/{sender_id}/registration | public | - |
| ListSendRestriction | `Senders()` | GET /v1/workspaces/{workspace_id}/send-restriction | public | - |
| ListSenderHistory | `Senders()` | GET /v1/senders/{sender_id}/history | public | - |
| ListSenders | `Senders()` | GET /v1/senders | public | - |
| ListWorkspaceSenders | `Senders()` | GET /v1/workspaces/{workspace_id}/senders | public | - |
| Create | `Suppressions()` | POST /v1/email-suppressions | public | optional idempotency key |
| CreateSuppression | `Suppressions()` | POST /v1/suppressions | public | - |
| List | `Suppressions()` | GET /v1/email-suppressions | public | - |
| ListSuppressions | `Suppressions()` | GET /v1/suppressions | public | - |
| ReleaseSuppression | `Suppressions()` | POST /v1/suppressions/{suppression_id}/release | public | - |
| Remove | `Suppressions()` | DELETE /v1/email-suppressions/{id} | public | - |
| Create | `Templates()` | POST /v1/email-templates | public | optional idempotency key |
| CreateKakaoBrandAsset | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/brand-assets | public | - |
| CreateKakaoBrandTemplateDeletion | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/brand-template-deletions | public | - |
| CreateKakaoProfileBrandTemplate | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/brand-templates | public | - |
| CreateKakaoProfileBrandTemplateSubmission | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/brand-templates/{template_id}/submission | public | - |
| CreateKakaoProfileTemplate | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates | public | idempotency key |
| CreateKakaoProfileTemplateReview | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/{template_id}/review | public | idempotency key |
| CreateNavertalkTemplate | `Templates()` | POST /v1/workspaces/{workspace_id}/navertalk/templates | public | - |
| CreateRCSConnectionBrandTemplateFile | `Templates()` | POST /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-files | public | idempotency key |
| CreateRCSConnectionBrandTemplateOperation | `Templates()` | POST /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-operations | public | idempotency key |
| CreateSavedText | `Templates()` | POST /v1/workspaces/{workspace_id}/saved-texts | P5 | idempotency key |
| CreateVersion | `Templates()` | POST /v1/email-templates/{id}/versions | public | optional idempotency key |
| DeleteKakaoProfileBrandTemplate | `Templates()` | DELETE /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/brand-templates/{template_id} | public | - |
| DeleteKakaoProfileTemplate | `Templates()` | DELETE /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/{template_id} | public | idempotency key |
| DeleteKakaoProfileTemplateReview | `Templates()` | DELETE /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/{template_id}/review | public | idempotency key |
| DeleteNavertalkTemplate | `Templates()` | DELETE /v1/workspaces/{workspace_id}/navertalk/templates/{template_id} | public | - |
| DeleteRCSConnectionBrandTemplateFile | `Templates()` | DELETE /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-files/{file_id} | public | - |
| DeleteSavedText | `Templates()` | DELETE /v1/workspaces/{workspace_id}/saved-texts/{saved_text_id} | P5 | idempotency key |
| Get | `Templates()` | GET /v1/email-templates/{id} | public | - |
| GetKakaoProfileBrandTemplate | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/brand-templates/{template_id} | public | - |
| GetKakaoProfileTemplate | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/{template_id} | public | - |
| GetNavertalkTemplate | `Templates()` | GET /v1/workspaces/{workspace_id}/navertalk/templates/{template_id} | public | - |
| GetRCSConnectionBrandTemplate | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/templates/{messagebase_id} | public | - |
| GetRCSConnectionBrandTemplateCommonFormat | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-common-formats/{messagebase_id} | public | - |
| GetRCSConnectionBrandTemplateFile | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-files/{file_id} | public | - |
| GetRCSConnectionBrandTemplateForm | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-forms/{form_id} | public | - |
| GetRCSConnectionBrandTemplateOperation | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-operations/{attempt_id} | public | - |
| GetSavedText | `Templates()` | GET /v1/workspaces/{workspace_id}/saved-texts/{saved_text_id} | P5 | - |
| List | `Templates()` | GET /v1/email-templates | public | - |
| ListKakaoBrandAssets | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/brand-assets | public | - |
| ListKakaoProfileBrandTemplates | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/brand-templates | public | - |
| ListKakaoProfileTemplateTrash | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/trash | public | - |
| ListKakaoProfileTemplates | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates | public | - |
| ListKakaoQuickUseTemplates | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/quick-use-templates | public | - |
| ListKakaoTemplateCategories | `Templates()` | GET /v1/workspaces/{workspace_id}/kakao/template-categories | public | - |
| ListNavertalkTemplates | `Templates()` | GET /v1/workspaces/{workspace_id}/navertalk/templates | public | - |
| ListRCSConnectionBrandTemplateCommonFormats | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-common-formats | public | - |
| ListRCSConnectionBrandTemplateFormLogo | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-forms/{form_id}/logo | public | - |
| ListRCSConnectionBrandTemplateForms | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-forms | public | - |
| ListRCSConnectionBrandTemplateOperationLookups | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/template-operation-lookups | public | idempotency key |
| ListRCSConnectionBrandTemplates | `Templates()` | GET /v1/workspaces/{workspace_id}/rcs/connections/{connection_id}/brands/{brand_id}/templates | public | - |
| ListSavedTexts | `Templates()` | GET /v1/workspaces/{workspace_id}/saved-texts | P5 | - |
| ListVersions | `Templates()` | GET /v1/email-templates/{id}/versions | public | - |
| Remove | `Templates()` | DELETE /v1/email-templates/{id} | public | - |
| Render | `Templates()` | POST /v1/email-templates/{id}/render | public | - |
| RestoreKakaoProfileTemplate | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/{template_id}/restore | public | idempotency key |
| SetKakaoProfileBrandTemplate | `Templates()` | PUT /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/brand-templates/{template_id} | public | - |
| SetKakaoProfileTemplate | `Templates()` | PUT /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/{template_id} | public | idempotency key |
| SubmitNavertalkTemplate | `Templates()` | POST /v1/workspaces/{workspace_id}/navertalk/templates/{template_id}/submit | public | - |
| SyncKakaoProfileTemplate | `Templates()` | POST /v1/workspaces/{workspace_id}/kakao/profiles/{profile_id}/templates/{template_id}/sync | public | - |
| SyncNavertalkTemplate | `Templates()` | POST /v1/workspaces/{workspace_id}/navertalk/templates/{template_id}/sync | public | - |
| Test | `Templates()` | POST /v1/email-templates/{id}/test | public | optional idempotency key |
| Update | `Templates()` | PATCH /v1/email-templates/{id} | public | - |
| UpdateNavertalkTemplate | `Templates()` | PATCH /v1/workspaces/{workspace_id}/navertalk/templates/{template_id} | public | - |
| UpdateSavedText | `Templates()` | PATCH /v1/workspaces/{workspace_id}/saved-texts/{saved_text_id} | P5 | idempotency key |
| CreateEndpoint | `Webhooks()` | POST /v1/workspaces/{workspace_id}/webhook-endpoints | public | - |
| CreateReplay | `Webhooks()` | POST /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id}/replays | public | - |
| DeleteEndpoint | `Webhooks()` | DELETE /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id} | public | - |
| GetEventDelivery | `Webhooks()` | GET /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id}/deliveries/{event_id} | public | - |
| ListEmailDeliveries | `Webhooks()` | GET /v1/workspaces/{workspace_id}/webhook-deliveries | public | - |
| ListEndpointDeliveries | `Webhooks()` | GET /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id}/deliveries | public | - |
| ListEndpoints | `Webhooks()` | GET /v1/workspaces/{workspace_id}/webhook-endpoints | public | - |
| ListReplays | `Webhooks()` | GET /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id}/replays | public | - |
| PreviewReplay | `Webhooks()` | POST /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id}/replays/preview | public | - |
| RotateSecretEndpoint | `Webhooks()` | POST /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id}/rotate-secret | public | - |
| TestEndpoint | `Webhooks()` | POST /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id}/test | public | - |
| UpdateEndpoint | `Webhooks()` | PATCH /v1/workspaces/{workspace_id}/webhook-endpoints/{endpoint_id} | public | - |

## Compatibility methods on Client

These hand-written methods keep their typed inputs, validation and result checks, and send
through the generated operation of the same route (so origin, statuses, bounds and errors are
the generated ones, covered by the conformance suite).

| Go method | Origin | Method and path |
|---|---|---|
| Send | P5 | POST /v1/messages |
| SendGroup | P5 | POST /v1/messages (recipients form) |
| Preview | P5 | POST /v1/messages/preview |
| GetMessage | P5 | GET /v1/messages/{id} |
| ListMessages | P5 | GET /v1/messages |
| SearchMessages | P5 | GET /v1/messages/search |
| SummarizeMessages | P5 | GET /v1/messages/summary |
| MessageMetrics | P5 | GET /v1/messages/metrics |
| ExportMessages | P5 | GET /v1/messages/export |
| CreateMedia | P5 | POST /v1/media |
| GetMedia | P5 | GET /v1/media/{id} |
| ListSenders | public | GET /v1/senders |
| GetSender | public | GET /v1/senders/{id} |
| CreateSender | public | POST /v1/senders |
| ListSuppressions | public | GET /v1/suppressions |
| CreateSuppression | public | POST /v1/suppressions |
| ReleaseSuppression | public | POST /v1/suppressions/{id}/release |
| GetWalletBalance | public | GET /v1/wallet/balance |
| ListWalletEntries | public | GET /v1/wallet/entries |
| ExportWalletEntries | public | GET /v1/wallet/entries/export |
| GetCurrentPricing | public | GET /v1/pricing/rates |
| CreateQuote | public | POST /v1/pricing/quotes |

Other entry points:

| Function or type | Purpose |
|---|---|
| `NewCRMIngestClient` (`Track`, `Identify`, `Batch`) | CRM ingest with a secret `msk_ev_` key: POST /v1/track, /v1/identify, /v1/batch |
| `SignIdentityToken` / `SignIdentityTokenAt` | HS256 identity token for publishable-key ingest, byte-identical to the other SDKs |
| `VerifyWebhook` / `VerifyWebhookAt` | Receiver-side `Msgmcp-Signature` / `Msgmcp-Timestamp` check |

## Semantics

- Every call takes a `context.Context`; cancelling it returns kind `aborted`. The per-call
  timeout of one attempt defaults to 30 seconds (`WithTimeout`); expiry returns kind `network`.
- Sends, media uploads and quotes require a caller-supplied `Idempotency-Key` (1-128 visible
  ASCII). After a `network` failure on a mutation the outcome is
  unknown: reconcile with the same key, because a new key can duplicate the effect.
  CRM ingest alone offers opt-in retries (0-10), safe because ingest deduplicates on `event_id`.
- The customer email writes (`Emails().Send`, `Batch`, `Update`, `Cancel`, `Domains().Create`,
  `Suppressions().Create`, `Templates().Create`, `CreateVersion`, `Test`) take an optional key,
  as Resend does: pass your own (1-256 visible ASCII, sent verbatim) or `""`, and the client
  generates a random UUID v4 for that call. Either way every attempt repeats the key, and a
  failure reports the key it carried in `Error.IdempotencyKey`. After an ambiguous
  failure, call again with that key (or supply your own key up front and persist it): the server
  replays the first answer for the same key and body within 24 hours. Message sends (SMS,
  알림톡, RCS) still require the caller's key.
- Redirects are refused (`Fault` `redirect`), compressed answers are refused, JSON answers are
  limited to the operation's declared size (4 MiB when it declares none; `Fault`
  `response_too_large`), depth (64 when it declares none) and token caps, and exports to 8 MiB (32 MiB expanded). JSON is parsed strictly: invalid UTF-8, duplicate
  members, unpaired surrogates and non-integer numbers are protocol failures, and every answer
  is checked against its contract shape.
- Origins are explicit: `https`, or `http` only for `localhost`, `127.0.0.1` and `[::1]`, with
  no credentials, path, query or fragment. Path inputs are validated and escaped, so they cannot
  change the URL authority, path or query.
- Every failure is a `*messagio.Error` with `Kind` (`validation`, `http`, `network`, `aborted`,
  `protocol`), `Status`, `Code`, `RequestID` and, where declared, `Approval`
  (`post_approval_pending`), `SendAuth` (`send_auth_required` reason, sender, bulk) or `Reason`
  (`foreign_access_denied`), plus `Envelope` (`p1`, `p2`, `error_string`), `RetryAfter`,
  `IdempotencyKey` (the key a failed request carried, supplied or generated), and
  for protocol failures `Fault` and `Detail` (`duplicate_key`, `depth_exceeded`, ...). Only
  codes the SDK knows or the operation declares are surfaced; the API key, URLs, request
  data and upstream prose never appear. `Client` and `Composition` format as redacted.

## License

Apache License 2.0; see `LICENSE`. Copyright 2026 주식회사 메시지오 (Messagio Inc.).
