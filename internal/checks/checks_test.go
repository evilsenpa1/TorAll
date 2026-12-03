package checks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckTor(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "tor", body: `{"IsTor":true,"IP":"1.2.3.4"}`, wantErr: false},
		{name: "not tor", body: `{"IsTor":false,"IP":"1.2.3.4"}`, wantErr: true},
		{name: "bad json", body: `not json`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			c := &Checker{URL: srv.URL, Client: srv.Client()}
			err := c.checkTor(context.Background())
			if (err != nil) != tt.wantErr {
				t.Fatalf("checkTor() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
