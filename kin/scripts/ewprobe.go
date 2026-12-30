// `bb eagerwin --loop`'s decline seam (D1970): copied into the Go host's
// `nome` package by kin/scripts/eagerwin, never into a release build (`bb
// bglazy` has its own in bglazy_order.go). It sets declineProbe (D1962), so
// the loop oracle's Go arm writes every loop's and production render's
// decline for the Rust, Java and C# arms to compare theirs with.
package nome

// ObserveDecline sets declineProbe: every eager document a window route
// declined, its reason and detail.
func ObserveDecline(f func(int32, int32)) { declineProbe = f }
