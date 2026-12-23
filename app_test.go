package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/signoredellarete/bashes/internal/application"
	"github.com/signoredellarete/bashes/internal/domain"
	"github.com/signoredellarete/bashes/internal/remotessh"
	"github.com/signoredellarete/bashes/internal/sshtunnel"
	"github.com/signoredellarete/bashes/internal/termsession"
	"github.com/signoredellarete/bashes/internal/transfer"
	"github.com/signoredellarete/bashes/internal/webappruntime"
	"golang.org/x/crypto/ssh"
)

func TestSSHOutputEventEncodesRawBytes(t *testing.T) {
	raw := []byte{0xe2, 0x82}

	event := sshOutputEvent("session-1", raw)
	if event.SessionID != "session-1" {
		t.Fatalf("SessionID = %q, want session-1", event.SessionID)
	}
	if event.Data != "" {
		t.Fatalf("Data = %q, want empty legacy string field", event.Data)
	}

	decoded, err := base64.StdEncoding.DecodeString(event.Bytes)
	if err != nil {
		t.Fatalf("DecodeString() error = %v", err)
	}
	if !bytes.Equal(decoded, raw) {
		t.Fatalf("decoded bytes = %v, want %v", decoded, raw)
	}
}

func TestInstallSSHKeyCommandGroupsConditionalAppend(t *testing.T) {
	key := "ssh-rsa AAAA'test"
	command := installSSHKeyCommand(key)

	if strings.Contains(command, "&& grep -qxF") {
		t.Fatalf("install command has ungrouped append branch: %s", command)
	}
	if !strings.Contains(command, "&& { grep -qxF ") || !strings.HasSuffix(command, "; }") {
		t.Fatalf("install command does not group grep/append branch: %s", command)
	}
	if strings.Count(command, shellQuote(key)) != 2 {
		t.Fatalf("install command should quote key exactly twice: %s", command)
	}
	if !strings.Contains(command, "touch ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && {") {
		t.Fatalf("install command does not set authorized_keys permissions before append: %s", command)
	}
}

func TestApplyAuthPreferenceUsesStoredKey(t *testing.T) {
	resource := domain.Endpoint{
		ID:       "host-1",
		Hostname: "server-01",
		IP:       "10.0.0.10",
		Port:     22,
		User:     "root",
		Auth: &domain.Auth{
			Method:  domain.AuthMethodKey,
			KeyName: "bashes-main",
		},
	}

	input := applyAuthPreference(resource, SSHSessionInput{ResourceID: resource.ID})
	if input.KeyName != "bashes-main" {
		t.Fatalf("KeyName = %q, want stored key", input.KeyName)
	}
	if input.TrustHostKey {
		t.Fatal("TrustHostKey = true, insecure bypass must not come from stored auth")
	}
}

func TestApplyAuthPreferenceDoesNotOverrideExplicitAuth(t *testing.T) {
	resource := domain.Endpoint{
		ID:       "host-1",
		Hostname: "server-01",
		IP:       "10.0.0.10",
		Port:     22,
		User:     "root",
		Auth: &domain.Auth{
			Method:  domain.AuthMethodKey,
			KeyName: "bashes-main",
		},
	}

	input := applyAuthPreference(resource, SSHSessionInput{
		ResourceID: resource.ID,
		Password:   "secret",
	})
	if input.KeyName != "" {
		t.Fatalf("KeyName = %q, want explicit password to keep key empty", input.KeyName)
	}
}

func TestAuthPreferenceFromSessionInput(t *testing.T) {
	auth := authPreferenceFromSessionInput(SSHSessionInput{
		KeyName:      "bashes-main",
		TrustHostKey: true,
	})
	if auth == nil || auth.Method != domain.AuthMethodKey || auth.KeyName != "bashes-main" {
		t.Fatalf("Auth preference from key input = %+v", auth)
	}

	auth = authPreferenceFromSessionInput(SSHSessionInput{Password: "secret"})
	if auth == nil || auth.Method != domain.AuthMethodPassword {
		t.Fatalf("Auth preference from password input = %+v", auth)
	}

	auth = authPreferenceFromSessionInput(SSHSessionInput{
		KeyName:        "bashes-main",
		PrivateKeyPath: "/home/user/.ssh/id_ed25519",
	})
	if auth == nil || auth.Method != domain.AuthMethodPath || auth.PrivateKeyPath != "/home/user/.ssh/id_ed25519" {
		t.Fatalf("Auth preference with path and key input = %+v, want path preference", auth)
	}
}

func TestResolveSessionKeyPathUsesAppDataDirectory(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "portable", "hosts.json"))

	input := app.resolveSessionKeyPath(SSHSessionInput{KeyName: "bashes-main"})
	want := filepath.Join(filepath.Dir(app.dataPath), "keys", "bashes-main")
	if input.PrivateKeyPath != want {
		t.Fatalf("PrivateKeyPath = %q, want %q", input.PrivateKeyPath, want)
	}
	if input.KeyName != "bashes-main" {
		t.Fatalf("KeyName = %q, want original key name preserved", input.KeyName)
	}
}

func TestAuthMethodsRejectsUnresolvedKeyName(t *testing.T) {
	_, _, err := authMethods(SSHSessionInput{KeyName: "bashes-main"})
	if err == nil {
		t.Fatal("authMethods() error = nil, want unresolved key error")
	}
	if got := err.Error(); got != `ssh key "bashes-main" was not resolved to a private key path` {
		t.Fatalf("authMethods() error = %q", got)
	}
}

