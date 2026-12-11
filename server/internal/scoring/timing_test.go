package scoring

import "testing"

func TestDelayCredit(t *testing.T) {
	cases := []struct{ rtt, margin, cap, want int }{
		{100, 50, 1000, 100},   // 50 one-way + 50
		{0, 50, 1000, 50},      // margin only
		{5000, 50, 1000, 1000}, // capped
		{-10, 50, 1000, 50},    // junk rtt
		{100, -5, 1000, 50},    // junk margin
		{100, 50, 0, 0},        // cap of zero disables the credit
	}
	for _, c := range cases {
		if got := DelayCredit(c.rtt, c.margin, c.cap); got != c.want {
			t.Errorf("DelayCredit(%d,%d,%d) = %d, want %d", c.rtt, c.margin, c.cap, got, c.want)
		}
	}
}

func TestClampElapsed(t *testing.T) {
	cases := []struct {
		name                       string
		claimed, server, credit, w int
	}{
		{"honest, in window", 4900, 5000, 150, 4900},
		{"claims faster than possible", 100, 5000, 150, 4850},
		{"claims slower than real", 9000, 5000, 150, 5000},
		{"exactly at upper bound", 5000, 5000, 150, 5000},
		{"exactly at lower bound", 4850, 5000, 150, 4850},
		{"credit larger than elapsed floors at zero", 0, 100, 500, 0},
		{"negative claim", -50, 100, 500, 0},
		{"answer before start (negative server time)", 10, -20, 100, 0},
		{"negative credit treated as zero", 100, 5000, -1, 5000},
	}
	for _, c := range cases {
		if got := ClampElapsed(c.claimed, c.server, c.credit); got != c.w {
			t.Errorf("%s: got %d want %d", c.name, got, c.w)
		}
	}
}

// A cheater who reports 0 ms can gain at most `credit` ms of speed.
func TestClampBoundsCheating(t *testing.T) {
	for server := 0; server <= 20000; server += 137 {
		for _, credit := range []int{0, 50, 150, 1000} {
			used := ClampElapsed(0, server, credit)
			if server-used > credit {
				t.Fatalf("server=%d credit=%d used=%d: shaved more than the credit", server, credit, used)
			}
			if used > server {
				t.Fatalf("used %d exceeds real elapsed %d", used, server)
			}
		}
	}
}

func TestAccept(t *testing.T) {
	if !Accept(0, 20000) || !Accept(20000, 20000) {
		t.Error("boundaries should be accepted")
	}
	if Accept(20001, 20000) || Accept(-1, 20000) {
		t.Error("out of range accepted")
	}
}

// A slightly-late arrival whose claim is on time is accepted thanks to the credit.
func TestLateArrivalWithinCredit(t *testing.T) {
	const T = 20000
	credit := DelayCredit(200, 50, 1000) // 150
	used := ClampElapsed(T-10, T+100, credit)
	if !Accept(used, T) {
		t.Errorf("answer sent in time but delayed by the network was rejected (used=%d)", used)
	}
	// ...but not if it arrives later than the credit can explain.
	used = ClampElapsed(T-10, T+5000, credit)
	if Accept(used, T) {
		t.Errorf("hopelessly late answer accepted (used=%d)", used)
	}
}
