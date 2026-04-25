package xhs

import "regexp"

var sensitivePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)("token"\s*:\s*")[^"]+`),
	regexp.MustCompile(`(?i)("authorization"\s*:\s*")[^"]+`),
	regexp.MustCompile(`(?i)("xsec_token"\s*:\s*")[^"]+`),
	regexp.MustCompile(`(?i)(speedTestToken=)[^"&\s]+`),
	regexp.MustCompile(`(?i)(web_session|a1|webId|gid|access-token|access_token|csrf|xsec_token|xsec_source)[=:]"?[^"&\s,}]+`),
}

func RedactSensitive(text string) string {
	out := text
	for _, pattern := range sensitivePatterns {
		out = pattern.ReplaceAllString(out, `${1}<redacted>`)
	}
	return out
}