func TestDialResourceAuthenticatesWithSystemAndExplicitKeys(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	privateBlock, err := ssh.MarshalPrivateKey(privateKey, "bashes auth integration test")
	if err != nil {
		t.Fatalf("MarshalPrivateKey() error = %v", err)
	}
	privatePEM := pem.EncodeToMemory(privateBlock)
	userKey, err := ssh.NewPublicKey(publicKey)
	if err != nil {
		t.Fatalf("NewPublicKey() error = %v", err)
	}

	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(.ssh) error = %v", err)
	}
	privatePath := filepath.Join(sshDir, "id_ed25519")
	if err := os.WriteFile(privatePath, privatePEM, 0o600); err != nil {
		t.Fatalf("WriteFile(private key) error = %v", err)
	}
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", "")

	app := NewApp(filepath.Join(t.TempDir(), "hosts.json"))
	tests := []struct {
		name  string
		input SSHSessionInput
	}{
		{name: "system default", input: SSHSessionInput{TrustHostKey: true}},
		{name: "explicit path", input: SSHSessionInput{PrivateKeyPath: privatePath, TrustHostKey: true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host, port, wait := startPublicKeyTestServer(t, userKey)
			resource := domain.Endpoint{ID: "host-1", Hostname: host, IP: host, Port: port, User: "test"}
			client, err := app.dialResource(resource, test.input, 3*time.Second)
			if err != nil {
				t.Fatalf("dialResource() error = %v", err)
			}
			_ = client.Close()
			if err := wait(); err != nil {
				t.Fatalf("SSH server error = %v", err)
			}
		})
	}
}

func TestPluginOnDemandWithoutTerminal(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "plugin test")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "key")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	app := NewApp(filepath.Join(dir, "hosts.json"))
	ip, port, wait := startPublicKeyTestServer(t, key, func(c ssh.NewChannel) {
		ch, requests, err := c.Accept()
		if err != nil {
			return
		}
		defer ch.Close()
		req := <-requests
		if req == nil {
			return
		}
		valid := req.Type == "subsystem" && bytes.Equal(req.Payload, ssh.Marshal(struct{ Name string }{"sftp"}))
		req.Reply(valid, nil)
		if valid {
			io.Copy(ch, ch)
		}
	})
	input := applicationEndpoint("plugin", ip)
	input.Port = port
	host, err := app.AddHost(input)
	if err != nil {
		t.Fatal(err)
	}
	auth := SSHSessionInput{ResourceID: host.ID, PrivateKeyPath: path, AcceptHostKey: true}
	if _, _, err := app.pluginSFTP("existing", "", auth); err == nil {
		t.Fatal("existing mode must not dial")
	}
	params, closeChannel, err := app.pluginSFTP("on-demand", "", auth)
	if err != nil {
		t.Fatal(err)
	}
	defer closeChannel()
	if len(params) != 2 || len(app.sessions.IDsForResource(host.ID)) != 0 {
		t.Fatal("unexpected plugin payload or shell")
	}
	conn, err := net.DialTimeout("tcp", params["address"], time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	io.WriteString(conn, params["token"]+"OK")
	var reply [2]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil || string(reply[:]) != "OK" {
		t.Fatalf("SFTP bridge: %v %q", err, reply)
	}
	closeChannel()
	if err := wait(); err != nil {
		t.Fatal(err)
	}
}

func startPublicKeyTestServer(t *testing.T, acceptedKey ssh.PublicKey, handlers ...func(ssh.NewChannel)) (string, int, func() error) {
	t.Helper()
	_, hostPrivateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey(host) error = %v", err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPrivateKey)
	if err != nil {
		t.Fatalf("NewSignerFromKey(host) error = %v", err)
	}

	config := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(key.Marshal(), acceptedKey.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unexpected public key")
		},
	}
	config.AddHostKey(hostSigner)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		listener.Close()
		t.Fatalf("SplitHostPort() error = %v", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		listener.Close()
		t.Fatalf("Atoi(port) error = %v", err)
	}

	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		serverConn, channels, requests, err := ssh.NewServerConn(conn, config)
		if err != nil {
			done <- err
			return
		}
		go ssh.DiscardRequests(requests)
		go func() {
			for channel := range channels {
				if len(handlers) > 0 {
					go handlers[0](channel)
					continue
				}
				_ = channel.Reject(ssh.UnknownChannelType, "test server does not accept channels")
			}
		}()
		_ = serverConn.Wait()
		done <- nil
	}()

	return host, port, func() error {
		_ = listener.Close()
		select {
		case err := <-done:
			return err
		case <-time.After(3 * time.Second):
			return fmt.Errorf("timed out waiting for SSH test server")
		}
	}
}

func TestHostKeyPolicyUsesSavedFingerprint(t *testing.T) {
	var accepted string
	policy := hostKeyPolicy(domain.Endpoint{HostKeyFingerprint: "SHA256:known"}, SSHSessionInput{}, &accepted)
	if policy.InsecureIgnoreHostKey {
		t.Fatal("InsecureIgnoreHostKey = true, want fingerprint verification")
	}
	if policy.ExpectedFingerprint != "SHA256:known" {
		t.Fatalf("ExpectedFingerprint = %q, want saved fingerprint", policy.ExpectedFingerprint)
	}
	if policy.AcceptNewHostKey {
		t.Fatal("AcceptNewHostKey = true, want false")
	}
}

func TestHostKeyPolicyAcceptsNewKeyWhenRequested(t *testing.T) {
	var accepted string
	policy := hostKeyPolicy(domain.Endpoint{}, SSHSessionInput{AcceptHostKey: true}, &accepted)
	if !policy.AcceptNewHostKey {
		t.Fatal("AcceptNewHostKey = false, want true")
	}
	if policy.AcceptedFingerprint == nil {
		t.Fatal("AcceptedFingerprint = nil")
	}
}

func TestHostKeyPolicyAcceptsChangedKeyOnlyWhenRequested(t *testing.T) {
	var accepted string
	policy := hostKeyPolicy(
		domain.Endpoint{HostKeyFingerprint: "SHA256:old"},
		SSHSessionInput{ReplaceHostKey: true},
		&accepted,
	)
	if !policy.AcceptChangedHostKey {
		t.Fatal("AcceptChangedHostKey = false, want true")
	}
	if policy.AcceptNewHostKey {
		t.Fatal("AcceptNewHostKey = true, want false")
	}
	if policy.AcceptedFingerprint == nil {
		t.Fatal("AcceptedFingerprint = nil")
	}
}

func TestGenerateSSHKeyUsesNextDefaultName(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))

	first, err := app.GenerateSSHKey(GenerateSSHKeyInput{})
	if err != nil {
		t.Fatalf("GenerateSSHKey(first) error = %v", err)
	}
	second, err := app.GenerateSSHKey(GenerateSSHKeyInput{})
	if err != nil {
		t.Fatalf("GenerateSSHKey(second) error = %v", err)
	}

	if first.Name != "bashes" {
		t.Fatalf("first key name = %q, want bashes", first.Name)
	}
	if second.Name != "bashes-2" {
		t.Fatalf("second key name = %q, want bashes-2", second.Name)
	}
	if _, err := os.Stat(first.PrivateKey); err != nil {
		t.Fatalf("first private key missing: %v", err)
	}
	if _, err := os.Stat(second.PrivateKey); err != nil {
		t.Fatalf("second private key missing: %v", err)
	}
}

