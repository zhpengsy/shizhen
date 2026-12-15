package capture

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows.Media.Ocr runs in the short-lived OCR helper. All WinRT calls
// and releases stay on its MTA thread. No CGo or external runtime needed.
var (
	comBase        = windows.NewLazySystemDLL("combase.dll")
	roInitialize   = comBase.NewProc("RoInitialize")
	roUninitialize = comBase.NewProc("RoUninitialize")
	roFactory      = comBase.NewProc("RoGetActivationFactory")
	createString   = comBase.NewProc("WindowsCreateString")
	deleteString   = comBase.NewProc("WindowsDeleteString")
	stringBuffer   = comBase.NewProc("WindowsGetStringRawBuffer")
)

// WinRT interfaces start after IUnknown and IInspectable (slots 0..5).
const (
	ocrMaxDimension   = 6
	ocrFromProfile    = 10
	ocrRecognizeAsync = 6
	ocrLines          = 6
	ocrWords          = 6
	wordBounds        = 6
	wordText          = 7
	vectorAt          = 6
	vectorSize        = 7
	asyncStatus       = 7
	asyncCancel       = 9
	asyncResults      = 8
	bufferFromArray   = 9
	bitmapFromBuffer  = 9
	gray8             = 62
)

type rtObject uintptr

func rtError(hr uintptr) error {
	if failed(hr) {
		return fmt.Errorf("Windows 文字识别失败 (0x%08X)", uint32(hr))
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
		return 0, errors.New("Windows 文字识别组件不可用")
	}
	return value, nil
}

func rtFactory(class, iid string) (rtObject, error) {
	id, err := windows.GUIDFromString(iid)
	if err != nil {
		return 0, err
	}
	name, err := windows.UTF16FromString(class)
	if err != nil {
		return 0, err
	}
	var h uintptr
	hr, _, _ := createString.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)-1), uintptr(unsafe.Pointer(&h)))
	if failed(hr) {
		return 0, rtError(hr)
	}
	defer deleteString.Call(h)
	var f rtObject
	hr, _, _ = roFactory.Call(h, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&f)))
	if failed(hr) || f == 0 {
		return 0, errors.New("当前系统无法使用 Windows 文字识别")
	}
	return f, nil
}

func (o rtObject) count() (uint32, error) {
	var n uint32
	err := rtError(call(uintptr(o), vectorSize, uintptr(unsafe.Pointer(&n))))
	return n, err
}

func ocrBitmap(img *image.Gray) (rtObject, error) {
	bufFactory, err := rtFactory("Windows.Security.Cryptography.CryptographicBuffer", "{320B7E22-3CB0-4CDF-8663-1D28910065EB}")
	if err != nil {
		return 0, err
	}
	defer bufFactory.release()
	// CreateFromByteArray copies the packed grayscale pixels into an IBuffer.
	buf, err := bufFactory.get(bufferFromArray, uintptr(len(img.Pix)), uintptr(unsafe.Pointer(&img.Pix[0])))
	if err != nil {
		return 0, err
	}
	defer buf.release()
	bmpFactory, err := rtFactory("Windows.Graphics.Imaging.SoftwareBitmap", "{DF0385DB-672F-4A9D-806E-C2442F343E86}")
	if err != nil {
		return 0, err
	}
	defer bmpFactory.release()
	return bmpFactory.get(bitmapFromBuffer, uintptr(buf), gray8, uintptr(img.Rect.Dx()), uintptr(img.Rect.Dy()))
}

func awaitOCR(ctx context.Context, op rtObject) (rtObject, error) {
	// IAsyncInfo is a separate interface on IAsyncOperation<OcrResult>.
	iid := windows.GUID{Data1: 0x36, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	info, err := op.get(0, uintptr(unsafe.Pointer(&iid)))
	if err != nil {
		return 0, err
	}
	defer info.release()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		var status int32
		if err := rtError(call(uintptr(info), asyncStatus, uintptr(unsafe.Pointer(&status)))); err != nil {
			return 0, err
		}
		if status != 0 {
			return op.get(asyncResults)
		}
		select {
		case <-ctx.Done():
			call(uintptr(info), asyncCancel)
			return 0, ctx.Err()
		case <-tick.C:
		}
	}
}

