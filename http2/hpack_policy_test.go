package http2

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"testing"

	http "github.com/bogdanfinn/fhttp"
	"github.com/bogdanfinn/fhttp/http2/hpack"
)

// requestHeaderBlocks sends n requests for /api/all over one connection and
// returns the header blocks that the server received.
func requestHeaderBlocks(t *testing.T, policy hpack.Policy, n int, settings ...Setting) [][]byte {
	t.Helper()
	ct := newClientTester(t)
	ct.tr.HPACKPolicy = policy
	var blocks [][]byte
	ct.client = func() error {
		for i := 0; i < n; i++ {
			req, _ := http.NewRequest("GET", "https://dummy.tld/api/all", nil)
			res, err := ct.tr.RoundTrip(req)
			if err != nil {
				return fmt.Errorf("RoundTrip %d: %v", i, err)
			}
			res.Body.Close()
		}
		return nil
	}
	ct.server = func() error {
		ct.greet(settings...)
		var buf bytes.Buffer
		enc := hpack.NewEncoder(&buf)
		for len(blocks) < n {
			hf, err := ct.firstHeaders()
			if err != nil {
				return err
			}
			blocks = append(blocks, append([]byte(nil), hf.HeaderBlockFragment()...))
			buf.Reset()
			enc.WriteField(hpack.HeaderField{Name: ":status", Value: "204"})
			ct.fr.WriteHeaders(HeadersFrameParam{
				StreamID:      hf.StreamID,
				EndHeaders:    true,
				EndStream:     true,
				BlockFragment: buf.Bytes(),
			})
		}
		return nil
	}
	ct.run()
	return blocks
}

func TestTransportHPACKPolicy(t *testing.T) {
	chromePath, _ := hex.DecodeString("048660759981d147")
	goPath, _ := hex.DecodeString("458660759981d147")
	for _, tt := range []struct {
		name         string
		policy       hpack.Policy
		path         []byte
		pathRepeated bool
	}{
		{"default", 0, chromePath, true},
		{"chrome", hpack.PolicyChrome, chromePath, true},
		{"go", hpack.PolicyGo, goPath, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			blocks := requestHeaderBlocks(t, tt.policy, 2)
			if !bytes.Contains(blocks[0], tt.path) {
				t.Errorf("first request %x does not contain :path as %x", blocks[0], tt.path)
			}
			if got := bytes.Contains(blocks[1], tt.path); got != tt.pathRepeated {
				t.Errorf("second request %x: :path sent in full = %v, want %v", blocks[1], got, tt.pathRepeated)
			}
		})
	}
}
