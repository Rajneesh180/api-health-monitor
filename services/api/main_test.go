package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPI(t *testing.T) {
	m := NewMonitor(1,nil)
	h := routes(m,"fixture-token")
	request := func(method,path,body string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method,path,strings.NewReader(body))
		if auth { r.Header.Set("Authorization","Bearer fixture-token") }
		w := httptest.NewRecorder()
		h.ServeHTTP(w,r)
		return w
	}
	for _, tc := range []struct{ method,path,body string; auth bool; status int }{
		{"GET","/health","",false,200},
		{"GET","/endpoints","",false,401},
		{"GET","/events","",false,401},
		{"POST","/endpoints",`{"url":"http://127.0.0.1"}`,true,400},
		{"POST","/endpoints",`{"url":"https://example.com","unknown":1}`,true,400},
		{"POST","/endpoints",`{"url":"https://example.com"} {}`,true,400},
		{"POST","/endpoints",`{"url":"https://example.com"}`,true,201},
		{"POST","/endpoints",`{"url":"https://example.com"}`,true,400},
		{"GET","/endpoints/1","",true,200},
		{"DELETE","/endpoints/1","",true,204},
		{"GET","/endpoints/1","",true,404},
	} {
		if w := request(tc.method,tc.path,tc.body,tc.auth); w.Code != tc.status { t.Fatalf("%s %s: got %d want %d: %s",tc.method,tc.path,w.Code,tc.status,w.Body.String()) }
	}
}
