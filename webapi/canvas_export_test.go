package webapi

// SetCanvasBudgetForTest replaces the per-window canvas pixel budget and
// returns a function restoring it (tests only).
func SetCanvasBudgetForTest(n int64) (restore func()) {
	old := canvasBudget
	canvasBudget = n
	return func() { canvasBudget = old }
}

// CanvasDecodeImageForTest exposes the createImageBitmap(blob) decoder.
var CanvasDecodeImageForTest = decodeImageBytes