func TestDeleteSSHKeyRemovesManagedPair(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))
	key, err := app.GenerateSSHKey(GenerateSSHKeyInput{Name: "temporary"})
	if err != nil {
		t.Fatalf("GenerateSSHKey() error = %v", err)
	}

	if err := app.DeleteSSHKey(key.Name); err != nil {
		t.Fatalf("DeleteSSHKey() error = %v", err)
	}
	for _, path := range []string{key.PrivateKey, key.PublicKey} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("managed key file %q still exists: %v", path, err)
		}
	}
}

func TestDeleteSSHKeyRejectsNamesOutsideManagedDirectory(t *testing.T) {
	root := t.TempDir()
	app := NewApp(filepath.Join(root, "data", "hosts.json"))
	externalPath := filepath.Join(root, "external-key")
	if err := os.WriteFile(externalPath, []byte("keep"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := app.DeleteSSHKey("../external-key"); err == nil {
		t.Fatal("DeleteSSHKey() error = nil, want invalid name error")
	}
	if data, err := os.ReadFile(externalPath); err != nil || string(data) != "keep" {
		t.Fatalf("external key changed: data=%q error=%v", data, err)
	}
}

func TestImportSSHKeyPairUsesNextDefaultName(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))
	privateKey, publicKey := testSSHKeyPairText(t)

	first, err := app.ImportSSHKeyPair(ImportSSHKeyPairInput{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
	})
	if err != nil {
		t.Fatalf("ImportSSHKeyPair(first) error = %v", err)
	}
	second, err := app.ImportSSHKeyPair(ImportSSHKeyPairInput{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
	})
	if err != nil {
		t.Fatalf("ImportSSHKeyPair(second) error = %v", err)
	}

	if first.Name != "imported-key" {
		t.Fatalf("first key name = %q, want imported-key", first.Name)
	}
	if second.Name != "imported-key-2" {
		t.Fatalf("second key name = %q, want imported-key-2", second.Name)
	}
	storedPrivateKey, err := app.ReadSSHPrivateKey(first.Name)
	if err != nil {
		t.Fatalf("ReadSSHPrivateKey() error = %v", err)
	}
	if strings.TrimSpace(storedPrivateKey) != strings.TrimSpace(privateKey) {
		t.Fatal("stored private key differs from imported private key")
	}
}

func TestImportSSHKeyPairRejectsMismatchedPair(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))
	privateKey, _ := testSSHKeyPairText(t)
	_, otherPublicKey := testSSHKeyPairText(t)

	_, err := app.ImportSSHKeyPair(ImportSSHKeyPairInput{
		PrivateKey: privateKey,
		PublicKey:  otherPublicKey,
	})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("ImportSSHKeyPair() error = %v, want key mismatch", err)
	}
	if _, statErr := os.Stat(filepath.Join(app.keysDir(), "imported-key")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("mismatched private key was written: %v", statErr)
	}
}

func testSSHKeyPairText(t *testing.T) (string, string) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	privateBlock, err := ssh.MarshalPrivateKey(privateKey, "bashes-test")
	if err != nil {
		t.Fatalf("MarshalPrivateKey() error = %v", err)
	}
	sshPublicKey, err := ssh.NewPublicKey(publicKey)
	if err != nil {
		t.Fatalf("NewPublicKey() error = %v", err)
	}
	return string(pem.EncodeToMemory(privateBlock)), string(ssh.MarshalAuthorizedKey(sshPublicKey))
}

func TestWriteSSHKeyPairAtomicDoesNotOverwriteExistingKey(t *testing.T) {
	dir := t.TempDir()
	privatePath := filepath.Join(dir, "existing")
	publicPath := privatePath + ".pub"
	if err := os.WriteFile(privatePath, []byte("original"), 0o600); err != nil {
		t.Fatalf("WriteFile(existing) error = %v", err)
	}

	err := writeSSHKeyPairAtomic(privatePath, []byte("replacement"), publicPath, []byte("public"))
	if err == nil {
		t.Fatal("writeSSHKeyPairAtomic() error = nil, want existing key error")
	}
	data, err := os.ReadFile(privatePath)
	if err != nil {
		t.Fatalf("ReadFile(existing) error = %v", err)
	}
	if string(data) != "original" {
		t.Fatalf("existing private key = %q, want unchanged content", data)
	}
	if _, err := os.Stat(publicPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("public key unexpectedly created: %v", err)
	}
}

func TestPublishSSHKeyFileFallsBackWithoutHardLinks(t *testing.T) {
	dir := t.TempDir()
	tempPath := filepath.Join(dir, "temporary")
	path := filepath.Join(dir, "private-key")
	data := []byte("private key data")
	linkUnsupported := func(string, string) error {
		return errors.New("request is not supported")
	}

	if err := publishSSHKeyFileWithLink(tempPath, path, data, 0o600, linkUnsupported); err != nil {
		t.Fatalf("publishSSHKeyFileWithLink() error = %v", err)
	}
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !bytes.Equal(stored, data) {
		t.Fatalf("stored data = %q, want %q", stored, data)
	}

	err = publishSSHKeyFileWithLink(tempPath, path, []byte("replacement"), 0o600, linkUnsupported)
	if err == nil {
		t.Fatal("second publish error = nil, want existing file error")
	}
	stored, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(existing) error = %v", err)
	}
	if !bytes.Equal(stored, data) {
		t.Fatalf("existing data = %q, want unchanged %q", stored, data)
	}
}

