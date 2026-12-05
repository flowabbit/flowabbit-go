package runtime

// AccessToken is the immutable OAuth2 access token + expiry record.
type AccessToken struct {
	Value     string  // raw token string
	ExpiresAt float64 // epoch seconds when this token expires
	TokenType string  // typically "Bearer"
}
