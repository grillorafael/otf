package vcs

// MaxWebhookSize is the maximum permitted size in bytes of a webhook request
// body. It matches the maximum size of a payload sent by GitHub, which is the
// largest of the supported providers:
//
// https://docs.github.com/en/webhooks/webhook-events-and-payloads#payload-cap
const MaxWebhookSize = 25 << 20
