package mita

import "testing"

func TestParseBytes(t *testing.T) {
	cases := map[string]int64{
		"-":        0,
		"0B":       0,
		"512B":     512,
		"938.1MiB": 983669145,
		"4.0GiB":   4294967296,
		"1.5GB":    1500000000,
		"12.9MiB":  13526630,
	}
	for in, want := range cases {
		if got := ParseBytes(in); got != want {
			t.Errorf("ParseBytes(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseUsers(t *testing.T) {
	out := `User  LastActive  1DayDown  1DayUp  7DaysDown  7DaysUp  30DaysDown  30DaysUp
alice  2025-04-23T01:02:03Z  938.1MiB  12.9MiB  4.0GiB  31.8MiB  10.0GiB  100.0MiB
bob  -  0B  0B  0B  0B  0B  0B`
	users, err := ParseUsers(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 {
		t.Fatalf("got %d users, want 2", len(users))
	}
	if users[0].Username != "alice" || users[0].LastActive != "2025-04-23T01:02:03Z" {
		t.Fatalf("unexpected first row: %+v", users[0])
	}
	if users[0].Down1d != ParseBytes("938.1MiB") || users[0].Up30d != ParseBytes("100.0MiB") {
		t.Fatalf("unexpected traffic: %+v", users[0])
	}
	if users[1].LastActive != "-" || users[1].Down30d != 0 {
		t.Fatalf("unexpected second row: %+v", users[1])
	}
}

func TestParseQuotas(t *testing.T) {
	out := `User  Days  Limit  Usage
alice  30  10.0GiB  4.0GiB`
	q, err := ParseQuotas(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(q) != 1 || q[0].Days != 30 || q[0].Limit != ParseBytes("10.0GiB") {
		t.Fatalf("unexpected quotas: %+v", q)
	}
}

func TestParseConnections(t *testing.T) {
	out := `SessionID  Protocol  Local  Remote  State  RecvQ+Buf  SendQ+Buf  LastRecv  LastSend
3078661580  TCP  0.0.0.0:42242  203.0.113.5:5555  ESTABLISHED  0+0  0+0  0s (31)  0s (28)`
	c, err := ParseConnections(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 1 || c[0].SessionID != "3078661580" || c[0].State != "ESTABLISHED" {
		t.Fatalf("unexpected connections: %+v", c)
	}
}

func TestHumanBytes(t *testing.T) {
	if got := HumanBytes(1024); got != "1.0 KiB" {
		t.Fatalf("HumanBytes(1024) = %q", got)
	}
	if got := HumanBytes(0); got != "0 B" {
		t.Fatalf("HumanBytes(0) = %q", got)
	}
}
