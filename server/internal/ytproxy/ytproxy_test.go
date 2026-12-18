package ytproxy

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, ok := range []string{"", "  ", "http://u:p@h.example:8080", "socks5://h:1080", "https://h"} {
		if _, err := Parse(ok); err != nil {
			t.Errorf("Parse(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"h:8080", "ftp://h", "file:///etc/passwd", "http://", "javascript:alert(1)"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}

func TestRedactHidesAddressAndLogin(t *testing.T) {
	p := "http://alice:s3cr3t@gw.proxy.example:8080"
	msg := "ProxyError: Unable to connect to proxy http://alice:s3cr3t@gw.proxy.example:8080 (user alice, host gw.proxy.example:8080, pw s3cr3t)"
	got := Redact(msg, p)
	for _, leak := range []string{"alice", "s3cr3t", "gw.proxy.example"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q still in %q", leak, got)
		}
	}
	if Redact("plain", "") != "plain" {
		t.Error("no proxy must leave the message alone")
	}
}

func TestArgs(t *testing.T) {
	if len(Args("")) != 0 {
		t.Error("args without proxy")
	}
	if a := Args("socks5://h:1"); len(a) != 2 || a[0] != "--proxy" {
		t.Errorf("args = %v", a)
	}
}
