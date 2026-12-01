package teams

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// workflowHostSuffixes are the hosts Teams' Workflows give a webhook link: the Logic Apps address
// (<id>.<region>.logic.azure.com) and the Power Platform address the links move to
// (<id>.<n>.environment.api.powerplatform.com). A Workflow link is a URL people paste, and the app posts to it from
// inside Grafana's network, so any other host is refused.
var workflowHostSuffixes = []string{".logic.azure.com", ".environment.api.powerplatform.com"}

// CheckWorkflowURL is nil when link is an https:// URL on a Microsoft Workflow host, without credentials.
func CheckWorkflowURL(link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return errors.New("the Workflow link isn't an https:// link")
	}
	if u.User != nil {
		return errors.New("the Workflow link has a user name in it")
	}
	host := strings.ToLower(u.Hostname())
	for _, s := range workflowHostSuffixes {
		if strings.HasSuffix(host, s) {
			return nil
		}
	}
	return errors.New("the Workflow link isn't one of Teams' Workflows (a host ending in logic.azure.com or environment.api.powerplatform.com)")
}

// NewWorkflowClient is the HTTP client for Workflow links. It doesn't follow redirects. It honors HTTPS_PROXY; the
// host allow-list (CheckWorkflowURL) is the main guard, and the dial check is the second: the connection is refused
// when the address the name resolves to is in deniedPrefixes. With a proxy configured the connection goes to the proxy,
// which the operator chose and which resolves the name, so the dial check isn't applied.
func NewWorkflowClient() *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second}
	probe, _ := http.NewRequest(http.MethodPost, "https://prod-00.westeurope.logic.azure.com/", nil)
	if proxy, _ := http.ProxyFromEnvironment(probe); proxy == nil {
		d.Control = refuseDenied
	}
	return &http.Client{
		Timeout:       30 * time.Second,
		Transport:     &http.Transport{DialContext: d.DialContext, Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 10 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// deniedPrefixes are the addresses the app doesn't post to: this host, private and shared networks, link-local
// addresses (the cloud metadata endpoint is 169.254.169.254), multicast, the NAT64 range (which reaches IPv4 addresses
// through IPv6) and the Azure platform address 168.63.129.16.
var deniedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24",
		"192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/3", "168.63.129.16/32",
		"::/128", "::1/128", "64:ff9b::/96", "fc00::/7", "fe80::/10", "ff00::/8",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// refuseDenied is the dialer's Control: it sees the address after the name is resolved, just before the connection.
func refuseDenied(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if denied(host) {
		return fmt.Errorf("refusing to connect to %s", host)
	}
	return nil
}

// denied is whether the address is not one to post to (or isn't an address).
func denied(host string) bool {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return true
	}
	ip = ip.Unmap().WithZone("") // ::ffff:10.0.0.1 is 10.0.0.1, and fe80::1%eth0 is in fe80::/10 (a zone matches no prefix)
	for _, p := range deniedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
