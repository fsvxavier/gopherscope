// File delta.go holds delta, the subtraction of two profiles of one kind: b minus a, stack by stack (RFC-0003 §5 R8, RFC-0002 §5 R5).

package analysis

import "github.com/google/pprof/profile"

// delta returns b − a. It copies a, negates its values and merges the copy with b, so a stack that is only in b keeps its value and a
// stack whose result is negative keeps the negative value, which shows a reduction (R8). Example: a has [f]=100 and b has [f]=180 and
// [g]=7, so the delta has [f]=80 and [g]=7. Samples are combined by profile.Merge, which drops only the samples that are all zero.
// Neither a nor b is changed.
func delta(a, b *profile.Profile) (*profile.Profile, error) {
	neg := a.Copy()
	neg.Scale(-1)
	return profile.Merge([]*profile.Profile{neg, b})
}
