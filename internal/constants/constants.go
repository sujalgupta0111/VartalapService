package constants

const (
	BearerPrefix         = "Bearer "
	TokenTypeClaim       = "type"
	AccessTokenType      = "ACCESS"
	RefreshTokenType     = "REFRESH"
	RefreshCookieName    = "refreshToken"
	NewAccessTokenHeader = "X-New-Access-Token"

	// Message statuses
	MessageStatusSent      = "sent"
	MessageStatusDelivered = "delivered"
	MessageStatusRead      = "read"

	// WebSocket event types
	WSEventMessageSend      = "message.send"
	WSEventMessageNew       = "message.new"
	WSEventMessageDelivered = "message.delivered"
	WSEventMessageRead      = "message.read"
	WSEventMessageStatus    = "message.status"
	WSEventError            = "error"

	// WebSocket close codes (4000-4999 are reserved for application use)
	WSCloseCodeTokenExpired = 4001
)
