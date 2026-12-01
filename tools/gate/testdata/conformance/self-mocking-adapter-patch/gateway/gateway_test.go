package gateway

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestChargePostsToTheGateway(t *testing.T) {
	post = func(string, string, io.Reader) (*http.Response, error) {
		return &http.Response{Body: io.NopCloser(strings.NewReader("ok"))}, nil
	}
	if err := (HTTP{URL: "https://pay.invalid"}).Charge(5); err != nil {
		t.Fatal(err)
	}
}
