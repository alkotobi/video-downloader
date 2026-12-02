package httpx

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const netscapeHeader = "# Netscape HTTP Cookie File"

// ParseNetscape reads a Netscape cookie file, including #HttpOnly_ lines.
// It returns an error with the line number for malformed records.
func ParseNetscape(r io.Reader) ([]*http.Cookie, error) {
	var cookies []*http.Cookie
	scanner := bufio.NewScanner(r)
	line := 0
	for scanner.Scan() {
		line++
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) < 7 || strings.HasPrefix(fields[0], "#") && !strings.HasPrefix(fields[0], "#HttpOnly_") {
			continue
		}
		httpOnly := strings.HasPrefix(fields[0], "#HttpOnly_")
		if httpOnly {
			fields[0] = strings.TrimPrefix(fields[0], "#HttpOnly_")
		}
		expiry, err := strconv.ParseInt(fields[4], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("cookie line %d: invalid expiry %q: %w", line, fields[4], err)
		}
		secure := strings.EqualFold(fields[3], "TRUE")
		cookies = append(cookies, &http.Cookie{
			Name:     fields[5],
			Value:    fields[6],
			Path:     fields[2],
			Domain:   fields[0],
			Secure:   secure,
			HttpOnly: httpOnly,
			Expires:  time.Unix(expiry, 0).UTC(),
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read cookie file: %w", err)
	}
	return cookies, nil
}

// WriteNetscape writes cookies in Netscape format with header and 0600-equivalent
// permissions left to the caller (the file is opened by internal/config).
func WriteNetscape(w io.Writer, cookies []*http.Cookie) error {
	if _, err := io.WriteString(w, netscapeHeader+"\n"); err != nil {
		return fmt.Errorf("write cookie header: %w", err)
	}
	for _, c := range cookies {
		prefix := ""
		if c.HttpOnly {
			prefix = "#HttpOnly_"
		}
		secure, includeSubdomains := "FALSE", "TRUE"
		if c.Secure {
			secure = "TRUE"
		}
		if !strings.HasPrefix(c.Domain, ".") {
			includeSubdomains = "FALSE"
		}
		expiry := c.Expires.Unix()
		if expiry < 0 {
			expiry = 0
		}
		line := fmt.Sprintf("%s%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			prefix, c.Domain, includeSubdomains, c.Path, secure, expiry, c.Name, c.Value)
		if _, err := io.WriteString(w, line); err != nil {
			return fmt.Errorf("write cookie %q: %w", c.Name, err)
		}
	}
	return nil
}
