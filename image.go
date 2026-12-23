package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const maxImageBytes = 4 << 20

// The reasons the agent sees: fixed texts, never the transport error, which
// can name addresses of this computer.
var (
	errNotPublic = errors.New("the address is not a public one")
	errScheme    = errors.New("the address is not http(s)")
	errNoHost    = errors.New("the address has no host")
	errUserinfo  = errors.New("the address carries a login or password")
	errRedirects = errors.New("more than 3 redirects")
)

var (
	sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")
	nat64Wellknown     = netip.MustParsePrefix("64:ff9b::/96")
	nat64Local         = netip.MustParsePrefix("64:ff9b:1::/48")
)

// blockedAddr: image_url must not reach this computer, its networks or the
// cloud metadata address (169.254.169.254 is link-local), also through NAT64.
// Tests replace it.
var blockedAddr = func(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	if v4, ok := nat64IPv4(a); ok && (closedAddr(v4) || ownAddr(v4)) {
		return true
	}
	return closedAddr(a) || ownAddr(a)
}

// The local-use NAT64 /48 is closed whole: it is never routed on the internet,
// and where its IPv4 part sits depends on the network.
func closedAddr(a netip.Addr) bool {
	return nat64Local.Contains(a) || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() || sharedAddressSpace.Contains(a)
}

// nat64IPv4 is the IPv4 address in the last 32 bits of a well-known NAT64 one.
func nat64IPv4(a netip.Addr) (netip.Addr, bool) {
	if !nat64Wellknown.Contains(a) {
		return netip.Addr{}, false
	}
	b := a.As16()
	return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
}

// interfaceAddrs is a variable so that tests can give this computer an address.
var interfaceAddrs = net.InterfaceAddrs

// ownAddr: an address of an interface of this computer, a public one too.
func ownAddr(a netip.Addr) bool {
	addrs, err := interfaceAddrs()
	if err != nil {
		return true
	}
	for _, addr := range addrs {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil && prefix.Addr().Unmap().WithZone("") == a {
			return true
		}
	}
	return false
}

// checkRequestURL holds for the first address and every redirect.
func checkRequestURL(u *url.URL) error {
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return errScheme
	case u.Hostname() == "":
		return errNoHost
	case u.User != nil:
		return errUserinfo
	}
	return nil
}

func newImageClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		// The check runs on the address actually connected to, after DNS.
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			addr, err := netip.ParseAddr(host)
			if err != nil || blockedAddr(addr) {
				return errNotPublic
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: 10 * time.Second,
		// No proxy from the environment: the check must see the real address.
		Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 {
				return errRedirects
			}
			return checkRequestURL(req.URL)
		},
	}
}

var imageClient = newImageClient()

// loadImage returns the bytes of the one picture given (server-behavior.md §5).
func loadImage(ctx context.Context, args solveArgs) ([]byte, *toolError) {
	var data []byte
	switch {
	case args.ImagePath != "":
		var problem *toolError
		if data, problem = readImageFile(args.ImagePath); problem != nil {
			return nil, problem
		}
	case strings.HasPrefix(args.ImageURL, "data:"):
		// Weak agents put the data: URI of the page into image_url.
		var err error
		if data, err = decodeBase64(args.ImageURL); err != nil {
			return nil, errArguments("image_url holds a data: URI that is not valid Base64. Pass the whole value as it is on the page, never shortened.")
		}
	case args.ImageURL != "":
		var problem *toolError
		if data, problem = download(ctx, args.ImageURL); problem != nil {
			return nil, problem
		}
	default:
		var err error
		if data, err = decodeBase64(args.ImageBase64); err != nil {
			return nil, errArguments("image_base64 is not valid Base64. Pass the whole value as it is on the page, never shortened, or save the picture to a file and use image_path.")
		}
	}
	if len(data) > maxImageBytes {
		return nil, apiError("image_too_large", errorContext{})
	}
	if !isPicture(data) {
		return nil, errImageFormat()
	}
	return data, nil
}

// readImageFile reads a regular file only: a named pipe or a device would
// hang the call, so neither is opened. The opened file must be the one that
// was checked; O_NONBLOCK keeps a pipe swapped in from making the open wait.
func readImageFile(name string) ([]byte, *toolError) {
	path, err := filepath.Abs(name)
	if err != nil {
		path = name
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, errImageNotFound(path)
	}
	checked, err := os.Lstat(target)
	if err != nil || !checked.Mode().IsRegular() {
		return nil, errImageNotFound(path)
	}
	file, err := os.OpenFile(target, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errImageNotFound(path)
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !opened.Mode().IsRegular() || !os.SameFile(checked, opened) {
		return nil, errImageNotFound(path)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil {
		return nil, errImageNotFound(path)
	}
	return data, nil
}

func download(ctx context.Context, address string) ([]byte, *toolError) {
	parsed, err := url.Parse(address)
	if err != nil {
		return nil, errImageDownload("the address cannot be read")
	}
	if err := checkRequestURL(parsed); err != nil {
		return nil, errImageDownload(err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, errImageDownload("the address cannot be read")
	}
	resp, err := imageClient.Do(req)
	if err != nil {
		for _, reason := range []error{errNotPublic, errScheme, errNoHost, errUserinfo, errRedirects} {
			if errors.Is(err, reason) {
				return nil, errImageDownload(reason.Error())
			}
		}
		if urlErr := (*url.Error)(nil); errors.As(err, &urlErr) && urlErr.Timeout() {
			return nil, errImageDownload("timeout")
		}
		return nil, errImageDownload("no answer from the address")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errImageDownload(fmt.Sprintf("HTTP %d", resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, errImageDownload("the download broke off")
	}
	if len(data) > maxImageBytes {
		return nil, errImageDownload("larger than allowed")
	}
	return data, nil
}

// decodeBase64 takes a data: URI as is, with spaces and line breaks.
func decodeBase64(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "data:") {
		_, payload, ok := strings.Cut(value, ",")
		if !ok {
			return nil, errors.New("data URI without data")
		}
		value = payload
	}
	value = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, value)
	if data, err := base64.StdEncoding.DecodeString(value); err == nil {
		return data, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(value, "="))
}

func isPicture(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) ||
		bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) ||
		bytes.HasPrefix(data, []byte("GIF87a")) ||
		bytes.HasPrefix(data, []byte("GIF89a"))
}
