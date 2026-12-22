package dirview

import (
	_ "embed"
	"net"
	"net/netip"
	"strings"
	"sync"
)

// tldList is IANA's list of the root zone's top-level domains, one per
// line in upper case after a # line with its version. make tlds fetches it
// again.
//
//go:embed assets/tlds.txt
var tldList string

// tlds is the set of top-level domains, in lower case, built on first use.
var tlds = sync.OnceValue(func() map[string]bool {
	set := map[string]bool{}
	for line := range strings.Lines(tldList) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			set[strings.ToLower(line)] = true
		}
	}
	return set
})

// forgeHost reports whether host, a lower-case name or address with an
// optional port as validHost accepts it, could be a forge's on the open
// internet: an address, or a name whose last label is a top-level domain.
// A path such as /robots.txt or /apple-touch-icon.png names none.
func forgeHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	host = strings.TrimSuffix(host, ".")
	return tlds()[host[strings.LastIndexByte(host, '.')+1:]]
}
