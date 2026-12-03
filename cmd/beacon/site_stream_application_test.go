package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
)

func TestSiteStreamingApplicationSmoke(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal("site stream smoke requires the installed Node runtime", err)
	}
	root := t.TempDir()
	folder := filepath.Join(root, "stream")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"package.json": `{"name":"beacon-stream-smoke","private":true,"scripts":{"start":"node server.js"}}`,
		"server.js": `const http=require('node:http'),crypto=require('node:crypto');
const privateHeaders=r=>Object.keys(r.headers).some(k=>k==='cookie'||k==='authorization'||k.startsWith('x-forwarded-')||k.startsWith('x-beacon-'));
const server=http.createServer((r,w)=>{
 if(privateHeaders(r)){w.writeHead(403);w.end();return;}
 if(r.url==='/form'){const parts=[];r.on('data',p=>parts.push(p));r.on('end',()=>w.end(Buffer.concat(parts)));return;}
 if(r.url==='/large.bin'){
  w.writeHead(200,{'Content-Length':5<<20,'Content-Type':'application/octet-stream','Set-Cookie':'private=source'});w.flushHeaders();
  if(r.method==='HEAD'){w.end();return;}setTimeout(()=>w.end(Buffer.alloc(5<<20,97)),2200);return;
 }
 if(r.url==='/oversized'){w.writeHead(200,{'Content-Length':(64<<20)+1});w.end();return;}
 w.end('site stream fixture');
});
server.on('upgrade',(r,s)=>{
 if(r.url!=='/ws'||privateHeaders(r)){s.destroy();return;}
 const accept=crypto.createHash('sha1').update(r.headers['sec-websocket-key']+'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64');
 s.write('HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: '+accept+'\r\nSet-Cookie: private=source\r\n\r\n');
 let b=Buffer.alloc(0);s.on('data',p=>{b=Buffer.concat([b,p]);if(b.length<6)return;const n=b[1]&127;if(n>125){s.destroy();return;}if(b.length<6+n)return;
 const p2=Buffer.from(b.subarray(6,6+n)),mask=b.subarray(2,6);for(let i=0;i<n;i++)p2[i]^=mask[i%4];b=b.subarray(6+n);setTimeout(()=>s.write(Buffer.concat([Buffer.from([129,n]),p2])),2200);});
 s.on('error',()=>{});
});server.listen(Number(process.env.PORT),process.env.HOST);`,
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	host := startPathApplicationConfigured(t, t.TempDir(), func(c *config.Config) { c.Server.AppsRoots = []string{root} })
	viewer := startPathApplication(t)
	peer := acceptPeerSiteContacts(t, viewer, host)
	hostAPI, err := newLocalAPI(host.State)
	if err != nil {
		t.Fatal(err)
	}
	defer hostAPI.client.CloseIdleConnections()
	var shared json.RawMessage
	if err := hostAPI.postJSON(t.Context(), "/_beacon/api/sites/peers/share", map[string]any{"slug": "stream", "confirmed": true}, &shared); err != nil {
		t.Fatal(err)
	}
	var output, diagnostic bytes.Buffer
	if code := areaCommandWithOpener("sites", []string{"remote-open", "stream", "--peer", peer, "--state", viewer.State}, &output, &diagnostic, func(string) error { return nil }); code != 0 {
		t.Fatal("open actual command site", code, diagnostic.String())
	}
	var site peerhttp.RemoteSite
	if json.Unmarshal(output.Bytes(), &site) != nil || validatePeerLauncher(site, peer, "stream") != nil {
		t.Fatal("invalid live site", output.String())
	}
	browser := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 10 * time.Second}
	defer browser.CloseIdleConnections()
	readyBy := time.Now().Add(15 * time.Second)
	for {
		response, err := browser.Get(site.GatewayURL)
		if err != nil {
			t.Fatal("command startup", err)
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if string(body) == "site stream fixture" {
			break
		}
		if time.Now().After(readyBy) {
			t.Fatal("command site did not become ready", response.StatusCode, string(body))
		}
		time.Sleep(50 * time.Millisecond)
	}
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, site.GatewayURL+"large.bin", nil)
	request.Header.Set("Cookie", "viewer=secret")
	request.Header.Set("Authorization", "Bearer private")
	request.Header.Set("X-Forwarded-Host", "private")
	response, err := browser.Do(request)
	if err != nil {
		t.Fatal("large download headers", err)
	}
	digest := sha256.New()
	count, readErr := io.Copy(digest, response.Body)
	_ = response.Body.Close()
	want := sha256.Sum256(bytes.Repeat([]byte{'a'}, 5<<20))
	if readErr != nil || count != 5<<20 || !bytes.Equal(digest.Sum(nil), want[:]) || response.StatusCode != 200 || response.Header.Get("Set-Cookie") != "" || response.Header.Get("Content-Security-Policy") != peerhttp.Sandbox {
		t.Fatal("large download bytes/privacy", count, readErr, response.StatusCode, response.Header)
	}
	form := []byte("unchanged form body")
	response, err = browser.Post(site.GatewayURL+"form", "text/plain", bytes.NewReader(form))
	if err != nil {
		t.Fatal(err)
	}
	posted, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || readErr != nil || !bytes.Equal(posted, form) {
		t.Fatal("bounded form changed", response.StatusCode, string(posted), readErr)
	}
	response, err = browser.Get(site.GatewayURL + "oversized")
	if err != nil {
		t.Fatal("bounded size refusal", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatal("oversized source accepted", response.StatusCode)
	}
	u, _ := url.Parse(site.GatewayURL)
	conn, err := net.DialTimeout("tcp", u.Host, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, err = fmt.Fprintf(conn, "GET /ws HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\nCookie: viewer=secret\r\nAuthorization: private\r\n\r\n", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	upgrade, err := http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
	if err != nil || upgrade.StatusCode != http.StatusSwitchingProtocols || upgrade.Header.Get("Set-Cookie") != "" || upgrade.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" || upgrade.Header.Get("Content-Security-Policy") != peerhttp.Sandbox {
		t.Fatal("WebSocket upgrade/privacy", upgrade, err)
	}
	payload := []byte("native gateway echo")
	mask := [4]byte{1, 2, 3, 4}
	frame := append([]byte{0x81, 0x80 | byte(len(payload))}, mask[:]...)
	for i, b := range payload {
		frame = append(frame, b^mask[i%4])
	}
	if _, err := conn.Write(frame); err != nil {
		t.Fatal(err)
	}
	echo := make([]byte, 2+len(payload))
	if _, err := io.ReadFull(reader, echo); err != nil || echo[0] != 0x81 || int(echo[1]) != len(payload) || !bytes.Equal(echo[2:], payload) {
		t.Fatal("WebSocket echo after the original two-second limit", echo, err)
	}
	hostAPI.token = ""
	if err := hostAPI.postJSON(t.Context(), "/_beacon/api/sites/peers/stop", map[string]string{"slug": "stream"}, &shared); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := reader.ReadByte(); err == nil {
		t.Fatal("revoked WebSocket remained usable")
	} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		t.Fatal("revoked WebSocket was left open", err)
	}
	viewer.Stop()
	host.Stop()
}