func TestListSystemSSHKeysIncludesDefaultSSHDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(.ssh) error = %v", err)
	}
	privatePath := filepath.Join(sshDir, "id_ed25519")
	publicPath := privatePath + ".pub"
	if err := os.WriteFile(privatePath, []byte("private"), 0o600); err != nil {
		t.Fatalf("WriteFile(private) error = %v", err)
	}
	if err := os.WriteFile(publicPath, []byte("ssh-ed25519 test"), 0o644); err != nil {
		t.Fatalf("WriteFile(public) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte("ignored"), 0o644); err != nil {
		t.Fatalf("WriteFile(known_hosts) error = %v", err)
	}

	keys, err := listSystemSSHKeys()
	if err != nil {
		t.Fatalf("listSystemSSHKeys() error = %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("len(keys) = %d, want 1: %+v", len(keys), keys)
	}
	if keys[0].Source != "system" || keys[0].Name != "id_ed25519" || keys[0].PrivateKey != privatePath || keys[0].PublicKey != publicPath {
		t.Fatalf("system key = %+v, want id_ed25519 paths", keys[0])
	}
}

func TestListSSHKeysIncludesCustomDirectorySetting(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))
	customDir := filepath.Join(t.TempDir(), "mobaxterm-keys")
	if err := os.MkdirAll(customDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(custom keys) error = %v", err)
	}
	privatePath := filepath.Join(customDir, "moba.ppk")
	publicPath := privatePath + ".pub"
	if err := os.WriteFile(privatePath, []byte("private"), 0o600); err != nil {
		t.Fatalf("WriteFile(private) error = %v", err)
	}
	if err := os.WriteFile(publicPath, []byte("ssh-rsa test"), 0o644); err != nil {
		t.Fatalf("WriteFile(public) error = %v", err)
	}
	if _, err := app.SaveSSHKeySettings(SSHKeySettings{CustomDirectory: customDir}); err != nil {
		t.Fatalf("SaveSSHKeySettings() error = %v", err)
	}

	keys, err := app.ListSSHKeys()
	if err != nil {
		t.Fatalf("ListSSHKeys() error = %v", err)
	}
	var found *SSHKeyInfo
	for i := range keys {
		if keys[i].PrivateKey == privatePath {
			found = &keys[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("custom key %q not found in %+v", privatePath, keys)
	}
	if found.Source != "custom" || found.Name != "moba.ppk" || found.PublicKey != publicPath {
		t.Fatalf("custom key = %+v, want custom source and paths", *found)
	}
}

func TestSettingsUpdatesPreserveSSHAndBrowserPreferences(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))
	keysDir := t.TempDir()
	browserPath := filepath.Join(t.TempDir(), "browser")
	if err := os.WriteFile(browserPath, []byte("binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveWebAppBrowserSettings(WebAppBrowserSettings{
		PreferredBrowserID: "firefox",
		CustomBrowserPath:  browserPath,
	}); err != nil {
		t.Fatalf("SaveWebAppBrowserSettings() error = %v", err)
	}
	if _, err := app.SaveSSHKeySettings(SSHKeySettings{CustomDirectory: keysDir}); err != nil {
		t.Fatalf("SaveSSHKeySettings() error = %v", err)
	}
	browser, err := app.GetWebAppBrowserSettings()
	if err != nil {
		t.Fatalf("GetWebAppBrowserSettings() error = %v", err)
	}
	if browser.PreferredBrowserID != "firefox" || browser.CustomBrowserPath != browserPath {
		t.Fatalf("Browser settings were overwritten: %+v", browser)
	}
	keys, err := app.GetSSHKeySettings()
	if err != nil {
		t.Fatalf("GetSSHKeySettings() error = %v", err)
	}
	if keys.CustomDirectory != keysDir {
		t.Fatalf("SSH settings = %+v, want %q", keys, keysDir)
	}
}

func TestGetSSHKeyInventoryDescribesManagedAndCustomSources(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))
	if _, err := app.GenerateSSHKey(GenerateSSHKeyInput{Name: "managed"}); err != nil {
		t.Fatalf("GenerateSSHKey() error = %v", err)
	}
	customDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(customDir, "id_custom"), []byte("private"), 0o600); err != nil {
		t.Fatalf("WriteFile(private) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(customDir, "id_custom.pub"), []byte("ssh-ed25519 test"), 0o644); err != nil {
		t.Fatalf("WriteFile(public) error = %v", err)
	}
	if _, err := app.SaveSSHKeySettings(SSHKeySettings{CustomDirectory: customDir}); err != nil {
		t.Fatalf("SaveSSHKeySettings() error = %v", err)
	}

	inventory, err := app.GetSSHKeyInventory()
	if err != nil {
		t.Fatalf("GetSSHKeyInventory() error = %v", err)
	}
	sources := make(map[string]SSHKeySourceInfo, len(inventory.Sources))
	for _, source := range inventory.Sources {
		sources[source.Source] = source
	}
	if sources["bashes"].Count != 1 || sources["bashes"].Path != app.keysDir() {
		t.Fatalf("managed source = %+v", sources["bashes"])
	}
	if sources["custom"].Count != 1 || sources["custom"].Path != customDir {
		t.Fatalf("custom source = %+v", sources["custom"])
	}
}

