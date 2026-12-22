package barcode

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
)

// mapFunc maps from a pixel of the scaled barcode to the pixel (wx, wy)
// of the wrapped barcode it shows. ok is false for the fill around the barcode.
type mapFunc func(x, y int) (wx, wy int, ok bool)

type scaledBarcode struct {
	wrapped   Barcode
	mapFunc   mapFunc
	rect      image.Rectangle
	fill      color.Color
	indexes   []uint8 // palette index for each pixel of wrapped barcode
	stride    int     // width of the wrapped barcode
	fillIndex uint8   // palette index of pixels outside of wrapped barcode
}

type intCSscaledBC struct {
	scaledBarcode
}

var (
	_ image.PalettedImage = (*scaledBarcode)(nil)
	_ image.PalettedImage = (*intCSscaledBC)(nil)
)

func (bc *scaledBarcode) Content() string {
	return bc.wrapped.Content()
}

func (bc *scaledBarcode) Metadata() Metadata {
	return bc.wrapped.Metadata()
}

func (bc *scaledBarcode) ColorModel() color.Model {
	return bc.wrapped.ColorModel()
}

func (bc *scaledBarcode) Bounds() image.Rectangle {
	return bc.rect
}

func (bc *scaledBarcode) At(x, y int) color.Color {
	wx, wy, ok := bc.mapFunc(x, y)
	if !ok {
		return bc.fill
	}
	return bc.wrapped.At(wx, wy)
}

// ColorIndexAt implements [image.PalettedImage].
func (bc *scaledBarcode) ColorIndexAt(x, y int) uint8 {
	wx, wy, ok := bc.mapFunc(x, y)
	if !ok || bc.indexes == nil {
		return bc.fillIndex
	}
	return bc.indexes[wy*bc.stride+wx]
}

// paletteIndex returns the index of the palette color nearest to c.
func paletteIndex(palette color.Palette, c color.Color) uint8 {
	// palettes larger than 256 entries can not be addressed by a uint8 index
	// and are not renderable, so those fall back to the first entry.
	if idx := palette.Index(c); idx >= 0 && idx <= 255 {
		return uint8(idx)
	}
	return 0
}

func (bc *intCSscaledBC) CheckSum() int {
	if cs, ok := bc.wrapped.(BarcodeIntCS); ok {
		return cs.CheckSum()
	}
	return 0
}

// Scale returns a resized barcode with the given width and height.
func Scale(bc Barcode, width, height int) (Barcode, error) {
	var fill color.Color
	if v, ok := bc.(BarcodeColor); ok {
		fill = v.ColorScheme().Background
	} else {
		fill = color.White
	}
	return ScaleWithFill(bc, width, height, fill)
}

// ScaleWithFill returns a resized barcode with the given width and height,
// with fill as the padding around it.
//
// The result keeps the barcode's [color.Model], so the fill is encoded as
// that model's conversion of it. To keep a fill such as [color.Transparent],
// use a model that holds it, such as [ColorScheme32] or a palette that
// includes it.
func ScaleWithFill(bc Barcode, width, height int, fill color.Color) (Barcode, error) {
	switch bc.Metadata().Dimensions {
	case 1:
		return scale1DCode(bc, width, height, fill)
	case 2:
		return scale2DCode(bc, width, height, fill)
	}

	return nil, errors.New("unsupported barcode format")
}

func newScaledBC(wrapped Barcode, mapFunc mapFunc, rect image.Rectangle, fill color.Color) Barcode {
	result := &scaledBarcode{
		wrapped: wrapped,
		mapFunc: mapFunc,
		rect:    rect,
		fill:    fill,
	}
	palette, _ := wrapped.ColorModel().(color.Palette)
	if palette != nil {
		result.fillIndex = paletteIndex(palette, fill)
		w, h := wrapped.Bounds().Dx(), wrapped.Bounds().Dy()
		result.stride = w
		result.indexes = make([]uint8, 0, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				result.indexes = append(result.indexes, paletteIndex(palette, wrapped.At(x, y)))
			}
		}
	}

	if _, ok := wrapped.(BarcodeIntCS); ok {
		return &intCSscaledBC{*result}
	}
	return result
}

func scale2DCode(bc Barcode, width, height int, fill color.Color) (Barcode, error) {
	orgBounds := bc.Bounds()
	orgWidth := orgBounds.Max.X - orgBounds.Min.X
	orgHeight := orgBounds.Max.Y - orgBounds.Min.Y

	factor := int(math.Min(float64(width)/float64(orgWidth), float64(height)/float64(orgHeight)))
	if factor <= 0 {
		return nil, fmt.Errorf("can not scale barcode to an image smaller than %dx%d", orgWidth, orgHeight)
	}

	offsetX := (width - (orgWidth * factor)) / 2
	offsetY := (height - (orgHeight * factor)) / 2

	mapFunc := func(x, y int) (int, int, bool) {
		if x < offsetX || y < offsetY {
			return 0, 0, false
		}
		x = (x - offsetX) / factor
		y = (y - offsetY) / factor
		if x >= orgWidth || y >= orgHeight {
			return 0, 0, false
		}
		return x, y, true
	}

	return newScaledBC(
		bc,
		mapFunc,
		image.Rect(0, 0, width, height),
		fill,
	), nil
}

func scale1DCode(bc Barcode, width, height int, fill color.Color) (Barcode, error) {
	orgBounds := bc.Bounds()
	orgWidth := orgBounds.Max.X - orgBounds.Min.X
	factor := int(float64(width) / float64(orgWidth))

	if factor <= 0 {
		return nil, fmt.Errorf("can not scale barcode to an image smaller than %dx1", orgWidth)
	}
	offsetX := (width - (orgWidth * factor)) / 2

	mapFunc := func(x, y int) (int, int, bool) {
		if x < offsetX {
			return 0, 0, false
		}
		x = (x - offsetX) / factor

		if x >= orgWidth {
			return 0, 0, false
		}
		return x, 0, true
	}

	return newScaledBC(
		bc,
		mapFunc,
		image.Rect(0, 0, width, height),
		fill,
	), nil
}
