//go:build darwin

package cocoa

import (
	"errors"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

var _ system.RichClipboardBackend = (*Platform)(nil)

// ReadClipboard reads requested MIME formats from NSPasteboard.
func (p *Platform) ReadClipboard(formats []string) (system.ClipboardData, error) {
	if err := ensureAppKitRuntime(); err != nil {
		return system.ClipboardData{}, err
	}
	pasteboard := objc.ID(objc.GetClass("NSPasteboard")).Send(selector("generalPasteboard"))
	if pasteboard == 0 {
		return system.ClipboardData{}, errors.New("goview: NSPasteboard unavailable")
	}
	return readPasteboardData(pasteboard, formats)
}

func readPasteboardData(pasteboard objc.ID, formats []string) (system.ClipboardData, error) {
	if len(formats) == 0 {
		formats = []string{"text/plain", "text/html", "image/png", "text/uri-list"}
	}
	result := system.ClipboardData{}
	for _, mime := range formats {
		typeName := clipboardPasteboardType(mime)
		if typeName == "" {
			continue
		}
		data := pasteboard.Send(selector("dataForType:"), nsString(typeName))
		if data != 0 {
			result.Items = append(result.Items, system.ClipboardItem{
				MIME: mime,
				Data: nsDataBytes(data),
			})
			continue
		}
		value := pasteboard.Send(selector("stringForType:"), nsString(typeName))
		if value != 0 {
			result.Items = append(result.Items, system.ClipboardItem{
				MIME: mime,
				Data: []byte(stringFromID(value)),
			})
		}
	}
	files := pasteboard.Send(
		selector("propertyListForType:"),
		nsString("NSFilenamesPboardType"),
	)
	if files != 0 {
		count := objc.Send[uint64](files, selector("count"))
		for index := uint64(0); index < count; index++ {
			value := files.Send(selector("objectAtIndex:"), index)
			if value != 0 {
				result.Files = append(result.Files, stringFromID(value))
			}
		}
	}
	return result, nil
}

// WriteClipboard replaces NSPasteboard with all supplied representations.
func (p *Platform) WriteClipboard(data system.ClipboardData) error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	pasteboard := objc.ID(objc.GetClass("NSPasteboard")).Send(selector("generalPasteboard"))
	if pasteboard == 0 {
		return errors.New("goview: NSPasteboard unavailable")
	}
	types := objc.ID(objc.GetClass("NSMutableArray")).Send(
		selector("arrayWithCapacity:"),
		uint64(len(data.Items)+1),
	)
	for _, item := range data.Items {
		typeName := clipboardPasteboardType(item.MIME)
		if typeName == "" {
			typeName = item.MIME
		}
		types.Send(selector("addObject:"), nsString(typeName))
	}
	if len(data.Files) > 0 {
		types.Send(selector("addObject:"), nsString("NSFilenamesPboardType"))
	}
	pasteboard.Send(selector("clearContents"))
	if pasteboard.Send(selector("declareTypes:owner:"), types, objc.ID(0)) == 0 {
		return errors.New("goview: NSPasteboard declareTypes failed")
	}
	for _, item := range data.Items {
		typeName := clipboardPasteboardType(item.MIME)
		if typeName == "" {
			typeName = item.MIME
		}
		var pointer unsafe.Pointer
		if len(item.Data) > 0 {
			pointer = unsafe.Pointer(&item.Data[0])
		}
		nsData := objc.ID(objc.GetClass("NSData")).Send(
			selector("dataWithBytes:length:"),
			pointer,
			uint64(len(item.Data)),
		)
		if nsData == 0 || pasteboard.Send(
			selector("setData:forType:"),
			nsData,
			nsString(typeName),
		) == 0 {
			return errors.New("goview: NSPasteboard write failed")
		}
	}
	if len(data.Files) > 0 {
		array := objc.ID(objc.GetClass("NSMutableArray")).Send(
			selector("arrayWithCapacity:"),
			uint64(len(data.Files)),
		)
		for _, path := range data.Files {
			array.Send(selector("addObject:"), nsString(path))
		}
		if pasteboard.Send(
			selector("setPropertyList:forType:"),
			array,
			nsString("NSFilenamesPboardType"),
		) == 0 {
			return errors.New("goview: NSPasteboard file list write failed")
		}
	}
	return nil
}

// ClearClipboard empties NSPasteboard.
func (p *Platform) ClearClipboard() error {
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	pasteboard := objc.ID(objc.GetClass("NSPasteboard")).Send(selector("generalPasteboard"))
	if pasteboard == 0 {
		return errors.New("goview: NSPasteboard unavailable")
	}
	pasteboard.Send(selector("clearContents"))
	return nil
}

func clipboardPasteboardType(mime string) string {
	switch mime {
	case "text/plain":
		return "public.utf8-plain-text"
	case "text/html":
		return "public.html"
	case "image/png":
		return "public.png"
	case "image/tiff":
		return "public.tiff"
	case "text/uri-list":
		return "public.file-url"
	default:
		if len(mime) > 0 && mime[0] == ':' {
			return ""
		}
		return mime
	}
}

func nsDataBytes(data objc.ID) []byte {
	length := objc.Send[uint64](data, selector("length"))
	if length == 0 {
		return nil
	}
	pointer := objc.Send[uintptr](data, selector("bytes"))
	if pointer == 0 {
		return nil
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&pointer))
	bytes := unsafe.Slice((*byte)(base), int(length))
	return append([]byte(nil), bytes...)
}
