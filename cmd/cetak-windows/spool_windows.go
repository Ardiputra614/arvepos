//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	winspool               = syscall.NewLazyDLL("winspool.drv")
	procOpenPrinter        = winspool.NewProc("OpenPrinterW")
	procClosePrinter       = winspool.NewProc("ClosePrinter")
	procStartDocPrinter    = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter      = winspool.NewProc("EndDocPrinter")
	procStartPagePrinter   = winspool.NewProc("StartPagePrinter")
	procEndPagePrinter     = winspool.NewProc("EndPagePrinter")
	procWritePrinter       = winspool.NewProc("WritePrinter")
	procEnumPrinters       = winspool.NewProc("EnumPrintersW")
	procGetDefaultPrinterW = winspool.NewProc("GetDefaultPrinterW")
)

type winSpooler struct{}

func newSpooler() spooler { return winSpooler{} }

// PRINTER_INFO_4W
type printerInfo4 struct {
	PrinterName *uint16
	ServerName  *uint16
	Attributes  uint32
}

// DOC_INFO_1W
type docInfo1 struct {
	DocName    *uint16
	OutputFile *uint16
	Datatype   *uint16
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for ptr := unsafe.Pointer(p); *(*uint16)(ptr) != 0; ptr = unsafe.Add(ptr, 2) {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

func (winSpooler) Printers() ([]string, string, error) {
	const flags = 2 | 4 // PRINTER_ENUM_LOCAL | PRINTER_ENUM_CONNECTIONS
	var needed, count uint32
	procEnumPrinters.Call(flags, 0, 4, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&count))) //nolint:errcheck
	var names []string
	if needed > 0 {
		buf := make([]byte, needed)
		ok, _, err := procEnumPrinters.Call(flags, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&count)))
		if ok == 0 {
			return nil, "", fmt.Errorf("EnumPrinters: %v", err)
		}
		infos := unsafe.Slice((*printerInfo4)(unsafe.Pointer(&buf[0])), count)
		for _, in := range infos {
			if name := utf16PtrToString(in.PrinterName); name != "" {
				names = append(names, name)
			}
		}
	}
	def := ""
	size := uint32(512)
	dbuf := make([]uint16, size)
	if ok, _, _ := procGetDefaultPrinterW.Call(uintptr(unsafe.Pointer(&dbuf[0])), uintptr(unsafe.Pointer(&size))); ok != 0 {
		def = syscall.UTF16ToString(dbuf)
	}
	return names, def, nil
}

func (winSpooler) PrintRaw(printer, title string, data []byte) error {
	name, err := syscall.UTF16PtrFromString(printer)
	if err != nil {
		return err
	}
	var h syscall.Handle
	if ok, _, e := procOpenPrinter.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&h)), 0); ok == 0 {
		return fmt.Errorf("printer tidak bisa dibuka (%v)", e)
	}
	defer procClosePrinter.Call(uintptr(h)) //nolint:errcheck
	doc, _ := syscall.UTF16PtrFromString(title)
	raw, _ := syscall.UTF16PtrFromString("RAW")
	di := docInfo1{DocName: doc, Datatype: raw}
	if job, _, e := procStartDocPrinter.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&di))); job == 0 {
		return fmt.Errorf("pekerjaan cetak tidak bisa dimulai (%v)", e)
	}
	defer procEndDocPrinter.Call(uintptr(h)) //nolint:errcheck
	if ok, _, e := procStartPagePrinter.Call(uintptr(h)); ok == 0 {
		return fmt.Errorf("halaman tidak bisa dimulai (%v)", e)
	}
	defer procEndPagePrinter.Call(uintptr(h)) //nolint:errcheck
	for off := 0; off < len(data); {
		var written uint32
		chunk := data[off:]
		if ok, _, e := procWritePrinter.Call(uintptr(h), uintptr(unsafe.Pointer(&chunk[0])), uintptr(len(chunk)), uintptr(unsafe.Pointer(&written))); ok == 0 || written == 0 {
			return fmt.Errorf("data tidak terkirim (%v)", e)
		}
		off += int(written)
	}
	return nil
}
