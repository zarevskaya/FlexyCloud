package s3mount

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSecretBoxEncryptDecryptAndAAD(t *testing.T) {
	dir := t.TempDir()
	box, err := NewSecretBox(dir, "")
	if err != nil {
		t.Fatalf("NewSecretBox: %v", err)
	}
	st, err := os.Stat(filepath.Join(dir, ".mount.key"))
	if err != nil {
		t.Fatalf("stat .mount.key: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("permissions .mount.key = %o, attendu 600", st.Mode().Perm())
	}

	enc, err := box.Encrypt("mount-a", "super-secret-s3-key")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if strings.Contains(enc, "super-secret") {
		t.Fatalf("le secret apparaît en clair")
	}

	// Rechargement depuis le disque → doit déchiffrer pareil
	box2, err := NewSecretBox(dir, "")
	if err != nil {
		t.Fatalf("reload NewSecretBox: %v", err)
	}
	got, err := box2.Decrypt("mount-a", enc)
	if err != nil || got != "super-secret-s3-key" {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
	// AAD lié au mountID : impossible de réutiliser ce secret sur un autre montage
	if _, err := box2.Decrypt("mount-b", enc); err == nil {
		t.Fatalf("Decrypt avec un autre mountID aurait dû échouer (AAD)")
	}
}

func TestSSRFBlocksCloudMetadata(t *testing.T) {
	cli, err := NewClient(Config{
		Endpoint:  "http://169.254.169.254",
		Bucket:    "latest",
		AccessKey: "k",
		SecretKey: "s",
		PathStyle: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	err = cli.TestConnection(context.Background())
	if err == nil || !strings.Contains(err.Error(), "bloquée") {
		t.Fatalf("attendu blocage métadonnées cloud, reçu: %v", err)
	}
}

// NewMockS3Server fournit un mini serveur S3 path-style en mémoire vérifiant l'en-tête SigV4.
func newMockS3Server(t *testing.T, expectedBucket, expectedAccessKey string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	objects := map[string]struct {
		data []byte
		ct   string
		mod  time.Time
	}{}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential="+expectedAccessKey+"/") {
			http.Error(w, "<Error><Code>InvalidAccessKeyId</Code></Error>", http.StatusForbidden)
			return
		}
		trimmed := strings.TrimPrefix(r.URL.Path, "/")
		parts := strings.SplitN(trimmed, "/", 2)
		if len(parts) == 0 || parts[0] != expectedBucket {
			http.Error(w, "<Error><Code>NoSuchBucket</Code></Error>", http.StatusNotFound)
			return
		}
		key := ""
		if len(parts) == 2 {
			key = parts[1]
		}

		mu.Lock()
		defer mu.Unlock()

		// ListObjectsV2
		if r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
			prefix := r.URL.Query().Get("prefix")
			delim := r.URL.Query().Get("delimiter")
			type content struct {
				Key          string `xml:"Key"`
				LastModified string `xml:"LastModified"`
				ETag         string `xml:"ETag"`
				Size         int64  `xml:"Size"`
			}
			type commonPref struct {
				Prefix string `xml:"Prefix"`
			}
			var res struct {
				XMLName        xml.Name     `xml:"ListBucketResult"`
				Contents       []content    `xml:"Contents"`
				CommonPrefixes []commonPref `xml:"CommonPrefixes"`
			}
			seenPref := map[string]bool{}
			var keys []string
			for k := range objects {
				if strings.HasPrefix(k, prefix) {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			for _, k := range keys {
				rest := strings.TrimPrefix(k, prefix)
				if delim != "" {
					if idx := strings.Index(rest, delim); idx >= 0 {
						cp := prefix + rest[:idx+len(delim)]
						if !seenPref[cp] {
							seenPref[cp] = true
							res.CommonPrefixes = append(res.CommonPrefixes, commonPref{Prefix: cp})
						}
						continue
					}
				}
				o := objects[k]
				res.Contents = append(res.Contents, content{
					Key:          k,
					LastModified: o.mod.UTC().Format(time.RFC3339),
					ETag:         `"mock-etag"`,
					Size:         int64(len(o.data)),
				})
			}
			w.Header().Set("Content-Type", "application/xml")
			_ = xml.NewEncoder(w).Encode(res)
			return
		}

		switch r.Method {
		case http.MethodPut:
			if copySrc := r.Header.Get("X-Amz-Copy-Source"); copySrc != "" {
				decoded, _ := url.PathUnescape(strings.TrimPrefix(copySrc, "/"))
				sp := strings.SplitN(decoded, "/", 2)
				if len(sp) != 2 || sp[0] != expectedBucket {
					http.NotFound(w, r)
					return
				}
				orig, ok := objects[sp[1]]
				if !ok {
					http.NotFound(w, r)
					return
				}
				cp := make([]byte, len(orig.data))
				copy(cp, orig.data)
				objects[key] = struct {
					data []byte
					ct   string
					mod  time.Time
				}{data: cp, ct: orig.ct, mod: time.Now().UTC()}
				w.WriteHeader(http.StatusOK)
				return
			}
			b, _ := io.ReadAll(r.Body)
			objects[key] = struct {
				data []byte
				ct   string
				mod  time.Time
			}{data: b, ct: r.Header.Get("Content-Type"), mod: time.Now().UTC()}
			w.Header().Set("ETag", `"mock-etag"`)
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			o, ok := objects[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			if o.ct != "" {
				w.Header().Set("Content-Type", o.ct)
			}
			http.ServeContent(w, r, key, o.mod, bytes.NewReader(o.data))
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
}

func TestS3ClientCRUDAndPrefixJail(t *testing.T) {
	srv := newMockS3Server(t, "rustfs-data", "AKIA_TEST")
	defer srv.Close()

	cli, err := NewClient(Config{
		Endpoint:  srv.URL,
		Bucket:    "rustfs-data",
		Region:    "us-east-1",
		Prefix:    "equipe",
		AccessKey: "AKIA_TEST",
		SecretKey: "SECRET_TEST",
		PathStyle: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx := context.Background()

	if err := cli.TestConnection(ctx); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if _, err := cli.CreateFolder(ctx, "", "Photos"); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	if err := cli.PutObject(ctx, "Photos/readme.md", strings.NewReader("# Hello RustFS"), 14, "text/markdown"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}

	rootList, err := cli.List(ctx, "")
	if err != nil || len(rootList.Folders) != 1 || rootList.Folders[0].Name != "Photos" {
		t.Fatalf("rootList inattendu: %+v, err=%v", rootList, err)
	}

	subList, err := cli.List(ctx, "Photos/")
	if err != nil || len(subList.Objects) != 1 || subList.Objects[0].Name != "readme.md" {
		t.Fatalf("subList inattendu: %+v, err=%v", subList, err)
	}

	// Lecture avec Range
	resp, err := cli.GetObject(ctx, "Photos/readme.md", "bytes=0-6", "")
	if err != nil {
		t.Fatalf("GetObject Range: %v", err)
	}
	chunk, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(chunk) != "# Hello" {
		t.Fatalf("Range inattendu: status=%d chunk=%q", resp.StatusCode, string(chunk))
	}

	// Renommage
	dst, err := cli.RenameObject(ctx, "Photos/readme.md", "notes.md")
	if err != nil || dst != "Photos/notes.md" {
		t.Fatalf("RenameObject: dst=%q err=%v", dst, err)
	}

	// Suppression récursive du dossier
	removed, err := cli.DeletePrefix(ctx, "Photos/")
	if err != nil || removed < 1 {
		t.Fatalf("DeletePrefix: removed=%d err=%v", removed, err)
	}
	after, _ := cli.List(ctx, "")
	if len(after.Folders) != 0 {
		t.Fatalf("dossier encore présent après DeletePrefix: %+v", after)
	}
}

// TestSigV4OfficialAWSVectors vérifie notre signeur SigV4 bit-à-bit contre les vecteurs officiels AWS S3
// (https://docs.aws.amazon.com/AmazonS3/latest/API/sig-v4-header-based-auth.html).
func TestSigV4OfficialAWSVectors(t *testing.T) {
	cli, err := NewClient(Config{
		Endpoint:  "https://s3.amazonaws.com",
		Bucket:    "examplebucket",
		Region:    "us-east-1",
		AccessKey: "AKIAIOSFODNN7EXAMPLE",
		SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		PathStyle: false,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ts := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)

	// Vecteur officiel #1 : GET /test.txt avec Range: bytes=0-9
	req1, err := cli.newSignedRequestAt(
		context.Background(),
		http.MethodGet,
		"test.txt",
		nil,
		nil,
		0,
		sha256Hex(nil),
		map[string]string{"Range": "bytes=0-9"},
		ts,
	)
	if err != nil {
		t.Fatalf("newSignedRequestAt #1: %v", err)
	}
	want1 := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req1.Header.Get("Authorization"); got != want1 {
		t.Fatalf("SigV4 vecteur #1 mismatch:\ngot:  %s\nwant: %s", got, want1)
	}

	// Vecteur officiel #2 : GET /?max-keys=2&prefix=J (ListObjects)
	req2, err := cli.newSignedRequestAt(
		context.Background(),
		http.MethodGet,
		"",
		url.Values{"max-keys": {"2"}, "prefix": {"J"}},
		nil,
		0,
		sha256Hex(nil),
		nil,
		ts,
	)
	if err != nil {
		t.Fatalf("newSignedRequestAt #2: %v", err)
	}
	want2 := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"
	if got := req2.Header.Get("Authorization"); got != want2 {
		t.Fatalf("SigV4 vecteur #2 mismatch:\ngot:  %s\nwant: %s", got, want2)
	}
}

// TestS3SpecialCharsWireURI vérifie que les noms contenant parenthèses, crochets, +, espaces et accents
// sont envoyés exactement avec l'encodage SigV4 sur le réseau (pas réécrits par net/http),
// que req.URL.String() conserve bien scheme://host (pas de "https:/bucket/..."),
// et que PutObject signe le payload en SHA-256 (pas UNSIGNED-PAYLOAD).
func TestS3SpecialCharsWireURI(t *testing.T) {
	var observedURI, observedPayloadHash string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observedURI = r.RequestURI
		observedPayloadHash = r.Header.Get("X-Amz-Content-Sha256")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cli, err := NewClient(Config{
		Endpoint:  srv.URL,
		Bucket:    "mon-bucket",
		Region:    "us-east-1",
		AccessKey: "AKIA",
		SecretKey: "SECRET",
		PathStyle: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	req, err := cli.newSignedRequest(context.Background(), http.MethodPut, "Capture d'écran_20261216.png", nil, bytes.NewReader([]byte("ok")), 2, sha256Hex([]byte("ok")), nil)
	if err != nil {
		t.Fatalf("newSignedRequest: %v", err)
	}
	wantPrefix := srv.URL + "/mon-bucket/"
	if !strings.HasPrefix(req.URL.String(), wantPrefix) {
		t.Fatalf("req.URL.String() = %q, attendu préfixe %q", req.URL.String(), wantPrefix)
	}

	if err := cli.PutObject(context.Background(), "Été (2026) [v1+2].md", strings.NewReader("ok"), 2, "text/markdown"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	wantURI := "/mon-bucket/%C3%89t%C3%A9%20%282026%29%20%5Bv1%2B2%5D.md"
	if observedURI != wantURI {
		t.Fatalf("URI envoyée sur le réseau:\ngot:  %s\nwant: %s", observedURI, wantURI)
	}
	wantHash := sha256Hex([]byte("ok"))
	if observedPayloadHash != wantHash {
		t.Fatalf("X-Amz-Content-Sha256:\ngot:  %s\nwant: %s", observedPayloadHash, wantHash)
	}
}
