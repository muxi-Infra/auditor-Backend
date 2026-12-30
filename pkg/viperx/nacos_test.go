package viperx

import "testing"

func TestParseNacosDSNCompatibility(t *testing.T) {
	t.Setenv("NACOS_DSN", "localhost?username=test%40user&password=test%26pass&group=PROD&dataId=service.yaml")
	host, port, namespace, user, pass, group, dataID := parseNacosDSN()
	if host != "localhost" || port != 8848 || namespace != "public" ||
		user != "test@user" || pass != "test&pass" || group != "PROD" || dataID != "service.yaml" {
		t.Fatal("DSN defaults or percent decoding changed")
	}

	t.Setenv("NACOS_DSN", "127.0.0.1:18848?namespace=test-id&group=QA&dataId=test")
	host, port, namespace, _, _, group, dataID = parseNacosDSN()
	if host != "127.0.0.1" || port != 18848 || namespace != "test-id" || group != "QA" || dataID != "test" {
		t.Fatal("explicit DSN values changed")
	}
}

func TestNacosMissingGroupOrDataID(t *testing.T) {
	for _, dsn := range []string{
		"127.0.0.1:1?dataId=test",
		"127.0.0.1:1?group=QA",
	} {
		t.Setenv("NACOS_DSN", dsn)
		if _, err := getConfigFromNacos(); err == nil {
			t.Fatal("missing group/dataId must fail, not trigger v2 defaults")
		}
	}
}
