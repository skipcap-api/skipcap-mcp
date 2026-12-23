package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// keyShape: SkipCap API keys start with skc_. Any such string an agent passes
// (for example as a task_id) is cut out of answers and stderr. Inside a token,
// whose alphabet holds "skc_", it is not a key; after any other character it is.
var keyShape = regexp.MustCompile(`(^|[^A-Za-z0-9_\-])skc_[A-Za-z0-9_\-]{16,}`)

const redacted = "[redacted]"

func redact(text, apiKey string) string {
	if apiKey != "" {
		text = strings.ReplaceAll(text, apiKey, redacted)
	}
	return keyShape.ReplaceAllString(text, "${1}"+redacted)
}

// redactJSON redacts the decoded value of every JSON string: in the encoded
// form an escape such as \n would hide the start of a key.
func redactJSON(raw json.RawMessage, apiKey string) json.RawMessage {
	var out bytes.Buffer
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			out.WriteByte(raw[i])
			continue
		}
		end := i + 1
		for end < len(raw) && raw[end] != '"' {
			if raw[end] == '\\' {
				end++
			}
			end++
		}
		literal := raw[i:min(end+1, len(raw))]
		i = end
		var value string
		if json.Unmarshal(literal, &value) != nil {
			out.Write(literal)
			continue
		}
		clean := redact(value, apiKey)
		if clean == value {
			out.Write(literal)
			continue
		}
		encoder := json.NewEncoder(&out)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(clean)
		out.Truncate(out.Len() - 1) // Encode ends with a line break
	}
	return out.Bytes()
}
