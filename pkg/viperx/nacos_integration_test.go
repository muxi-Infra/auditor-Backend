package viperx

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

// TestNacosConfigIntegration exercises the application's actual config reader
// against an isolated local Nacos server (2.5.x or 3.x). It never starts
// the application or reaches any configured external service.
func TestNacosConfigIntegration(t *testing.T) {
	addr := os.Getenv("NACOS_TEST_ADDR")
	if addr == "" {
		t.Skip("set NACOS_TEST_ADDR and NACOS_TEST_NAMESPACE to run")
	}
	host, portText, err := net.SplitHostPort(addr)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("NACOS_TEST_ADDR must be an isolated loopback IP:port")
	}
	port, err := strconv.ParseUint(portText, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ns := os.Getenv("NACOS_TEST_NAMESPACE")
	if ns == "" || ns == "public" {
		t.Fatal("NACOS_TEST_NAMESPACE must be a dedicated non-public test namespace")
	}
	user, pass := os.Getenv("NACOS_TEST_USERNAME"), os.Getenv("NACOS_TEST_PASSWORD")
	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldwd); err != nil {
			t.Error(err)
		}
	})

	localPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(localPath, []byte("migration:\n  marker: local\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readMarker := func() string {
		return NewVipperSettingFromNacos(localPath).GetString("migration.marker")
	}

	group := fmt.Sprintf("sdk-migration-auditor-%d", time.Now().UnixNano())
	dataID := "config.yaml"
	content := "migration:\n  marker: remote\n"
	setDSN := func(namespace, g, id string) {
		q := url.Values{"namespace": {namespace}, "group": {g}, "dataId": {id}, "username": {user}, "password": {pass}}
		t.Setenv("NACOS_DSN", addr+"?"+q.Encode())
	}

	// Publish only uniquely named fixtures and clean them up after each test.
	// A fixture in a non-public namespace must be read from exactly that
	// namespace, group and data ID.
	publisher, err := clients.NewConfigClient(vo.NacosClientParam{
		ClientConfig: &constant.ClientConfig{
			NamespaceId: ns, Username: user, Password: pass, TimeoutMs: 5000,
			NotLoadCacheAtStart: true, DisableUseSnapShot: true,
			CacheDir: t.TempDir(), LogDir: t.TempDir(),
		},
		ServerConfigs: []constant.ServerConfig{{IpAddr: host, Port: port, Scheme: "http"}},
	})
	if err != nil {
		t.Fatalf("publisher: %v", err)
	}
	t.Cleanup(publisher.CloseClient)
	param := vo.ConfigParam{Group: group, DataId: dataID, Content: content, Type: "yaml"}
	ok, err := publisher.PublishConfig(param)
	if err != nil || !ok {
		t.Fatalf("publish fixture: ok=%v, err=%v", ok, err)
	}
	t.Cleanup(func() {
		if ok, err := publisher.DeleteConfig(param); err != nil || !ok {
			t.Errorf("delete fixture: ok=%v, err=%v", ok, err)
		}
	})

	setDSN(ns, group, dataID)
	got, err := getConfigFromNacos()
	if err != nil || got != content {
		t.Fatalf("remote fixture not read: %v", err)
	}
	if got := readMarker(); got != "remote" {
		t.Fatalf("application did not decode remote config: %q", got)
	}

	for _, tt := range []struct{ namespace, group, id string }{
		{ns, group + "-wrong", dataID}, {ns, group, "missing.yaml"},
		{"public", group, dataID}, {ns, "", dataID},
	} {
		setDSN(tt.namespace, tt.group, tt.id)
		if _, err := getConfigFromNacos(); err == nil {
			t.Fatal("unexpected successful read for wrong namespace/group/dataId")
		}
	}

	// Absent remote config must use the application's documented local fallback,
	// rather than returning a silently empty config.
	setDSN(ns, group, "missing.yaml")
	if got := readMarker(); got != "local" {
		t.Fatalf("local fallback not decoded: %q", got)
	}

	// Ensure public namespace semantics remain compatible with explicit
	// namespace=public and with the DSN's omitted namespace default.
	publicClient, err := clients.NewConfigClient(vo.NacosClientParam{
		ClientConfig: &constant.ClientConfig{
			Username: user, Password: pass, TimeoutMs: 5000,
			NotLoadCacheAtStart: true, DisableUseSnapShot: true,
			CacheDir: t.TempDir(), LogDir: t.TempDir(),
		},
		ServerConfigs: []constant.ServerConfig{{IpAddr: host, Port: port, Scheme: "http"}},
	})
	if err != nil {
		t.Fatalf("public publisher: %v", err)
	}
	t.Cleanup(publicClient.CloseClient)
	ok, err = publicClient.PublishConfig(param)
	if err != nil || !ok {
		t.Fatalf("publish public fixture: ok=%v, err=%v", ok, err)
	}
	t.Cleanup(func() {
		if ok, err := publicClient.DeleteConfig(param); err != nil || !ok {
			t.Errorf("delete public fixture: ok=%v, err=%v", ok, err)
		}
	})
	for _, namespace := range []string{"public", ""} {
		setDSN(namespace, group, dataID)
		if got, err := getConfigFromNacos(); err != nil || got != content {
			t.Fatalf("public default compatibility: %v", err)
		}
	}
}
