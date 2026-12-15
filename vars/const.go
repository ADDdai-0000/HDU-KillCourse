package vars

import "github.com/corpix/uarand"

// Version 当前版本
const Version = "v1.4.9"

// DefaultUserAgent returns a randomly selected browser User-Agent.
func DefaultUserAgent() string {
	return uarand.GetRandom()
}