func readOCRWord(word rtObject) (ocrWord, error) {
	var out ocrWord
	if err := rtError(call(uintptr(word), wordBounds, uintptr(unsafe.Pointer(&out.box)))); err != nil {
		return out, err
	}
	var h uintptr
	if err := rtError(call(uintptr(word), wordText, uintptr(unsafe.Pointer(&h)))); err != nil || h == 0 {
		return out, err
	}
	defer deleteString.Call(h)
	var n uint32
	buf, _, _ := stringBuffer.Call(h, uintptr(unsafe.Pointer(&n)))
	out.text = windows.UTF16ToString(unsafe.Slice((*uint16)(cptr(buf)), n))
	return out, nil
}

func readOCRLine(line rtObject) (string, error) {
	words, err := line.get(ocrWords)
	if err != nil {
		return "", err
	}
	defer words.release()
	n, err := words.count()
	if err != nil {
		return "", err
	}
	row := make([]ocrWord, 0, n)
	for i := range n {
		word, err := words.get(vectorAt, uintptr(i))
		if err != nil {
			return "", err
		}
		w, err := readOCRWord(word)
		word.release()
		if err != nil {
			return "", err
		}
		if w.text != "" {
			row = append(row, w)
		}
	}
	return joinOCRWords(row), nil
}

func recognizePage(ctx context.Context, engine rtObject, img *image.Gray) ([]string, error) {
	bmp, err := ocrBitmap(img)
	if err != nil {
		return nil, err
	}
	defer bmp.release()
	op, err := engine.get(ocrRecognizeAsync, uintptr(bmp))
	if err != nil {
		return nil, err
	}
	defer op.release()
	res, err := awaitOCR(ctx, op)
	if err != nil {
		return nil, err
	}
	defer res.release()
	lines, err := res.get(ocrLines)
	if err != nil {
		return nil, err
	}
	defer lines.release()
	n, err := lines.count()
	if err != nil {
		return nil, err
	}
	rows := make([]string, 0, n)
	for i := range n {
		line, err := lines.get(vectorAt, uintptr(i))
		if err != nil {
			return nil, err
		}
		text, err := readOCRLine(line)
		line.release()
		if err != nil {
			return nil, err
		}
		if text != "" {
			rows = append(rows, text)
		}
	}
	return rows, nil
}

// RecognizeText uses the user's installed Windows OCR languages.
func RecognizeText(ctx context.Context, img *image.Gray) (string, error) {
	if img == nil || img.Rect.Empty() || img.Stride != img.Rect.Dx() || len(img.Pix) != img.Stride*img.Rect.Dy() {
		return "", errors.New("文字识别图片无效")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := roInitialize.Call(1) // RO_INIT_MULTITHREADED
	if failed(hr) {
		return "", rtError(hr)
	}
	defer roUninitialize.Call()
	f, err := rtFactory("Windows.Media.Ocr.OcrEngine", "{5BFFA85A-3384-3540-9940-699120D428A8}")
	if err != nil {
		return "", err
	}
	defer f.release()
	var limit uint32
	if err := rtError(call(uintptr(f), ocrMaxDimension, uintptr(unsafe.Pointer(&limit)))); err != nil {
		return "", err
	}
	engine, err := f.get(ocrFromProfile)
	if err != nil {
		return "", errors.New("请在 Windows 语言设置中安装对应的文字识别组件")
	}
	defer engine.release()
	return recognizePages(ctx, img, int(limit), func(page *image.Gray) ([]string, error) {
		return recognizePage(ctx, engine, page)
	})
}
