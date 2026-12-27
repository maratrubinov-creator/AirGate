package main

import (
	"os"
	"testing"
)

func TestPerformance(t *testing.T) {
	dir := t.TempDir()
	if p := readPerformance(dir); p.Load != nil || p.CPU != nil || p.Goroutines < 1 {
		t.Fatal("missing metrics")
	}
	os.Mkdir(dir+"/pressure", 0o700)
	os.WriteFile(dir+"/loadavg", []byte("0.12 1.10 2.00 2/100 1234\n"), 0o600)
	os.WriteFile(dir+"/pressure/cpu", []byte("some avg10=2.40 avg60=4.01\nfull avg10=3\n"), 0o600)
	os.WriteFile(dir+"/pressure/io", []byte("some avg10=0\n"), 0o600)
	os.WriteFile(dir+"/pressure/memory", []byte("some avg10=NaN\n"), 0o600)
	p := readPerformance(dir)
	if p.Load == nil || p.Load[1] != 1.1 || p.IO == nil || *p.IO != 0 || p.Memory != nil || p.CPU == nil || *p.CPU != 2.4 {
		t.Fatal("incorrect metrics")
	}
}
