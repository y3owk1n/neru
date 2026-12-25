package modes

import (
	"context"
	"image"
	"strconv"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
	domainHint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// labelTargets labels an activation's supplied targets in place of a scan.
// Like vision elements, they're acted on by coordinates.
func (h *handlerState) labelTargets(
	ctx context.Context,
	targets []modecmd.Target,
	bundleID string,
	labelDirection string,
) ([]*domainHint.Interface, error) {
	elements := make([]*element.Element, 0, len(targets))

	for idx, target := range targets {
		elem, err := element.NewElement(
			element.ID("target-"+strconv.Itoa(idx)),
			image.Rect(target.X, target.Y, target.X+target.Width, target.Y+target.Height),
			element.Role(target.Role),
			element.WithTitle(target.Title),
			element.WithDescription(target.Description),
			element.WithValue(target.Value),
			element.WithSource(element.SourceTargets),
		)
		if err != nil {
			return nil, err
		}

		elements = append(elements, elem)
	}

	return h.hintService.LabelElements(ctx, elements, bundleID, labelDirection)
}
