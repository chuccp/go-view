package system

type DragDropHost interface {
	DragEnter(data ClipboardData, x, y float32) bool
	DragOver(data ClipboardData, x, y float32) bool
	DragLeave()
	Drop(data ClipboardData, x, y float32) bool
}
