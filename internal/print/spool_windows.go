//go:build windows

package print

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	winspool            = syscall.NewLazyDLL("winspool.drv")
	procOpenPrinterW    = winspool.NewProc("OpenPrinterW")
	procClosePrinter    = winspool.NewProc("ClosePrinter")
	procStartDocPrinter = winspool.NewProc("StartDocPrinterW")
	procStartPage       = winspool.NewProc("StartPagePrinter")
	procWritePrinter    = winspool.NewProc("WritePrinter")
	procEndPage         = winspool.NewProc("EndPagePrinter")
	procEndDoc          = winspool.NewProc("EndDocPrinter")
)

type docInfo1 struct {
	DocName    *uint16
	OutputFile *uint16
	Datatype   *uint16
}

func spoolPrint(queue string, payload []byte) error {
	if queue == "" {
		return fmt.Errorf("printer queue name is required")
	}
	name, err := syscall.UTF16PtrFromString(queue)
	if err != nil {
		return err
	}
	var handle syscall.Handle
	if ret, _, callErr := procOpenPrinterW.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&handle)), 0); ret == 0 {
		return fmt.Errorf("open printer %q: %v", queue, callErr)
	}
	defer procClosePrinter.Call(uintptr(handle))

	docName, _ := syscall.UTF16PtrFromString("SLD label")
	datatype, _ := syscall.UTF16PtrFromString("RAW")
	info := docInfo1{DocName: docName, Datatype: datatype}
	if ret, _, callErr := procStartDocPrinter.Call(uintptr(handle), 1, uintptr(unsafe.Pointer(&info))); ret == 0 {
		return fmt.Errorf("start document: %v", callErr)
	}
	defer procEndDoc.Call(uintptr(handle))
	procStartPage.Call(uintptr(handle))
	defer procEndPage.Call(uintptr(handle))

	var written uint32
	if len(payload) > 0 {
		if ret, _, callErr := procWritePrinter.Call(uintptr(handle), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), uintptr(unsafe.Pointer(&written))); ret == 0 {
			return fmt.Errorf("write printer: %v", callErr)
		}
	}
	if int(written) != len(payload) {
		return fmt.Errorf("short write: %d of %d bytes", written, len(payload))
	}
	return nil
}

func spoolCheck(queue string) error {
	if queue == "" {
		return fmt.Errorf("printer queue name is required")
	}
	name, err := syscall.UTF16PtrFromString(queue)
	if err != nil {
		return err
	}
	var handle syscall.Handle
	if ret, _, callErr := procOpenPrinterW.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&handle)), 0); ret == 0 {
		return fmt.Errorf("open printer %q: %v", queue, callErr)
	}
	procClosePrinter.Call(uintptr(handle))
	return nil
}
