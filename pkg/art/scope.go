package art

import (
	"fmt"
	"image/color"
)

// RenderExterior replaces only the edge-connected background. Enclosed
// areas retain the master's original pixels, even when they match the ground.
func RenderExterior(master, exterior []byte, bg color.RGBA) ([]byte, error) {
	if bg.A != 255 {
		return nil, fmt.Errorf("exterior requires an opaque background")
	}
	src, err := decode(master)
	if err != nil {
		return nil, err
	}
	masks, err := decodeMasks(map[string][]byte{"exterior": exterior}, []string{"exterior"}, src.Rect)
	if err != nil {
		return nil, err
	}
	if err := applyScene(src, src, Scene{Exterior: masks["exterior"]}, Effects{Cleanup: 1, Background: bg}); err != nil {
		return nil, err
	}
	return encode(src)
}

// RenderInterior keeps the master outside the artwork and the supplied
// recolouring everywhere else. The mask is the exterior, not the interior
// detail mask used for protecting highlights.
func RenderInterior(master, rendered, exterior []byte) ([]byte, error) {
	src, err := decode(master)
	if err != nil {
		return nil, err
	}
	dst, err := decode(rendered)
	if err != nil {
		return nil, err
	}
	if dst.Rect != src.Rect {
		return nil, fmt.Errorf("different image dimensions")
	}
	masks, err := decodeMasks(map[string][]byte{"exterior": exterior}, []string{"exterior"}, src.Rect)
	if err != nil {
		return nil, err
	}
	if err := applyScene(src, dst, Scene{Interior: masks["exterior"]}, Effects{Interior: 1}); err != nil {
		return nil, err
	}
	return encode(dst)
}
