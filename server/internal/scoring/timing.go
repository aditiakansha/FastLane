package scoring

// Defaults for the network-delay credit (docs/SCORING.md section 1.1).
const (
	DefaultDelayMarginMS = 50
	DefaultDelayCapMS    = 1_000
)

// DelayCredit is how much faster than the server-measured time a phone may
// claim to have been: half its measured round trip (the one-way delay) plus a
// small margin, capped so a lying client can gain at most capMS.
func DelayCredit(rttMS, marginMS, capMS int) int {
	if rttMS < 0 {
		rttMS = 0
	}
	if marginMS < 0 {
		marginMS = 0
	}
	credit := rttMS/2 + marginMS
	if credit > capMS {
		credit = capMS
	}
	if credit < 0 {
		credit = 0
	}
	return credit
}

// ClampElapsed validates the elapsed time a phone claims. serverElapsedMS is
// the server's own measurement (answer arrival minus the question's scheduled
// start). The claim can never exceed real elapsed time, and can never be
// shorter than real elapsed time minus creditMS:
//
//	used = clamp(claimed, serverElapsed - credit, serverElapsed)
//
// All three results are floored at 0.
func ClampElapsed(claimedMS, serverElapsedMS, creditMS int) int {
	hi := serverElapsedMS
	if hi < 0 {
		hi = 0
	}
	if creditMS < 0 {
		creditMS = 0
	}
	lo := hi - creditMS
	if lo < 0 {
		lo = 0
	}
	switch {
	case claimedMS < lo:
		return lo
	case claimedMS > hi:
		return hi
	default:
		return claimedMS
	}
}

// Accept reports whether a validated time is within the question's timer.
// Anything else is stored as a late answer worth 0 points.
func Accept(usedMS, durationMS int) bool {
	return usedMS >= 0 && usedMS <= durationMS
}
