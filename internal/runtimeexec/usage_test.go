package runtimeexec

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestUsageContracts(t *testing.T) {
	for _, test := range []struct {
		name                   string
		read                   func([]byte) *Usage
		valid, absent, invalid string
		want                   *Usage
	}{
		{"claude models", claudeUsage, `{"modelUsage":{"a":{"inputTokens":2,"cacheCreationInputTokens":3,"cacheReadInputTokens":4,"outputTokens":5},"b":{"inputTokens":6,"cacheCreationInputTokens":7,"cacheReadInputTokens":8,"outputTokens":9}}}`, `{}`, `{"modelUsage":{"a":{"inputTokens":1,"cacheCreationInputTokens":0,"cacheReadInputTokens":1}}}`, &Usage{30, 12, 14}},
		{"claude fallback", claudeUsage, `{"usage":{"input_tokens":2,"cache_creation_input_tokens":3,"cache_read_input_tokens":4,"output_tokens":5}}`, `{}`, `{"usage":{"input_tokens":2,"cache_creation_input_tokens":0,"cache_read_input_tokens":"4","output_tokens":5}}`, &Usage{9, 4, 5}},
		{"antigravity", antigravity.usage, `{"result":{"usage":{"input_tokens":17509,"cache_read_tokens":26490,"output_tokens":342,"total_tokens":17851}}}`, `{"result":{}}`, `{"result":{"usage":{"input_tokens":-1,"cache_read_tokens":4,"output_tokens":5}}}`, &Usage{43999, 26490, 342}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.read([]byte(test.valid)); !reflect.DeepEqual(got, test.want) {
				t.Errorf("valid = %+v", got)
			}
			if got := test.read([]byte(test.absent)); got != nil {
				t.Errorf("absent = %+v", got)
			}
			if got := test.read([]byte(test.invalid)); got != nil {
				t.Errorf("invalid = %+v", got)
			}
		})
	}
	for name, test := range map[string]struct {
		read func([]byte) *Usage
		data string
	}{
		"codex": {func(data []byte) *Usage {
			return usageFields(data, "input_tokens", "cached_input_tokens", "output_tokens")
		}, `{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1}`},
		"claude":      {claudeUsage, `{"usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":1}}`},
		"antigravity": {antigravity.usage, `{"result":{"usage":{"input_tokens":1,"cache_read_tokens":0,"output_tokens":1}}}`},
	} {
		t.Run(name+" null tokens", func(t *testing.T) {
			for _, field := range []string{"input_tokens", "cached_input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens", "cache_read_tokens", "output_tokens"} {
				old := `"` + field + `":` + "1"
				if !strings.Contains(test.data, old) {
					old = `"` + field + `":` + "0"
				}
				if !strings.Contains(test.data, old) {
					continue
				}
				if got := test.read([]byte(strings.Replace(test.data, old, `"`+field+`":null`, 1))); got != nil {
					t.Errorf("%s = %+v", field, got)
				}
			}
		})
	}
	for _, bad := range []string{`{"input_tokens":1,"cached_input_tokens":0}`, `{"input_tokens":-1,"cached_input_tokens":0,"output_tokens":1}`, `{"input_tokens":1,"cached_input_tokens":2,"output_tokens":1}`, `{"input_tokens":"1","cached_input_tokens":0,"output_tokens":1}`, `{"input_tokens":9223372036854775808,"cached_input_tokens":0,"output_tokens":1}`} {
		if got := usageFields(json.RawMessage(bad), "input_tokens", "cached_input_tokens", "output_tokens"); got != nil {
			t.Errorf("%s: %+v", bad, got)
		}
	}
}

func TestCodexEvents(t *testing.T) {
	var reader codexEventReader
	buffer := resultLineBuffer{onLine: reader.accept}
	buffer.Write([]byte(`{"type":"turn.started"}` + "\n" + `{"type":"item.completed","item":{"type":"agent_message","text":"first"}}` + "\n"))
	buffer.Write([]byte(`{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":3,"output_tokens":2}}` + "\n"))
	buffer.Write([]byte(`{"type":"item.completed","item":{"type":"command_execution","text":"ignore"}}` + "\n" + `{"type":"item.completed","item":{"type":"agent_message","text":"last"}}` + "\n"))
	buffer.Write([]byte(`{"type":"turn.completed","usage":{"input_tokens":20,"cached_input_tokens":4,"output_tokens":5}}`))
	buffer.finish()
	if reader.answer != "last" || !reflect.DeepEqual(reader.usage, &Usage{30, 7, 7}) || len(buffer.data) != 0 {
		t.Fatalf("reader = %+v", reader)
	}
	reader.accept([]byte(`{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0}}`))
	if reader.usage != nil {
		t.Fatal("partial usage retained")
	}
	reader.accept([]byte(`{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1}}`))
	if reader.usage != nil {
		t.Fatal("invalid usage recovered")
	}
	reader.accept([]byte(`{"type":"turn.failed","error":{"message":"quota"}}`))
	if got := appendDiagnostic("stderr", reader.diagnostic); !strings.Contains(got, "stderr") || !strings.Contains(got, "quota") {
		t.Fatal(got)
	}
	reader.accept([]byte(`{"type":"error","message":"network"}`))
	if !strings.Contains(reader.diagnostic, "quota") || !strings.Contains(reader.diagnostic, "network") {
		t.Fatal(reader.diagnostic)
	}
	var warning codexEventReader
	warning.accept([]byte(`{"type":"error","message":"stream reconnected"}`))
	warning.accept([]byte(`{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}`))
	warning.accept([]byte(`{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":3,"output_tokens":2}}`))
	if warning.failed != nil || warning.answer != "answer" || !reflect.DeepEqual(warning.usage, &Usage{10, 3, 2}) || warning.diagnostic != "stream reconnected" {
		t.Fatalf("warning = %+v", warning)
	}
	var failure codexEventReader
	failure.accept([]byte(`{"type":"error","message":"quota"}`))
	failure.accept([]byte(`{"type":"turn.failed","error":{"message":"quota"}}`))
	if failure.failed == nil || failure.diagnostic != "quota" {
		t.Fatalf("failure = %+v", failure)
	}
	var overflow codexEventReader
	overflow.accept([]byte(`{"type":"turn.completed","usage":{"input_tokens":9223372036854775807,"cached_input_tokens":0,"output_tokens":1}}`))
	overflow.accept([]byte(`{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1}}`))
	if overflow.usage != nil {
		t.Fatal("overflow retained")
	}
}
