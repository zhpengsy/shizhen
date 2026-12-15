package media

import (
	"bytes"
	"image"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

func CopyImage(img image.Image) error {
	var buf bytes.Buffer
	if err := EncodeImage(&buf, img, "png"); err != nil {
		return err
	}
	return CopyEncodedPNG(buf.Bytes())
}

// Only called with the result of our own successful PNG encoder. Passing
// the PNG representation directly avoids decoding a whole screenshot for
// validation, while keeping MyGo's native paste formats and exit flush.
func CopyEncodedPNG(data []byte) error {
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
}
