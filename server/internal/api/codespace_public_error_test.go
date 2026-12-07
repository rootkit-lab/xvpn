package api

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCodespacePublicError(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		want string
	}{
		{nil, "não foi possível iniciar o codespace"},
		{errCodespaceProvision, "provisionador de codespace indisponível"},
		{fmt.Errorf("docker: Unable to find image 'ihuull/codespace:1.98.2' locally"), "imagem ihuull/codespace em falta"},
		{errors.New("pull access denied for ihuull/codespace"), "imagem ihuull/codespace em falta"},
		{errors.New("clone_url inválida"), "clone_url do codespace inválida"},
		{errors.New("something else"), "não foi possível iniciar o codespace"},
	}
	for _, tc := range cases {
		got := codespacePublicError(tc.err)
		if !strings.Contains(got, tc.want) && got != tc.want {
			t.Fatalf("err=%v\ngot=%q\nwant contains %q", tc.err, got, tc.want)
		}
	}
}
