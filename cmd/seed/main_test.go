package main

import (
	"errors"
	"flag"
	"io"
	"strings"
	"testing"
	"time"
)

func TestOptions(t *testing.T) {
	for _, s := range []string{"", "-mode=other", "-mode=demo -views=0", "-mode=demo -batch-size=-1", "-mode=benchmark -views=99999", "-mode=demo -base-date=2026-02-29", "-mode=demo extra", "-mode=demo -seed=abc", "-mode=demo -unknown"} {
		if _, err := parseOptions(strings.Fields(s), io.Discard); err == nil {
			t.Error(s)
		}
	}
	if _, e := parseOptions([]string{"-h"}, io.Discard); !errors.Is(e, flag.ErrHelp) {
		t.Fatal(e)
	}
	for m, n := range map[string]int{"demo": 5000, "benchmark": 100000} {
		o, e := parseOptions([]string{"-mode=" + m}, io.Discard)
		if e != nil || o.views != n || o.seed != 42 || o.batchSize != 1000 || o.baseDate.Format(time.RFC3339) != "2026-12-01T00:00:00+03:00" {
			t.Fatal(o, e)
		}
	}
	o, e := parseOptions(strings.Fields("-mode=benchmark -seed=0 -batch-size=500 -views=500000 -base-date=2024-02-29"), io.Discard)
	if e != nil || o.views != 500000 || o.seed != 0 || o.batchSize != 500 || o.baseDate.Day() != 29 {
		t.Fatal(o, e)
	}
}
