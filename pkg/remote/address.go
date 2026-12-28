package remote

import (
	"net"
	"strconv"
	"strings"
)

// BareHost returns host without the brackets of an IPv6 literal.
func BareHost(host string) string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host[1 : len(host)-1]
	}

	return host
}

// HostPort joins host and port; an IPv6 literal gets brackets.
func HostPort(host string, port int) string {
	return net.JoinHostPort(BareHost(host), strconv.Itoa(port))
}

// URLHost returns the authority part of a remote URL. Port 0 is left out.
func URLHost(host string, port int) string {
	if port != 0 {
		return HostPort(host, port)
	}

	if bare := BareHost(host); strings.Contains(bare, ":") {
		return "[" + bare + "]"
	}

	return host
}
