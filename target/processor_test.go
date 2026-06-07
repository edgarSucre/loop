package target

import "testing"

func BenchmarkProcessorData(b *testing.B) {
	for b.Loop() {
		ProcessData(1000)
	}
}
