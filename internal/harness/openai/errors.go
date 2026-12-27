package openai

import (
	"encoding/json"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

func classify(status int, body []byte) error {
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &payload)
	code := payload.Error.Code
	category := conn.Network
	switch {
	case status == 401:
		category = conn.LoginRequired
	case code == "invalid_grant" || code == "refresh_token_reused" || code == "invalid_token":
		category = conn.LoginRequired
	case status == 403 && code == "subscription_sharing_user_not_eligible":
		category = conn.NotEligible
	case code == "subscription_sharing_invalid_user":
		category = conn.NotEligible
	case status == 429 || code == "subscription_sharing_usage_limit_exceeded":
		category = conn.UsageLimit
	case status == 503 || code == "subscription_sharing_usage_unavailable" || code == "subscription_sharing_user_unavailable":
		category = conn.Unavailable
	case status == 400 || code == "subscription_sharing_unsupported_capability" || code == "subscription_sharing_route_not_supported":
		category = conn.BadRequest
	}
	return &conn.Error{Category: category, Code: code, Cause: fmt.Errorf("openai response status %d", status)}
}
