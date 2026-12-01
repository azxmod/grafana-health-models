package changes

import "testing"

func TestChannelID(t *testing.T) {
	const id = "19:0123456789abcdef0123456789abcdef@thread.tacv2"
	for in, want := range map[string]string{
		id:             id,
		" " + id + " ": id,
		"https://teams.microsoft.com/l/channel/19%3A0123456789abcdef0123456789abcdef%40thread.tacv2/Alerts?groupId=1&tenantId=2": id,
		"https://teams.cloud.microsoft/l/channel/19%3A0123456789abcdef0123456789abcdef%40thread.tacv2/Alerts":                    id,
		"HTTPS://Teams.Microsoft.com/l/channel/19%3A0123456789abcdef0123456789abcdef%40thread.tacv2/Alerts":                      id,
		"": "",
	} {
		got, err := channelID(in)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"hello", "19:abc", "https://example.com/l/channel/19%3Aa%40thread.tacv2/x", "https://teams.microsoft.com/l/team/19%3Aa%40thread.tacv2/x", "19:a@thread.other"} {
		if got, err := channelID(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}