func TestGetSSHKeyInventoryKeepsOtherSourcesWhenCustomSourceFails(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "data", "hosts.json"))
	if _, err := app.GenerateSSHKey(GenerateSSHKeyInput{Name: "managed"}); err != nil {
		t.Fatalf("GenerateSSHKey() error = %v", err)
	}
	invalidDirectory := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(invalidDirectory, []byte("file"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	settingsPath := filepath.Join(filepath.Dir(app.dataPath), "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		t.Fatalf("MkdirAll(settings) error = %v", err)
	}
	settings := fmt.Sprintf("{\"customDirectory\":%q}\n", invalidDirectory)
	if err := os.WriteFile(settingsPath, []byte(settings), 0o600); err != nil {
		t.Fatalf("WriteFile(settings) error = %v", err)
	}

	inventory, err := app.GetSSHKeyInventory()
	if err != nil {
		t.Fatalf("GetSSHKeyInventory() error = %v", err)
	}
	if len(inventory.Keys) == 0 || inventory.Keys[0].Name != "managed" {
		t.Fatalf("managed keys missing after custom source failure: %+v", inventory.Keys)
	}
	for _, source := range inventory.Sources {
		if source.Source == "custom" && source.Error == "" {
			t.Fatalf("custom source error not reported: %+v", source)
		}
	}
}

func TestNormalizeTunnelInputDefaultsToLocalSocks(t *testing.T) {
	input := SSHTunnelInput{LocalPort: 1080}
	if err := normalizeTunnelInput(&input); err != nil {
		t.Fatalf("normalizeTunnelInput() error = %v", err)
	}
	if input.Type != "socks" {
		t.Fatalf("Type = %q, want socks", input.Type)
	}
	if input.LocalHost != "127.0.0.1" {
		t.Fatalf("LocalHost = %q, want 127.0.0.1", input.LocalHost)
	}
}

func TestNormalizeTunnelInputAcceptsLocalAndRemoteForwarding(t *testing.T) {
	tests := []struct {
		name  string
		input SSHTunnelInput
	}{
		{
			name: "local forward",
			input: SSHTunnelInput{
				Type:       "local",
				LocalHost:  "127.0.0.1",
				LocalPort:  8080,
				RemoteHost: "127.0.0.1",
				RemotePort: 80,
			},
		},
		{
			name: "remote forward",
			input: SSHTunnelInput{
				Type:       "remote",
				LocalHost:  "127.0.0.1",
				LocalPort:  8080,
				RemoteHost: "127.0.0.1",
				RemotePort: 3000,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := tt.input
			if err := normalizeTunnelInput(&input); err != nil {
				t.Fatalf("normalizeTunnelInput() error = %v", err)
			}
		})
	}
}

func TestNormalizeTunnelInputRejectsUnsupportedTypeAndPort(t *testing.T) {
	input := SSHTunnelInput{Type: "reverse", LocalPort: 1080}
	if err := normalizeTunnelInput(&input); err == nil {
		t.Fatal("normalizeTunnelInput() error = nil, want unsupported type error")
	}

	input = SSHTunnelInput{Type: "socks", LocalPort: 70000}
	if err := normalizeTunnelInput(&input); err == nil {
		t.Fatal("normalizeTunnelInput() error = nil, want invalid port error")
	}

	input = SSHTunnelInput{Type: "local", LocalPort: 8080, RemotePort: 0}
	if err := normalizeTunnelInput(&input); err == nil {
		t.Fatal("normalizeTunnelInput() error = nil, want invalid forward target port error")
	}
}

func TestNormalizeTunnelInputRequiresConfirmationForPublicBind(t *testing.T) {
	input := SSHTunnelInput{Type: "socks", LocalHost: "0.0.0.0", LocalPort: 1080}
	if err := normalizeTunnelInput(&input); err == nil || !strings.Contains(err.Error(), "BASHES_ERROR:") {
		t.Fatalf("normalizeTunnelInput(public) error = %v, want confirmation error", err)
	}

	input.AllowPublicBind = true
	if err := normalizeTunnelInput(&input); err != nil {
		t.Fatalf("normalizeTunnelInput(confirmed public) error = %v", err)
	}
}

func TestResourceIDsForDeleteIncludesHostSubsystems(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "hosts.json"))
	host, err := app.AddHost(applicationEndpoint("host", "10.0.0.1"))
	if err != nil {
		t.Fatalf("AddHost() error = %v", err)
	}
	subsystem, err := app.AddSubsystem(host.ID, applicationEndpoint("vm", "10.0.0.2"))
	if err != nil {
		t.Fatalf("AddSubsystem() error = %v", err)
	}

	ids, err := app.resourceIDsForDelete(host.ID)
	if err != nil {
		t.Fatalf("resourceIDsForDelete() error = %v", err)
	}
	if len(ids) != 2 || ids[0] != host.ID || ids[1] != subsystem.ID {
		t.Fatalf("resourceIDsForDelete() = %v, want host and subsystem ids", ids)
	}
}

func TestResourceIDsForDeleteIncludesNestedSubsystems(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "hosts.json"))
	host, err := app.AddHost(applicationEndpoint("host", "10.0.0.1"))
	if err != nil {
		t.Fatalf("AddHost() error = %v", err)
	}
	vm, err := app.AddSubsystem(host.ID, applicationEndpoint("vm", "10.0.0.2"))
	if err != nil {
		t.Fatalf("AddSubsystem(vm) error = %v", err)
	}
	lxc, err := app.AddSubsystem(vm.ID, applicationEndpoint("lxc", "10.0.0.3"))
	if err != nil {
		t.Fatalf("AddSubsystem(lxc) error = %v", err)
	}

	ids, err := app.resourceIDsForDelete(host.ID)
	if err != nil {
		t.Fatalf("resourceIDsForDelete(host) error = %v", err)
	}
	if len(ids) != 3 || ids[0] != host.ID || ids[1] != vm.ID || ids[2] != lxc.ID {
		t.Fatalf("resourceIDsForDelete(host) = %v, want host, vm and lxc ids", ids)
	}

	ids, err = app.resourceIDsForDelete(vm.ID)
	if err != nil {
		t.Fatalf("resourceIDsForDelete(vm) error = %v", err)
	}
	if len(ids) != 2 || ids[0] != vm.ID || ids[1] != lxc.ID {
		t.Fatalf("resourceIDsForDelete(vm) = %v, want vm and lxc ids", ids)
	}
}

func TestStopSessionsForResourceOnlyStopsMatchingSessions(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "hosts.json"))
	matchingShell := registerTestTerminalSession(t, app, "matching", "host-1")
	registerTestTerminalSession(t, app, "other", "host-2")

	app.stopSessionsForResource("host-1")
	if len(app.sessions.IDsForResource("host-1")) != 0 {
		t.Fatal("matching session still registered")
	}
	if got := app.sessions.IDsForResource("host-2"); len(got) != 1 || got[0] != "other" {
		t.Fatal("unrelated session was removed")
	}
	if matchingShell.closeCount() != 1 {
		t.Fatalf("matching shell close count = %d, want 1", matchingShell.closeCount())
	}
	_ = app.StopSSHSession("other")
}

func TestBeforeCloseDisablesEventsBeforeStoppingSessions(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "hosts.json"))
	app.startup(context.Background())
	shell := registerTestTerminalSession(t, app, "closing", "host-1")

	if prevent := app.beforeClose(context.Background()); prevent {
		t.Fatal("beforeClose() prevented application shutdown")
	}
	if ctx := app.runtimeContext(); ctx != nil {
		t.Fatal("runtime context remains available during shutdown")
	}
	if len(app.sessions.IDs()) != 0 {
		t.Fatal("session remains registered after shutdown")
	}
	if got := shell.closeCount(); got != 1 {
		t.Fatalf("shell close count = %d, want 1", got)
	}

	app.shutdown(context.Background())
	if got := shell.closeCount(); got != 1 {
		t.Fatalf("idempotent shutdown close count = %d, want 1", got)
	}
}

