package provider

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestUnchangedRequest(t *testing.T) {
	b := []byte(`{"model":"g\u0070t","messages":[{"role":"user","content":"developer"}]}`)
	out, err := ReplaceByCustomSettings(b, nil)
	require.NoError(t, err)
	require.Same(t, &b[0], &out[0])
	for _, s := range []string{string(b), `{"model":"gpt"}`} {
		body := []byte(s)
		out, err = rewriteModelIfChanged(body, gjson.GetBytes(body, "model"), "gpt")
		require.NoError(t, err)
		require.Same(t, &body[0], &out[0])
	}
	for _, s := range []string{`{}`, `{"model":null}`, `{"model":1}`, `{"model":"other"}`} {
		out, err = rewriteModelIfChanged([]byte(s), gjson.Get(s, "model"), "1")
		require.NoError(t, err)
		require.JSONEq(t, `{"model":"1"}`, string(out))
	}
	out, err = convertDeveloperRoleToSystem(b)
	require.NoError(t, err)
	require.Equal(t, b, out)
	for _, role := range []string{"developer", `dev\u0065loper`} {
		out, err = convertDeveloperRoleToSystem([]byte(`{"messages":[{"role":"` + role + `","content":"hello"}]}`))
		require.NoError(t, err)
		require.Equal(t, "system", gjson.GetBytes(out, "messages.0.role").String())
	}
}

func TestDeveloperRolePrecheck(t *testing.T) {
	for _, s := range []string{`{"messages":[{"role":"user","content":"developer"}]}`, `{"tools":[{"function":{"name":"developer"}}]}`} {
		require.False(t, mayHaveDeveloperRole([]byte(s)))
	}
	for _, key := range []string{`"role"`, `"Role"`, `"r\u006fle"`} {
		b := []byte(`{"messages":[{"content":"developer","role":"user"},{` + key + ` :  "developer","content":"hi"}]}`)
		out, err := convertDeveloperRoleToSystem(b)
		require.NoError(t, err)
		require.Equal(t, "system", gjson.GetBytes(out, "messages.1.role").String())
	}
}
