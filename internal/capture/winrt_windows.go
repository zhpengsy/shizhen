package capture

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comBase        = windows.NewLazySystemDLL("combase.dll")
	roInitialize   = comBase.NewProc("RoInitialize")
	roUninitialize = comBase.NewProc("RoUninitialize")
	roFactory      = comBase.NewProc("RoGetActivationFactory")
	createString   = comBase.NewProc("WindowsCreateString")
	deleteString   = comBase.NewProc("WindowsDeleteString")
	stringBuffer   = comBase.NewProc("WindowsGetStringRawBuffer")
)

const (
	asyncStatus  = 7
	asyncCancel  = 9
	asyncResults = 8
)

type rtObject uintptr

func rtError(hr uintptr) error {
	if failed(hr) {
		return fmt.Errorf("Windows 组件调用失败 (0x%08X)", uint32(hr))
	}
	return nil
}

func (o rtObject) release() {
	call(uintptr(o), comRelease)
}

// Keep the output pointer stable while appending it to a WinRT call.
//
//go:uintptrescapes
func rtCallOut(o rtObject, slot int, out uintptr, args []uintptr) uintptr {
	return call(uintptr(o), slot, append(args, out)...)
}

//go:uintptrescapes
func (o rtObject) get(slot int, args ...uintptr) (rtObject, error) {
	var value rtObject
	hr := rtCallOut(o, slot, uintptr(unsafe.Pointer(&value)), args)
	if err := rtError(hr); err != nil {
		return 0, err
	}
	if value == 0 {
		return 0, errors.New("Windows 组件未返回结果")
	}
	return value, nil
}

func rtFactory(class, iid string) (rtObject, error) {
	id, err := windows.GUIDFromString(iid)
	if err != nil {
		return 0, err
	}
	h, err := rtString(class)
	if err != nil {
		return 0, err
	}
	defer deleteString.Call(h)
	var f rtObject
	hr, _, _ := roFactory.Call(h, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&f)))
	if failed(hr) || f == 0 {
		return 0, fmt.Errorf("当前系统无法使用 %s", class)
	}
	return f, nil
}

func rtString(value string) (uintptr, error) {
	name, err := windows.UTF16FromString(value)
	if err != nil {
		return 0, err
	}
	var h uintptr
	hr, _, _ := createString.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)-1), uintptr(unsafe.Pointer(&h)))
	if failed(hr) {
		return 0, rtError(hr)
	}

	return h, nil
}

func awaitObject(ctx context.Context, op rtObject) (rtObject, error) {
	if err := awaitOperation(ctx, op); err != nil {
		return 0, err
	}
	return op.get(asyncResults)
}

// IAsyncInfo has the same status and cancellation slots for operations
// with or without progress. Wait for a cancelled writer to close its file.
func awaitOperation(ctx context.Context, op rtObject) error {
	iid := windows.GUID{Data1: 0x36, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	info, err := op.get(0, uintptr(unsafe.Pointer(&iid)))
	if err != nil {
		return err
	}
	defer info.release()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	cancel := ctx.Done()
	for {
		var status int32
		if err := rtError(call(uintptr(info), asyncStatus, uintptr(unsafe.Pointer(&status)))); err != nil {
			return err
		}
		if status != 0 {
			return ctx.Err()
		} // GetResults reports operation failures.
		select {
		case <-cancel:
			call(uintptr(info), asyncCancel)
			cancel = nil
		case <-tick.C:
		}
	}
}
