package messagio

import "math"

// flatP1 reports whether body is exactly the flat P1 refusal: a string code and a non-empty
// string message, plus only the optional members field, reason and request_id (strings),
// index (an integer >= 0) and the email guidance: impact, next_action and
// actor (strings), retryable (a boolean) and retry_after_seconds (an integer >= 0). Any other
// member, or a wrong-typed optional member, makes the body off-contract: the error then keeps
// its status but has no code and no envelope. The guidance values themselves are not kept.
func flatP1(body map[string]any) bool {
	if _, ok := body["code"].(string); !ok {
		return false
	}
	if message, ok := body["message"].(string); !ok || message == "" {
		return false
	}
	for name, value := range body {
		switch name {
		case "code", "message":
		case "field", "reason", "request_id", "impact", "next_action", "actor":
			if _, ok := value.(string); !ok {
				return false
			}
		case "retryable":
			if _, ok := value.(bool); !ok {
				return false
			}
		case "index", "retry_after_seconds":
			number, ok := value.(float64)
			if !ok || number < 0 || number != math.Trunc(number) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
