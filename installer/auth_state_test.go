package main

import (
	"errors"
	"strings"
	"testing"
)

func TestCredentialState(t *testing.T) {
	secret := "github_pat_" + strings.Repeat("x", 40)
	for _, tc := range []struct {
		expected, actual string
		err              error
		ok               bool
	}{
		{secret, secret, nil, true}, {secret, "", nil, false}, {secret, "other", nil, false}, {secret, secret, errors.New(secret), false}, {"", "", nil, true}, {"", secret, nil, false},
	} {
		err := verifyCredentialState(tc.expected, tc.actual, tc.err)
		if (err == nil) != tc.ok || (err != nil && strings.Contains(err.Error(), secret)) {
			t.Fatal("credential verification failed")
		}
	}
	for _, tc := range []struct {
		token string
		err   error
		want  string
	}{
		{secret, nil, "저장됨"}, {"", nil, "저장되지 않음"}, {secret, errors.New(secret), "확인 실패"},
	} {
		got := tokenStorageStatus(tc.token, tc.err)
		if !strings.Contains(got, tc.want) || strings.Contains(got, secret) {
			t.Fatal("incorrect credential status")
		}
	}
}
