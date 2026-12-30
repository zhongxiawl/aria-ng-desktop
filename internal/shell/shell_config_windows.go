//go:build windows

package shell

import (
	"net/url"
	"strconv"
	"strings"
)

// parseEndpoint 从 http://host:port/interface 解析各字段。
func parseEndpoint(endpoint string) (host string, port int, iface, proto string) {
	host = "127.0.0.1"
	port = 6800
	iface = "jsonrpc"
	proto = "http"
	if u, err := url.Parse(endpoint); err == nil {
		if u.Hostname() != "" {
			host = u.Hostname()
		}
		if p := u.Port(); p != "" {
			if v, err := strconv.Atoi(p); err == nil {
				port = v
			}
		}
		if u.Path != "" {
			iface = strings.TrimPrefix(u.Path, "/")
		}
		if u.Scheme != "" {
			proto = u.Scheme
		}
	}
	return
}
