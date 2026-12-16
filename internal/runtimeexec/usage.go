package runtimeexec

import (
	"encoding/json"
	"math"
)

func token(fields map[string]json.RawMessage, name string) (int64, bool) {
	var value int64
	raw, ok := fields[name]
	if !ok || string(raw) == "null" || json.Unmarshal(raw, &value) != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func add(a, b int64) (int64, bool) {
	if b > math.MaxInt64-a {
		return 0, false
	}
	return a + b, true
}

func validUsage(input, cached, output int64) *Usage {
	if input < 0 || cached < 0 || output < 0 || cached > input {
		return nil
	}
	return &Usage{input, cached, output}
}

func usageFields(raw json.RawMessage, inputName, cachedName, outputName string) *Usage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil
	}
	input, a := token(fields, inputName)
	cached, b := token(fields, cachedName)
	output, c := token(fields, outputName)
	if !a || !b || !c {
		return nil
	}
	return validUsage(input, cached, output)
}

func sumUsage(total, next *Usage) *Usage {
	if total == nil || next == nil {
		return nil
	}
	input, a := add(total.InputTokens, next.InputTokens)
	cached, b := add(total.CachedInputTokens, next.CachedInputTokens)
	output, c := add(total.OutputTokens, next.OutputTokens)
	if !a || !b || !c {
		return nil
	}
	return validUsage(input, cached, output)
}
