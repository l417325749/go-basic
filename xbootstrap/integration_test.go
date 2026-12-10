package xbootstrap

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/l417325749/go-basic/internal/nacosconfig"
	"github.com/l417325749/go-basic/xregistry"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"gopkg.in/yaml.v3"
)

func writeIntegrationConfig(t *testing.T, cfg any) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("conf", 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("conf", "conf.yaml"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationMySQL(t *testing.T) {
	dsn := os.Getenv("GO_BASIC_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("GO_BASIC_TEST_MYSQL_DSN is unset")
	}
	writeIntegrationConfig(t, map[string]any{"mysql": map[string]any{
		"default": map[string]any{"master": dsn, "slaves": []string{dsn}, "slowThreshold": "1ns"},
	}})
	runtime, err := Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	db, ok := runtime.MySQL.Get("default")
	if !ok {
		t.Fatal("default MySQL group is missing")
	}
	var result int
	if err := db.WithContext(t.Context()).Raw("SELECT ?", 42).Scan(&result).Error; err != nil || result != 42 {
		t.Fatalf("query result = %d, error = %v", result, err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	if err := pool.Ping(); err == nil {
		t.Fatal("primary pool still open")
	}
	if err := db.Raw("SELECT 1").Scan(&result).Error; err == nil {
		t.Fatal("replica pool still open")
	}
}

func TestIntegrationNacos(t *testing.T) {
	host := os.Getenv("GO_BASIC_TEST_NACOS_HOST")
	if host == "" {
		t.Skip("GO_BASIC_TEST_NACOS_HOST is unset")
	}
	if _, err := xregistry.GetNamingClient(); err == nil {
		t.Fatal("expected missing config error before startup")
	}
	dir := t.TempDir()
	cfg := nacosconfig.Connection{
		Host: host, HTTPPort: 8848, GRPCPort: 9848,
		LogDir: filepath.Join(dir, "log"), CacheDir: filepath.Join(dir, "cache"), LogLevel: "error",
	}
	if raw := os.Getenv("GO_BASIC_TEST_NACOS_GRPC_PORT"); raw != "" {
		port, err := strconv.ParseUint(raw, 10, 16)
		if err != nil || port == 0 {
			t.Fatalf("invalid GO_BASIC_TEST_NACOS_GRPC_PORT: %q", raw)
		}
		cfg.GRPCPort = port
	}
	address := net.JoinHostPort(host, strconv.FormatUint(cfg.GRPCPort, 10))
	conn, err := net.DialTimeout("tcp", address, 2*time.Second)
	if err != nil {
		t.Fatalf("Nacos gRPC port %s: %v", address, err)
	}
	_ = conn.Close()
	remote, err := clients.NewConfigClient(cfg.ClientParam())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(remote.CloseClient)
	id := "go-basic-test-" + uuid.NewString()
	const group = "DEFAULT_GROUP"
	publish := func(content string) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for {
			ok, err := remote.PublishConfig(vo.ConfigParam{DataId: id, Group: group, Content: content, Type: "yaml"})
			if err == nil && ok {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("publish ok=%v: %v", ok, err)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	publish("version: one\n")
	t.Cleanup(func() {
		if ok, err := remote.DeleteConfig(vo.ConfigParam{DataId: id, Group: group}); err != nil || !ok {
			t.Errorf("cleanup %s ok=%v: %v", id, ok, err)
		}
	})
	writeIntegrationConfig(t, map[string]any{"nacos": map[string]any{
		"host": host, "http_port": cfg.HTTPPort, "grpc_port": cfg.GRPCPort,
		"log_dir": cfg.LogDir, "cache_dir": cfg.CacheDir, "log_level": cfg.LogLevel,
		"configs": []map[string]string{{"data_key": "test", "data_id": id, "group": group}},
	}})
	runtime, err := Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	value := func() any {
		cfg, _ := runtime.Config.Get("test").(map[string]any)
		return cfg["version"]
	}
	if value() != "one" {
		t.Fatalf("initial version = %v", value())
	}
	publish("version: two\n")
	deadline := time.Now().Add(20 * time.Second)
	for value() != "two" && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if value() != "two" {
		t.Fatalf("listener version = %v", value())
	}
	naming, err := xregistry.Open(runtime.Config.Get("nacos"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(naming.CloseClient)
	if _, err := naming.GetAllServicesInfo(vo.GetAllServiceInfoParam{GroupName: group, PageNo: 1, PageSize: 1}); err != nil {
		t.Fatal(fmt.Errorf("query Naming services: %w", err))
	}
}
