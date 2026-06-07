package target

import (
	"fmt"
	"strconv"
)

// DataPayload simulates a processing payload
type DataPayload struct {
	ID    int
	Value string
}

// ProcessData incorrectly handles slices and strings, causing heavy heap allocations.
func ProcessData(limit int) []*DataPayload {
	// 1. Bottleneck: Not pre-allocating the slice capacity forces Go to
	// repeatedly grow and copy the underlying array on the heap.
	var results []*DataPayload

	for i := 0; i < limit; i++ {
		// 2. Bottleneck: Concat and strconv cause escape analysis to push things to the heap
		val := "item_" + strconv.Itoa(i)

		p := DataPayload{
			ID:    i,
			Value: val,
		}

		// 3. Bottleneck: Storing pointers to values created inside the loop scope
		// forces the compiler to allocate every single object on the heap.
		results = append(results, &p)
	}

	return results
}

// DummyFormat formats a message (useful for showing compiler escapes)
func DummyFormat(id int) string {
	return fmt.Sprintf("ID: %d", id)
}
