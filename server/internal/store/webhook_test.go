package store

import "testing"

func TestValidateWebhookURL(t *testing.T) {
	ok := []string{
		"https://example.com/hooks",
		"http://hooks.corp.ihuull.com/x",
		"https://10.66.66.10:8443/hook", // malha — permitido
	}
	for _, u := range ok {
		if err := ValidateWebhookURL(u); err != nil {
			t.Fatalf("%s: %v", u, err)
		}
	}
	bad := []string{
		"",
		"ftp://x.com",
		"https://localhost/h",
		"http://127.0.0.1/h",
		"http://[::1]/1",
		"http://169.254.169.254/latest/meta-data",
		"not-a-url",
	}
	for _, u := range bad {
		if err := ValidateWebhookURL(u); err == nil {
			t.Fatalf("esperava rejeitar %q", u)
		}
	}
}

func TestNormalizeWebhookEvents(t *testing.T) {
	out, err := NormalizeWebhookEvents([]string{" push ", "pull_request", "push", "release"})
	if err != nil || len(out) != 3 {
		t.Fatalf("got %v %v", out, err)
	}
	if _, err := NormalizeWebhookEvents([]string{"fork"}); err == nil {
		t.Fatal("esperava erro")
	}
	if _, err := NormalizeWebhookEvents(nil); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestWebhookSubscribes(t *testing.T) {
	if !WebhookSubscribes([]string{"push", "release"}, "push") {
		t.Fatal("push")
	}
	if WebhookSubscribes([]string{"push"}, "release") {
		t.Fatal("release")
	}
}
