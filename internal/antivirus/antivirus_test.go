package antivirus

import "testing"

func TestParseClamscanBatchOutput(t *testing.T) {
	raw := "" +
		"/data/storage/a/clean.txt: OK\n" +
		"/data/storage/b/eicar.com: Eicar-Signature FOUND\n" +
		"/data/storage/c/trojan.exe: Win.Trojan.Agent:1234 FOUND\n" +
		"/data/storage/d/path:with:colon.bin: Pdf.Exploit:CVE-2024 FOUND\n"

	got := parseClamscanBatchOutput(raw)
	if len(got) != 3 {
		t.Fatalf("len(got) = %d, want 3 (%v)", len(got), got)
	}
	if got["/data/storage/b/eicar.com"] != "Eicar-Signature" {
		t.Errorf("eicar sig = %q", got["/data/storage/b/eicar.com"])
	}
	if got["/data/storage/c/trojan.exe"] != "Win.Trojan.Agent:1234" {
		t.Errorf("trojan sig = %q, want Win.Trojan.Agent:1234", got["/data/storage/c/trojan.exe"])
	}
	if got["/data/storage/d/path:with:colon.bin"] != "Pdf.Exploit:CVE-2024" {
		t.Errorf("colon path sig = %q, want Pdf.Exploit:CVE-2024", got["/data/storage/d/path:with:colon.bin"])
	}
}

func TestParseClamscanSignature(t *testing.T) {
	got := parseClamscanSignature("stdin: Win.Trojan.Agent:1234 FOUND\n")
	if got != "Win.Trojan.Agent:1234" {
		t.Fatalf("got %q, want Win.Trojan.Agent:1234", got)
	}
}
