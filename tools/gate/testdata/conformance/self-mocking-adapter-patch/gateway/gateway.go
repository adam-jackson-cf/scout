package gateway

import (
	"io"
	"net/http"
)

type Gateway interface {
	Charge(cents int) error
}

var post = http.Post

type HTTP struct{ URL string }

func (h HTTP) Charge(cents int) error {
	resp, err := post(h.URL, "text/plain", nil)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}
