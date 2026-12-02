package cli

import (
	"fmt"
	"strings"

	"mdl/internal/core"
	"mdl/internal/httpx"
)

func buildClient(o *core.Options) (*httpx.Client, error) {
	headers := make(map[string]string)
	for _, value := range o.AddHeaders {
		key, header, ok := strings.Cut(value, ":")
		if !ok {
			return nil, fmt.Errorf("invalid --add-header %q: want Key: Value", value)
		}
		headers[strings.TrimSpace(key)] = strings.TrimSpace(header)
	}
	if o.Referer != "" {
		headers["Referer"] = o.Referer
	}
	return httpx.New(httpx.Config{
		UserAgent:          o.UserAgent,
		Headers:            headers,
		MaxRetries:         o.Retries,
		Proxy:              o.Proxy,
		NoCheckCertificate: o.NoCheckCertificate,
		SourceAddress:      o.SourceAddress,
		ForceIPv4:          o.ForceIPv4,
		ForceIPv6:          o.ForceIPv6,
	})
}
