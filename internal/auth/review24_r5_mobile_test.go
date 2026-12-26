package auth

import (
	"net/url"
	"testing"
)

func TestMobilePairingURIsIncludeConfiguredGateway(t *testing.T) {
	for _, mode := range []string{"compat", "standard", "e2ee"} {
		admin, _, _ := BuildAdminPairingURI(AdminPairingURIOptions{
			GatewayID: "  GB-1  ", PublicURL: "https://b.example.com:58943", Code: "demo", CompatMode: mode,
		})
		cli := GenerateMultiHostPairingURI(MultiHostPairingParams{GatewayID: "GB-1", PrimaryHost: "b.example.com", Port: 58943, SSL: true, Code: "demo"})
		for _, raw := range []string{admin, cli} {
			u, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if ids := u.Query()["gw"]; len(ids) != 1 || ids[0] != "GB-1" || u.Query().Get("port") != "58943" {
				t.Fatalf("%s missing gateway identity or port", mode)
			}
		}
	}
}