func TestDeleteResourceStopsOwnedNativeRuntimes(t *testing.T) {
	app := NewApp(filepath.Join(t.TempDir(), "hosts.json"))
	host, err := app.AddHost(applicationEndpoint("host", "10.0.0.1"))
	if err != nil {
		t.Fatalf("AddHost() error = %v", err)
	}
	shell := registerTestTerminalSession(t, app, "session-1", host.ID)
	tunnelClient := &testRuntimeCloser{}
	tunnelListener := &testRuntimeCloser{}
	if _, err := app.tunnels.Register(sshtunnel.Options{
		Info:   sshtunnel.Info{TunnelID: "tunnel-1", ResourceID: host.ID, Type: "socks"},
		Client: tunnelClient, Listener: tunnelListener,
		Serve: func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register(tunnel) error = %v", err)
	}
	transferClosed := false
	if err := app.transfers.Register(transfer.SessionOptions[*fileTransferSession]{
		ID: "files-1", ResourceID: host.ID, Value: &fileTransferSession{},
		Close: func(*fileTransferSession) { transferClosed = true },
	}); err != nil {
		t.Fatalf("Register(transfer) error = %v", err)
	}

	if err := app.DeleteResource(host.ID); err != nil {
		t.Fatalf("DeleteResource() error = %v", err)
	}
	if shell.closeCount() != 1 || tunnelClient.closeCount() != 1 || tunnelListener.closeCount() != 1 || !transferClosed {
		t.Fatalf("runtime cleanup = shell %d, client %d, listener %d, transfer %v",
			shell.closeCount(), tunnelClient.closeCount(), tunnelListener.closeCount(), transferClosed)
	}
}

func TestImportDatabaseStopsAllNativeRuntimes(t *testing.T) {
	dir := t.TempDir()
	source := NewApp(filepath.Join(dir, "source", "hosts.json"))
	if _, err := source.AddHost(applicationEndpoint("replacement", "10.0.0.20")); err != nil {
		t.Fatalf("AddHost(source) error = %v", err)
	}
	exportPath := filepath.Join(dir, "replacement.json")
	if err := source.ExportDatabase(exportPath); err != nil {
		t.Fatalf("ExportDatabase() error = %v", err)
	}

	target := NewApp(filepath.Join(dir, "target", "hosts.json"))
	shell := registerTestTerminalSession(t, target, "session-1", "host-1")
	tunnelClient := &testRuntimeCloser{}
	tunnelListener := &testRuntimeCloser{}
	if _, err := target.tunnels.Register(sshtunnel.Options{
		Info:   sshtunnel.Info{TunnelID: "tunnel-1", ResourceID: "host-1", Type: "socks"},
		Client: tunnelClient, Listener: tunnelListener,
		Serve: func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register(tunnel) error = %v", err)
	}
	transferClosed := false
	if err := target.transfers.Register(transfer.SessionOptions[*fileTransferSession]{
		ID: "files-1", ResourceID: "host-1", Value: &fileTransferSession{},
		Close: func(*fileTransferSession) { transferClosed = true },
	}); err != nil {
		t.Fatalf("Register(transfer) error = %v", err)
	}
	runtimeContext, cancelRuntime := context.WithCancel(context.Background())
	profileDir := filepath.Join(dir, "private-profile")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(profile) error = %v", err)
	}
	webRuntime := &webAppRuntime{
		id: "webapp-1", groupKey: "browser:profile", profileDir: profileDir,
		private: true, ctx: runtimeContext, cancel: cancelRuntime,
		info: WebAppRuntimeInfo{RuntimeID: "webapp-1", WebAppID: "app-1"},
	}
	if err := target.webAppRuntimes.Register(webappruntime.Options[*webAppRuntime]{
		RuntimeID: webRuntime.id, GroupKey: webRuntime.groupKey, AppID: "app-1", Value: webRuntime,
	}); err != nil {
		t.Fatalf("Register(web app) error = %v", err)
	}

	if err := target.ImportDatabase(exportPath); err != nil {
		t.Fatalf("ImportDatabase() error = %v", err)
	}
	if len(target.sessions.IDs()) != 0 || len(target.tunnels.IDs()) != 0 || len(target.transfers.IDs()) != 0 || len(target.webAppRuntimes.Values()) != 0 {
		t.Fatal("database replacement left native runtimes registered")
	}
	if shell.closeCount() != 1 || tunnelClient.closeCount() != 1 || tunnelListener.closeCount() != 1 || !transferClosed {
		t.Fatal("database replacement did not close all native resources")
	}
	if runtimeContext.Err() == nil {
		t.Fatal("Web App runtime context was not canceled")
	}
	if _, err := os.Stat(profileDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("private Web App profile still exists: %v", err)
	}
}

type testRuntimeCloser struct {
	mu     sync.Mutex
	closed int
}

func (closer *testRuntimeCloser) Close() error {
	closer.mu.Lock()
	closer.closed++
	closer.mu.Unlock()
	return nil
}

func (closer *testRuntimeCloser) closeCount() int {
	closer.mu.Lock()
	defer closer.mu.Unlock()
	return closer.closed
}

type testTerminalShell struct {
	mu     sync.Mutex
	closed int
}

func (s *testTerminalShell) Resize(remotessh.TerminalSize) error { return nil }
func (s *testTerminalShell) Wait() error                         { return nil }
func (s *testTerminalShell) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed++
	return nil
}
func (s *testTerminalShell) closeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func registerTestTerminalSession(t *testing.T, app *App, id, resourceID string) *testTerminalShell {
	t.Helper()
	reader, writer := io.Pipe()
	_ = reader.Close()
	shell := &testTerminalShell{}
	if _, err := app.sessions.Register(termsession.Options{
		ID: id, ResourceID: resourceID, Kind: termsession.KindLocal,
		Shell: shell, Stdin: writer,
	}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return shell
}

func TestDataDirForOSUsesPlatformConventions(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(name string) string {
			return values[name]
		}
	}

	tests := []struct {
		name string
		goos string
		home string
		env  map[string]string
		want string
	}{
		{
			name: "macos application support",
			goos: "darwin",
			home: "/Users/alice",
			env:  map[string]string{},
			want: filepath.Join("/Users/alice", "Library", "Application Support", "Bashes"),
		},
		{
			name: "windows appdata",
			goos: "windows",
			home: `C:\Users\Alice`,
			env:  map[string]string{"APPDATA": `C:\Users\Alice\AppData\Roaming`},
			want: filepath.Join(`C:\Users\Alice\AppData\Roaming`, "Bashes"),
		},
		{
			name: "linux xdg data",
			goos: "linux",
			home: "/home/alice",
			env:  map[string]string{"XDG_DATA_HOME": "/home/alice/.local/state"},
			want: filepath.Join("/home/alice/.local/state", "bashes"),
		},
		{
			name: "linux home fallback",
			goos: "linux",
			home: "/home/alice",
			env:  map[string]string{},
			want: filepath.Join("/home/alice", ".local", "share", "bashes"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dataDirForOS(tt.goos, tt.home, env(tt.env))
			if got != tt.want {
				t.Fatalf("dataDirForOS() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHostsFilePathForOS(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(name string) string {
			return values[name]
		}
	}

	if got := hostsFilePathForOS("linux", env(nil)); got != "/etc/hosts" {
		t.Fatalf("linux hosts path = %q, want /etc/hosts", got)
	}
	if got := hostsFilePathForOS("darwin", env(nil)); got != "/etc/hosts" {
		t.Fatalf("darwin hosts path = %q, want /etc/hosts", got)
	}
	got := hostsFilePathForOS("windows", env(map[string]string{"SystemRoot": `C:\Windows`}))
	want := filepath.Join(`C:\Windows`, "System32", "drivers", "etc", "hosts")
	if got != want {
		t.Fatalf("windows hosts path = %q, want %q", got, want)
	}
	if got := sshConfigPathForOS("linux", "/home/alice"); got != filepath.Join("/home/alice", ".ssh", "config") {
		t.Fatalf("linux ssh config path = %q", got)
	}
	if got := sshConfigPathForOS("darwin", "/Users/alice"); got != filepath.Join("/Users/alice", ".ssh", "config") {
		t.Fatalf("darwin ssh config path = %q", got)
	}
	if got := sshConfigPathForOS("windows", `C:\Users\Alice`); got != "" {
		t.Fatalf("windows ssh config path = %q, want empty", got)
	}
}

func TestExportAndImportDatabase(t *testing.T) {
	dir := t.TempDir()
	source := NewApp(filepath.Join(dir, "source", "hosts.json"))
	host, err := source.AddHost(applicationEndpoint("source-host", "10.0.0.10"))
	if err != nil {
		t.Fatalf("AddHost() error = %v", err)
	}
	if _, err := source.AddSubsystem(host.ID, applicationEndpoint("source-vm", "10.0.0.11")); err != nil {
		t.Fatalf("AddSubsystem() error = %v", err)
	}

	exportPath := filepath.Join(dir, "export", "bashes.json")
	if err := source.ExportDatabase(exportPath); err != nil {
		t.Fatalf("ExportDatabase() error = %v", err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		t.Fatalf("export file stat error = %v", err)
	}

	target := NewApp(filepath.Join(dir, "target", "hosts.json"))
	if _, err := target.AddHost(applicationEndpoint("old-host", "10.0.0.20")); err != nil {
		t.Fatalf("AddHost(old) error = %v", err)
	}
	if err := target.ImportDatabase(exportPath); err != nil {
		t.Fatalf("ImportDatabase() error = %v", err)
	}

	hosts, err := target.ListHosts()
	if err != nil {
		t.Fatalf("ListHosts() error = %v", err)
	}
	if len(hosts) != 1 || hosts[0].Hostname != "source-host" {
		t.Fatalf("imported hosts = %+v, want source-host", hosts)
	}
	if len(hosts[0].Subsystems) != 1 || hosts[0].Subsystems[0].Hostname != "source-vm" {
		t.Fatalf("imported subsystems = %+v, want source-vm", hosts[0].Subsystems)
	}
	if _, err := os.Stat(filepath.Join(dir, "target", "hosts.json.bak")); err != nil {
		t.Fatalf("backup stat error = %v", err)
	}
}

func TestDatabaseImportConfirmedSupportsNativeDialogResponses(t *testing.T) {
	for _, choice := range []string{"Import", "import", "Yes", " yes "} {
		if !databaseImportConfirmed(choice) {
			t.Errorf("databaseImportConfirmed(%q) = false, want true", choice)
		}
	}
	for _, choice := range []string{"", "Cancel", "No", "OK"} {
		if databaseImportConfirmed(choice) {
			t.Errorf("databaseImportConfirmed(%q) = true, want false", choice)
		}
	}
}

func TestImportFromHostsFileAddsNewHostsAndSkipsDuplicates(t *testing.T) {
	dir := t.TempDir()
	app := NewApp(filepath.Join(dir, "hosts.json"))
	if _, err := app.AddHost(applicationEndpoint("existing", "10.0.0.10")); err != nil {
		t.Fatalf("AddHost(existing) error = %v", err)
	}

	hostsFile := filepath.Join(dir, "system-hosts")
	if err := os.WriteFile(hostsFile, []byte(`
127.0.0.1 localhost
10.0.0.10 duplicate-ip
10.0.0.20 imported-one
10.0.0.21 imported-two imported-two.local
`), 0o600); err != nil {
		t.Fatalf("write hosts file: %v", err)
	}

	result, err := app.importFromHostsFile(hostsFile, "deploy", "")
	if err != nil {
		t.Fatalf("importFromHostsFile() error = %v", err)
	}
	if result.Imported != 2 || result.Skipped != 1 {
		t.Fatalf("import result = %+v, want imported=2 skipped=1", result)
	}
	if len(result.Hosts) != 2 || result.Hosts[0].Hostname != "imported-one" || result.Hosts[0].User != "deploy" {
		t.Fatalf("import result hosts = %+v, want imported host details", result.Hosts)
	}

	hosts, err := app.ListHosts()
	if err != nil {
		t.Fatalf("ListHosts() error = %v", err)
	}
	if len(hosts) != 3 {
		t.Fatalf("host count = %d, want 3: %+v", len(hosts), hosts)
	}
	if hosts[1].Hostname != "imported-one" || hosts[1].User != "deploy" || hosts[1].Port != 22 {
		t.Fatalf("imported host = %+v, want imported-one deploy:22", hosts[1])
	}
	if hosts[2].Hostname != "imported-two" {
		t.Fatalf("second imported host = %+v, want imported-two", hosts[2])
	}
}

func TestPreviewImportFromHostsFileDoesNotSaveHosts(t *testing.T) {
	dir := t.TempDir()
	app := NewApp(filepath.Join(dir, "hosts.json"))

	hostsFile := filepath.Join(dir, "system-hosts")
	if err := os.WriteFile(hostsFile, []byte("10.0.0.20 preview-one\n"), 0o600); err != nil {
		t.Fatalf("write hosts file: %v", err)
	}

	result, _, err := app.prepareHostsFileImport(hostsFile, "deploy", "")
	if err != nil {
		t.Fatalf("prepareHostsFileImport() error = %v", err)
	}
	if result.Imported != 1 || len(result.Hosts) != 1 || result.Hosts[0].Hostname != "preview-one" {
		t.Fatalf("preview result = %+v, want one preview host", result)
	}

	hosts, err := app.ListHosts()
	if err != nil {
		t.Fatalf("ListHosts() error = %v", err)
	}
	if len(hosts) != 0 {
		t.Fatalf("preview saved hosts unexpectedly: %+v", hosts)
	}
}

func TestImportFromHostsFileUsesSimpleSSHConfigOverrides(t *testing.T) {
	dir := t.TempDir()
	app := NewApp(filepath.Join(dir, "hosts.json"))

	hostsFile := filepath.Join(dir, "system-hosts")
	if err := os.WriteFile(hostsFile, []byte(`
10.0.0.20 bastion
10.0.0.21 vm1
10.0.0.22 plain
`), 0o600); err != nil {
		t.Fatalf("write hosts file: %v", err)
	}
	sshConfig := filepath.Join(dir, "ssh-config")
	if err := os.WriteFile(sshConfig, []byte(`
Host bastion
  User admin
  Port 2202

Host vm-alias
  HostName vm1
  User deploy
  Port 2222
`), 0o600); err != nil {
		t.Fatalf("write ssh config: %v", err)
	}

	result, err := app.importFromHostsFile(hostsFile, "localuser", sshConfig)
	if err != nil {
		t.Fatalf("importFromHostsFile() error = %v", err)
	}
	if result.Imported != 3 {
		t.Fatalf("imported = %d, want 3", result.Imported)
	}

	hosts, err := app.ListHosts()
	if err != nil {
		t.Fatalf("ListHosts() error = %v", err)
	}
	if hosts[0].Hostname != "bastion" || hosts[0].User != "admin" || hosts[0].Port != 2202 {
		t.Fatalf("bastion host = %+v, want admin:2202", hosts[0])
	}
	if hosts[1].Hostname != "vm1" || hosts[1].User != "deploy" || hosts[1].Port != 2222 {
		t.Fatalf("vm1 host = %+v, want deploy:2222", hosts[1])
	}
	if hosts[2].Hostname != "plain" || hosts[2].User != "localuser" || hosts[2].Port != 22 {
		t.Fatalf("plain host = %+v, want localuser:22", hosts[2])
	}
}

func TestIsNewerVersion(t *testing.T) {
	tests := []struct {
		latest  string
		current string
		want    bool
	}{
		{latest: "v0.1.43", current: "v0.1.42", want: true},
		{latest: "v0.2.0", current: "v0.1.99", want: true},
		{latest: "v1.0.0", current: "v1.0.0", want: false},
		{latest: "v0.1.42", current: "v0.1.43", want: false},
		{latest: "v0.1.43", current: "dev", want: false},
	}

	for _, tt := range tests {
		if got := isNewerVersion(tt.latest, tt.current); got != tt.want {
			t.Fatalf("isNewerVersion(%q, %q) = %v, want %v", tt.latest, tt.current, got, tt.want)
		}
	}
}

func TestParsePrivateKeyAcceptsPuttyPPK(t *testing.T) {
	signer, err := parsePrivateKey([]byte(testPuttyPPK), "")
	if err != nil {
		t.Fatalf("parsePrivateKey(PPK) error = %v", err)
	}
	if signer.PublicKey().Type() != "ssh-rsa" {
		t.Fatalf("PPK signer type = %q, want ssh-rsa", signer.PublicKey().Type())
	}
}

func TestIsPuttyPrivateKeyAllowsWhitespaceAndBOM(t *testing.T) {
	key := append([]byte{0xef, 0xbb, 0xbf, '\n'}, []byte("PuTTY-User-Key-File-2: ssh-rsa\n")...)
	if !isPuttyPrivateKey(key) {
		t.Fatal("isPuttyPrivateKey() = false, want true")
	}
}

const testPuttyPPK = `PuTTY-User-Key-File-2: ssh-rsa
Encryption: none
Comment: a@b
Public-Lines: 2
AAAAB3NzaC1yc2EAAAABJQAAAEEAqexbeyaaBw2rFZc2vwg4DqjOo6fQyOdfo9O2
20y96bUlHRYzRWmIDzHC5gZBzlHQ6M56dprxhCJbsIQig+sQ+w==
Private-Lines: 4
AAAAQBb2bTonz6AWmpQ3B2XsWpoyfMoB68gfREaSO04RShipjkwri4K8DmSX1+Nb
xUyFO7aS7rpsO3mitZtYt3bS3z0AAAAhANvUiZew5AgUZ3peSzSqaVch4vapHml4
7nx03dx4aS5JAAAAIQDF4bDGZq973zNxW62MVA6MsxKdNsIDILMFvhXFNc/VIwAA
ACEAgd1SYGV2aEEMQaMGQ4CnjQeiAuZL4z7OVTBTrtGap1A=
Private-MAC: 3c3a9bd98e8e912f6163be95321676b6103aaed8`

func applicationEndpoint(hostname string, ip string) application.EndpointInput {
	return application.EndpointInput{
		Hostname: hostname,
		IP:       ip,
		Port:     22,
		User:     "root",
		Type:     domain.ResourceVM,
	}
}
