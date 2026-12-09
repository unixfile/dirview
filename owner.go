package dirview

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
)

// The reader's default address and its web address answer only the
// account that runs their server. Every account on the machine reaches
// loopback, the default address serves the user's home trees and the
// web address serves private repos read with the user's gh login, so a
// connection from another account, or one whose account cannot be told,
// gets 403. A share is meant for others and stays open. The kernel names
// each socket's owner in /proc/net/tcp; the client's socket there is the
// one whose local end is the connection's remote end.

type peerKey struct{}

// peerUID records in the connection's context which account opened c,
// or -1 when /proc cannot say.
func peerUID(ctx context.Context, c net.Conn) context.Context {
	return context.WithValue(ctx, peerKey{}, connOwner(c))
}

// connOwner is connUID; a test stands in another account.
var connOwner = connUID

// connUID is the account that owns the far end of c, a connection on
// this machine, or -1.
func connUID(c net.Conn) int {
	local, err1 := netip.ParseAddrPort(c.LocalAddr().String())
	remote, err2 := netip.ParseAddrPort(c.RemoteAddr().String())
	if err1 != nil || err2 != nil {
		return -1
	}
	local, remote = netip.AddrPortFrom(local.Addr().Unmap(), local.Port()), netip.AddrPortFrom(remote.Addr().Unmap(), remote.Port())
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, sk := range sockets(string(b)) {
			if sk.local == remote && sk.remote == local {
				return sk.uid
			}
		}
	}
	return -1
}

// ownerOnly answers 403 to a request on a connection that another
// account opened, or one whose account peerUID could not tell.
func ownerOnly(next http.Handler) http.Handler {
	uid := os.Getuid()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, ok := r.Context().Value(peerKey{}).(int); !ok || got != uid {
			http.Error(w, "This address serves only the account that runs its server.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
